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

func TestReportListIterationErrors(t *testing.T) {
	for _, name := range []string{"mandates", "payments"} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectQuery("SELECT LOWER").WithArgs(1).
				WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("director"))
			mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id"}).
				AddRow(1).RowError(0, errors.New("row iteration failed")))
			request := httptest.NewRequest(http.MethodGet, "/api/reports/"+name, nil)
			request = request.WithContext(context.WithValue(request.Context(), UserIDKey, 1))
			response := httptest.NewRecorder()
			handler := &ReportHandler{DB: db}
			if name == "mandates" {
				handler.ListMandatesReport(response, request)
			} else {
				handler.ListPaymentsReport(response, request)
			}
			assert.Equal(t, http.StatusInternalServerError, response.Code)
			assert.Contains(t, response.Body.String(), "failed to read "+name)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestMonthlyCollectionDisplayMonths(t *testing.T) {
	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, 3, monthlyCollectionDisplayMonths(start, 2, map[string]float64{
		"2026-04": 130000,
		"2026-05": 100691.93,
		"2026-06": 29308.07,
	}))
	assert.Equal(t, 2, monthlyCollectionDisplayMonths(start, 2, nil))
	assert.Equal(t, 10, monthlyCollectionDisplayMonths(start, 2, map[string]float64{"2027-01": 100}))
}

func TestMonthlyCollectionPaymentMonth(t *testing.T) {
	for _, test := range []struct {
		name, start, payment, frequencyType, want string
	}{
		{"before cycle day", "2026-04-19", "2026-06-17", "monthly", "2026-05"},
		{"on cycle day", "2026-04-19", "2026-05-19", "monthly", "2026-05"},
		{"late payment", "2026-04-19", "2026-06-24", "monthly", "2026-06"},
		{"short month before boundary", "2026-01-31", "2026-02-18", "monthly", "2026-01"},
		{"short month boundary", "2026-01-31", "2026-02-28", "monthly", "2026-02"},
		{"leap year boundary", "2024-01-31", "2024-02-29", "monthly", "2024-02"},
		{"year rollover", "2025-12-19", "2026-01-18", "monthly", "2025-12"},
		{"pre-start payment month", "2026-04-19", "2026-03-01", "monthly", "2026-02"},
		{"weekly business month", "2026-04-19", "2026-05-02", "weekly", "2026-04"},
		{"daily business month", "2026-04-19", "2026-05-02", "daily", "2026-04"},
		{"June window ends", "2026-01-05", "2026-07-18", "monthly", "2026-06"},
		{"July window starts", "2026-01-31", "2026-07-19", "monthly", "2026-07"},
	} {
		t.Run(test.name, func(t *testing.T) {
			payment, err := time.Parse("2006-01-02", test.payment)
			require.NoError(t, err)
			assert.Equal(t, test.want, monthlyCollectionPaymentMonth(payment))
		})
	}
}

func TestMonthlyCollectionEntriesLatePayments(t *testing.T) {
	start := time.Date(2026, time.April, 19, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, time.May, 31, 0, 0, 0, 0, time.UTC)
	payments := make(map[string]float64)
	for _, payment := range []struct {
		date   string
		amount float64
	}{
		{"2026-06-24", 29308.07},
		{"2026-06-17", 100180.67},
		{"2026-05-19", 511.26},
		{"2026-04-22", 129638.73},
		{"2026-04-20", 361.27},
	} {
		date, err := time.Parse("2006-01-02", payment.date)
		require.NoError(t, err)
		payments[monthlyCollectionPaymentMonth(date)] += payment.amount
	}
	entries := monthlyCollectionEntries(start, end, 260000, 130000, 1, "monthly", false, payments)
	require.Len(t, entries, 3)
	assert.InDelta(t, 130000, entries[0].Paid, 0.001)
	assert.InDelta(t, 100691.93, entries[1].Paid, 0.001)
	assert.InDelta(t, 29308.07, entries[2].Paid, 0.001)
	assert.Zero(t, entries[2].Expected)
	totalPaid := 0.0
	for _, entry := range entries {
		totalPaid += entry.Paid
		assert.InDelta(t, 0, entry.Outstanding, 0.001)
	}
	assert.InDelta(t, 260000, totalPaid, 0.001)
}

func TestMonthlyCollectionEntriesCancelled(t *testing.T) {
	start := time.Date(2026, time.April, 19, 0, 0, 0, 0, time.UTC)
	payments := map[string]float64{"2026-04": 289000, "2026-05": 289000, "2026-06": 289000, "2026-08": 289000}
	entries := monthlyCollectionEntries(start, start.AddDate(1, 0, 0), 289000*12, 289000, 1, "monthly", true, payments)
	require.NotEmpty(t, entries)
	totalPaid := 0.0
	for index, entry := range entries {
		if index < 4 {
			assert.Equal(t, float64(289000), entry.Expected)
		} else {
			assert.Zero(t, entry.Expected)
		}
		assert.Zero(t, entry.Outstanding)
		totalPaid += entry.Paid
	}
	assert.Equal(t, float64(289000*4), totalPaid)
}

func TestMonthlyCollectionEntriesCancelledCheckmarks(t *testing.T) {
	start := time.Date(2026, time.April, 19, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, time.June, 30, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name     string
		payments map[string]float64
		checked  []bool
	}{
		{"full partial and unpaid", map[string]float64{"2026-04": 100, "2026-05": 25}, []bool{true, false, false}},
		{"late payment settles earlier installment", map[string]float64{"2026-06": 100}, []bool{true, false, false}},
		{"no payments", nil, []bool{false, false, false}},
		{"fully settled", map[string]float64{"2026-04": 300}, []bool{true, true, true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries := monthlyCollectionEntries(start, end, 300, 100, 1, "monthly", true, test.payments)
			require.Len(t, entries, len(test.checked))
			for index, entry := range entries {
				assert.Equal(t, test.checked[index], entry.Expected > 0 && entry.Outstanding <= 0.5)
				assert.Zero(t, entry.Outstanding)
				assert.Equal(t, test.payments[entry.Month], entry.Paid)
			}
		})
	}
}

func TestMonthlyCollectionEntriesFrequencies(t *testing.T) {
	start := time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, time.June, 30, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name, frequencyType string
		frequency           int
		expected            []float64
	}{
		{"monthly clamped dates", "monthly", 1, []float64{100, 100, 50}},
		{"every two months", "monthly", 2, []float64{100, 0, 100, 0, 50}},
		{"weekly", "weekly", 1, []float64{100, 150}},
		{"daily", "daily", 1, []float64{100, 150}},
		{"default interval", "monthly", 0, []float64{100, 100, 50}},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries := monthlyCollectionEntries(start, end, 250, 100, test.frequency, test.frequencyType, false, nil)
			require.Len(t, entries, len(test.expected))
			for index, want := range test.expected {
				assert.Equal(t, want, entries[index].Expected)
				assert.Equal(t, want, entries[index].Outstanding)
			}
		})
	}
	entries := monthlyCollectionEntries(start, start.AddDate(0, 0, 10), 300, 100, 1, "weekly", false, nil)
	require.Len(t, entries, 2)
	assert.Equal(t, float64(100), entries[1].Expected)
}

func TestMonthlyCollectionReport(t *testing.T) {
	for _, test := range []struct {
		name, status string
		paymentError bool
	}{
		{"late payments", "Active", false},
		{"cancelled balance written off", "Cancelled", false},
		{"payment query failure", "Active", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectQuery("SELECT LOWER").WithArgs(1).
				WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("director"))
			start := time.Date(2026, time.April, 19, 0, 0, 0, 0, time.UTC)
			end := time.Date(2026, time.May, 31, 0, 0, 0, 0, time.UTC)
			mock.ExpectQuery("SELECT m.id, m.customer_id").WithArgs("2026-04-01", "2026-05-01").
				WillReturnRows(sqlmock.NewRows([]string{
					"id", "customer_id", "total_amount", "installment_amount", "start_date", "end_date",
					"frequency", "frequency_type", "status", "updated_at", "customer_name", "check_number", "branch_name",
				}).AddRow(10, 20, 260000, 130000, start, end, 1, "monthly", test.status, end, "Test Customer", "123", "Njombe"))
			paymentQuery := mock.ExpectQuery("SELECT mandate_id, payment_date, amount FROM payments WHERE payment_date IS NOT NULL AND status = 'Successful'").WithArgs(10)
			lastPayment := 29308.07
			if test.status == "Cancelled" {
				lastPayment = 1000
			}
			if test.paymentError {
				paymentQuery.WillReturnError(errors.New("payments unavailable"))
			} else {
				paymentQuery.WillReturnRows(sqlmock.NewRows([]string{"mandate_id", "payment_date", "amount"}).
					AddRow(10, start, 130000).
					AddRow(10, time.Date(2026, time.June, 17, 0, 0, 0, 0, time.UTC), 100691.93).
					AddRow(10, time.Date(2026, time.June, 24, 0, 0, 0, 0, time.UTC), lastPayment))
			}
			request := httptest.NewRequest(http.MethodGet, "/api/reports/monthly-collection?from=2026-04&to=2026-04", nil)
			request = request.WithContext(context.WithValue(request.Context(), UserIDKey, 1))
			response := httptest.NewRecorder()
			(&ReportHandler{DB: db}).MonthlyCollectionReport(response, request)
			require.NoError(t, mock.ExpectationsWereMet())
			if test.paymentError {
				assert.Equal(t, http.StatusInternalServerError, response.Code)
				return
			}
			require.Equal(t, http.StatusOK, response.Code)
			var result struct {
				Cohorts []MonthlyCollectionCohort `json:"cohorts"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
			require.Len(t, result.Cohorts, 1)
			cohort := result.Cohorts[0]
			assert.Equal(t, []string{"2026-04", "2026-05", "2026-06"}, cohort.MonthLabels)
			require.Len(t, cohort.Rows, 1)
			row := cohort.Rows[0]
			assert.InDelta(t, 230691.93+lastPayment, row.TotalAmount, 0.001)
			totalPaid := 0.0
			for _, month := range row.Months {
				totalPaid += month.Paid
				assert.InDelta(t, 0, month.Outstanding, 0.001)
			}
			assert.InDelta(t, row.TotalAmount, totalPaid, 0.001)
		})
	}
}
