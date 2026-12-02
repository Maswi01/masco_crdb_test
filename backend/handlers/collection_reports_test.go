package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func collectionTestDate(text string) time.Time {
	date, err := time.Parse("2006-01-02", text)
	if err != nil {
		panic(err)
	}
	return date
}

func collectionTestMandate() collectionMandate {
	return collectionMandate{
		MonthlyCollectionRow: MonthlyCollectionRow{MandateID: 1, CustomerName: "Test Customer", TotalAmount: 400,
			InstallmentAmount: 100, Frequency: 1, FrequencyType: "monthly", Status: "Active"},
		Start: collectionTestDate("2026-04-05"), End: collectionTestDate("2026-07-31"),
		AccountNumber: "00123456789", BranchID: 2,
	}
}

func TestPeriodCollectionAmounts(t *testing.T) {
	mandate := collectionTestMandate()
	mandate.Payments = []collectionPayment{
		{collectionTestDate("2026-05-20"), 150},
		{collectionTestDate("2026-06-19"), 40},
		{collectionTestDate("2026-07-18"), 80},
		{collectionTestDate("2026-07-19"), 30},
	}
	month := collectionTestDate("2026-06-01")
	row := calculatePeriodCollection(mandate, month, collectionTestDate("2026-07-19"))
	assert.Equal(t, "00123456789", row.AccountNumber)
	assert.Equal(t, float64(50), row.OpeningArrears)
	assert.Equal(t, float64(100), row.ScheduledThisMonth)
	assert.Equal(t, float64(150), row.Expected)
	assert.Equal(t, float64(120), row.Received)
	assert.Equal(t, float64(50), row.CollectedArrears)
	assert.Equal(t, float64(70), row.CollectedCurrent)
	assert.Equal(t, float64(30), row.Remaining)
	assert.Equal(t, float64(80), row.CollectionRate)
	partial := calculatePeriodCollection(mandate, month, collectionTestDate("2026-07-01"))
	assert.Equal(t, float64(40), partial.Received)
	assert.Equal(t, float64(110), partial.Remaining)
}

func TestPeriodCollectionAppliesPriorOverdeductionToSchedule(t *testing.T) {
	mandate := collectionTestMandate()
	mandate.Payments = []collectionPayment{
		{collectionTestDate("2026-06-18"), 225},
		{collectionTestDate("2026-06-20"), 100},
	}
	row := calculatePeriodCollection(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	assert.Zero(t, row.OpeningArrears)
	assert.Equal(t, float64(75), row.ScheduledThisMonth)
	assert.Equal(t, float64(75), row.Expected)
	assert.Equal(t, float64(75), row.Collected)
	assert.Equal(t, float64(100), row.CollectionRate)
	assert.Zero(t, row.Remaining)

	nextMonth := calculatePeriodCollection(mandate, collectionTestDate("2026-07-01"), collectionTestDate("2026-08-19"))
	assert.Zero(t, nextMonth.OpeningArrears)
	assert.Equal(t, float64(75), nextMonth.ScheduledThisMonth)
	assert.Equal(t, float64(75), nextMonth.Expected)
}

func TestCollectionExceptionsPreserveHistory(t *testing.T) {
	mandate := collectionTestMandate()
	mandate.Payments = []collectionPayment{
		{collectionTestDate("2026-04-20"), 100},
		{collectionTestDate("2026-05-20"), 50},
		{collectionTestDate("2026-06-20"), 50},
		{collectionTestDate("2026-07-20"), 100},
	}
	row, include := calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	require.True(t, include)
	assert.Equal(t, "partial", row.Category)
	assert.Equal(t, float64(50), row.OpeningArrears)
	assert.Equal(t, float64(100), row.InstallmentDue)
	assert.Equal(t, float64(150), row.TotalExpected)
	assert.Equal(t, float64(50), row.ReceivedInCycle)
	assert.Equal(t, float64(50), row.AppliedToArrears)
	assert.Zero(t, row.AppliedToInstallment)
	assert.Equal(t, float64(100), row.Shortfall)
	assert.Zero(t, row.OutstandingNow)
	assert.Equal(t, 2, row.ConsecutivePartial)
	assert.Equal(t, 2, row.ConsecutiveIncomplete)
	assert.True(t, row.SettledLate)
	assert.Equal(t, "2026-07-20", row.CompletedAt)

	mandate.TotalAmount = 668000
	mandate.InstallmentAmount = 167000
	mandate.Payments = []collectionPayment{
		{collectionTestDate("2026-04-20"), 100000},
		{collectionTestDate("2026-05-20"), 67000},
		{collectionTestDate("2026-06-20"), 310693.14},
	}
	row, include = calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	require.True(t, include)
	assert.Equal(t, float64(167000), row.OpeningArrears)
	assert.Equal(t, float64(167000), row.InstallmentDue)
	assert.Equal(t, float64(334000), row.TotalExpected)
	assert.Equal(t, float64(310693.14), row.ReceivedInCycle)
	assert.Equal(t, float64(167000), row.AppliedToArrears)
	assert.InDelta(t, 143693.14, row.AppliedToInstallment, 0.001)
	assert.InDelta(t, 23306.86, row.Shortfall, 0.001)
	assert.InDelta(t, row.OpeningArrears+row.InstallmentDue, row.TotalExpected, 0.001)
	assert.InDelta(t, row.TotalExpected-row.ReceivedInCycle, row.Shortfall, 0.001)
	assert.InDelta(t, row.TotalExpected-row.ReceivedInCycle, row.OutstandingNow, 0.001)

	mandate.Payments = append(mandate.Payments, collectionPayment{collectionTestDate("2026-06-25"), 23306.86})
	_, include = calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	assert.False(t, include, "fully covered arrears plus installment must not appear as an exception")

	mandate.Payments = []collectionPayment{
		{collectionTestDate("2026-05-20"), 367000},
		{collectionTestDate("2026-06-20"), 100},
	}
	row, include = calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	require.True(t, include)
	assert.Zero(t, row.OpeningArrears)
	assert.Equal(t, float64(134000), row.InstallmentDue, "installment due is net of prepayment")
	assert.Equal(t, float64(134000), row.TotalExpected)

	mandate.Payments = nil
	row, include = calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	require.True(t, include)
	assert.Equal(t, "no_collection", row.Category)
	assert.Equal(t, 3, row.ConsecutiveIncomplete)
	assert.Equal(t, "00123456789", row.AccountNumber)
}

func TestCollectionExceptionsExcludeOnTimePayments(t *testing.T) {
	mandate := collectionTestMandate()
	mandate.Payments = []collectionPayment{{collectionTestDate("2026-07-18"), 300}}
	_, include := calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	assert.False(t, include)
}

func TestCollectionExceptionsIgnoreImmaterialShortfall(t *testing.T) {
	mandate := collectionTestMandate()
	mandate.Payments = []collectionPayment{{collectionTestDate("2026-07-18"), 299.50}}
	_, include := calculateCollectionException(mandate, collectionTestDate("2026-06-01"), collectionTestDate("2026-07-19"))
	assert.False(t, include)
	assert.Zero(t, materialCollectionShortfall(0.02))
	assert.Equal(t, float64(1), materialCollectionShortfall(1))
}

func TestMonthlyCollectionRetainsEarlierBusinessMonth(t *testing.T) {
	entries := monthlyCollectionEntries(collectionTestDate("2026-06-05"), collectionTestDate("2026-07-31"),
		200, 100, 1, "monthly", false, map[string]float64{"2026-05": 50})
	require.Len(t, entries, 3)
	assert.Equal(t, "2026-05", entries[0].Month)
	assert.Equal(t, float64(50), entries[0].Paid)
	assert.Zero(t, entries[0].Expected)
	assert.Equal(t, float64(50), entries[1].Outstanding)
}

func TestCollectionReportAuthorizationAndDates(t *testing.T) {
	for _, endpoint := range []bool{false, true} {
		for _, test := range []struct {
			query  string
			userID int
			status int
		}{
			{"month=2026-06", 0, http.StatusUnauthorized},
			{"month=invalid", 1, http.StatusBadRequest},
			{"month=2026-06&as_of=2026-06-18", 1, http.StatusBadRequest},
			{"month=2026-06&as_of=2026-07-19", 1, http.StatusBadRequest},
			{"month=2026-06&as_of=invalid", 1, http.StatusBadRequest},
		} {
			request := httptest.NewRequest(http.MethodGet, "/report?"+test.query, nil)
			request = request.WithContext(context.WithValue(request.Context(), UserIDKey, test.userID))
			response := httptest.NewRecorder()
			(&ReportHandler{}).collectionPeriodReport(response, request, endpoint)
			assert.Equal(t, test.status, response.Code)
		}
	}
}

func TestCollectionReportsBranchScopeAndReadFailures(t *testing.T) {
	for _, exceptions := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			mock.ExpectQuery("SELECT LOWER").WithArgs(1).
				WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("staff"))
			mock.ExpectQuery("SELECT COALESCE\\(branch_id").WithArgs(1).
				WillReturnRows(sqlmock.NewRows([]string{"branch_id"}).AddRow("2"))
			mandates := sqlmock.NewRows([]string{"id", "request_id", "customer_id", "total_amount", "installment_amount", "start_date", "end_date",
				"frequency", "frequency_type", "status", "name", "check_number", "account_number", "branch_id", "branch_name"}).
				AddRow(1, "MANDATE-REQ-1", 1, 400, 100, collectionTestDate("2026-04-05"), collectionTestDate("2026-07-31"), 1, "monthly", "Active", "Customer", "123", "00123456789", 2, "Branch")
			mock.ExpectQuery("SELECT m.id[\\s\\S]+LOWER\\(TRIM\\(m.status\\)\\) = 'active'[\\s\\S]+m.start_date < \\?[\\s\\S]+c.branch_id IN \\(\\?\\)").
				WithArgs("2026-07-01", 2).WillReturnRows(mandates)
			paymentQuery := mock.ExpectQuery("SELECT mandate_id, payment_date, amount FROM payments").
				WithArgs(sqlmock.AnyArg(), 1)
			if fail {
				paymentQuery.WillReturnError(errors.New("payment query interrupted"))
			} else {
				paymentQuery.WillReturnRows(sqlmock.NewRows([]string{"mandate_id", "payment_date", "amount"}))
				mock.ExpectQuery("SELECT LOWER").WithArgs(1).
					WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("staff"))
				mock.ExpectQuery("SELECT COALESCE\\(branch_id").WithArgs(1).
					WillReturnRows(sqlmock.NewRows([]string{"branch_id"}).AddRow("2"))
				mock.ExpectQuery("SELECT COALESCE\\(c.branch_id").
					WithArgs("2026-06-19", "2026-07-19", 2).
					WillReturnRows(sqlmock.NewRows([]string{"branch_id", "branch_name", "status", "amount"}).
						AddRow(2, "Branch", "Active", 70).
						AddRow(2, "Branch", "Completed", 30))
			}
			request := httptest.NewRequest(http.MethodGet, "/report?month=2026-06", nil)
			request = request.WithContext(context.WithValue(request.Context(), UserIDKey, 1))
			response := httptest.NewRecorder()
			(&ReportHandler{DB: db}).collectionPeriodReport(response, request, exceptions)
			if fail {
				assert.Equal(t, http.StatusInternalServerError, response.Code)
			} else {
				require.Equal(t, http.StatusOK, response.Code)
				var result struct {
					PeriodStart  string                `json:"period_start"`
					PeriodEnd    string                `json:"period_end"`
					Rows         []collectionIdentity  `json:"rows"`
					CashReceived []collectionCashTotal `json:"cash_received_by_status"`
				}
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
				assert.Equal(t, "2026-06-19", result.PeriodStart)
				assert.Equal(t, "2026-07-18", result.PeriodEnd)
				require.Len(t, result.Rows, 1)
				assert.Equal(t, "00123456789", result.Rows[0].AccountNumber)
				assert.Equal(t, "MANDATE-REQ-1", result.Rows[0].RequestID)
				require.Len(t, result.CashReceived, 2)
				assert.Equal(t, float64(100), result.CashReceived[0].Amount+result.CashReceived[1].Amount)
				assert.NotEqual(t, result.CashReceived[0].Status, result.CashReceived[1].Status)
			}
			require.NoError(t, mock.ExpectationsWereMet())
			db.Close()
		}
	}
}
