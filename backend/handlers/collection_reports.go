package handlers

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

type collectionPayment struct {
	Date   time.Time
	Amount float64
}

type collectionMandate struct {
	MonthlyCollectionRow
	RequestID     string
	AccountNumber string
	BranchID      int
	Start         time.Time
	End           time.Time
	Payments      []collectionPayment
}

type collectionIdentity struct {
	MandateID     int    `json:"mandate_id"`
	RequestID     string `json:"request_id"`
	CustomerName  string `json:"customer_name"`
	CheckNumber   string `json:"check_number"`
	AccountNumber string `json:"account_number"`
	BranchID      int    `json:"branch_id"`
	BranchName    string `json:"branch_name"`
	Status        string `json:"status"`
}

type periodCollectionAmounts struct {
	OpeningArrears     float64 `json:"opening_arrears"`
	ScheduledThisMonth float64 `json:"scheduled_this_month"`
	Expected           float64 `json:"expected"`
	Received           float64 `json:"received"`
	CollectedArrears   float64 `json:"collected_arrears"`
	CollectedCurrent   float64 `json:"collected_current"`
	Collected          float64 `json:"collected"`
	Remaining          float64 `json:"remaining"`
	CollectionRate     float64 `json:"collection_rate"`
}

type periodCollectionRow struct {
	collectionIdentity
	periodCollectionAmounts
}

type collectionExceptionRow struct {
	collectionIdentity
	Category              string  `json:"category"`
	OpeningArrears        float64 `json:"opening_arrears"`
	InstallmentDue        float64 `json:"installment_due"`
	TotalExpected         float64 `json:"total_expected"`
	ReceivedInCycle       float64 `json:"received_in_cycle"`
	AppliedToArrears      float64 `json:"applied_to_arrears"`
	AppliedToInstallment  float64 `json:"applied_to_installment"`
	Shortfall             float64 `json:"shortfall"`
	OutstandingNow        float64 `json:"outstanding_now"`
	ConsecutiveIncomplete int     `json:"consecutive_incomplete"`
	ConsecutivePartial    int     `json:"consecutive_partial"`
	CompletedAt           string  `json:"completed_at"`
	SettledLate           bool    `json:"settled_late"`
}

type collectionCashTotal struct {
	BranchID   int     `json:"branch_id"`
	BranchName string  `json:"branch_name"`
	Status     string  `json:"status"`
	Amount     float64 `json:"amount"`
}

const minimumCollectionShortfall = 1.0

func collectionMoney(amount float64) float64 {
	return math.Round(amount*100) / 100
}

func materialCollectionShortfall(amount float64) float64 {
	amount = collectionMoney(math.Max(0, amount))
	if amount < minimumCollectionShortfall {
		return 0
	}
	return amount
}

func collectionWindow(month time.Time) (time.Time, time.Time) {
	start := time.Date(month.Year(), month.Month(), 19, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

func collectionDate(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func collectionPaidBefore(payments []collectionPayment, before time.Time) float64 {
	paid := 0.0
	for _, payment := range payments {
		if collectionDate(payment.Date).Before(before) {
			paid += payment.Amount
		}
	}
	return collectionMoney(paid)
}

func collectionCustomer(mandate collectionMandate) collectionIdentity {
	return collectionIdentity{
		MandateID: mandate.MandateID, RequestID: mandate.RequestID, CustomerName: mandate.CustomerName,
		CheckNumber: mandate.CheckNumber, AccountNumber: mandate.AccountNumber,
		BranchID: mandate.BranchID, BranchName: mandate.BranchName, Status: mandate.Status,
	}
}

func collectionSchedule(mandate collectionMandate) []MonthlyCollectionMonth {
	return monthlyCollectionEntries(mandate.Start, mandate.End, mandate.TotalAmount,
		mandate.InstallmentAmount, mandate.Frequency, mandate.FrequencyType, false, nil)
}

func calculatePeriodCollection(mandate collectionMandate, month, cutoff time.Time) periodCollectionRow {
	row := periodCollectionRow{collectionIdentity: collectionCustomer(mandate)}
	start, _ := collectionWindow(month)
	previous := 0.0
	for _, entry := range collectionSchedule(mandate) {
		if entry.Month < month.Format("2006-01") {
			previous += entry.Expected
		} else if entry.Month == month.Format("2006-01") {
			row.ScheduledThisMonth += entry.Expected
		}
	}
	paidBefore := collectionPaidBefore(mandate.Payments, start)
	row.OpeningArrears = materialCollectionShortfall(previous - paidBefore)
	priorExcess := collectionMoney(math.Max(0, paidBefore-previous))
	row.ScheduledThisMonth = collectionMoney(math.Max(0, row.ScheduledThisMonth-priorExcess))
	row.Expected = collectionMoney(row.OpeningArrears + row.ScheduledThisMonth)
	row.Received = collectionMoney(math.Max(0, collectionPaidBefore(mandate.Payments, cutoff)-paidBefore))
	row.CollectedArrears = math.Min(row.OpeningArrears, row.Received)
	row.CollectedCurrent = collectionMoney(math.Min(row.ScheduledThisMonth, math.Max(0, row.Received-row.CollectedArrears)))
	row.Collected = collectionMoney(row.CollectedArrears + row.CollectedCurrent)
	row.Remaining = materialCollectionShortfall(row.Expected - row.Collected)
	if row.Expected > 0 {
		row.CollectionRate = collectionMoney(row.Collected / row.Expected * 100)
		if row.Remaining == 0 {
			row.CollectionRate = 100
		}
	}
	return row
}

func calculateCollectionException(mandate collectionMandate, month, cutoff time.Time) (collectionExceptionRow, bool) {
	row := collectionExceptionRow{collectionIdentity: collectionCustomer(mandate)}
	previous := 0.0
	label := month.Format("2006-01")
	for _, entry := range collectionSchedule(mandate) {
		if entry.Month > label {
			break
		}
		entryMonth, _ := time.Parse("2006-01", entry.Month)
		cycleStart, close := collectionWindow(entryMonth)
		if close.After(cutoff) {
			close = cutoff
		}
		collected := collectionMoney(math.Min(entry.Expected, math.Max(0, collectionPaidBefore(mandate.Payments, close)-previous)))
		shortfall := materialCollectionShortfall(entry.Expected - collected)
		received := collectionMoney(math.Max(0, collectionPaidBefore(mandate.Payments, close)-collectionPaidBefore(mandate.Payments, cycleStart)))
		if entry.Expected > 0 {
			if shortfall >= minimumCollectionShortfall {
				row.ConsecutiveIncomplete++
			} else {
				row.ConsecutiveIncomplete = 0
			}
			if received > 0 && received < entry.Expected && shortfall >= minimumCollectionShortfall {
				row.ConsecutivePartial++
			} else {
				row.ConsecutivePartial = 0
			}
		}
		if entry.Month == label && entry.Expected > 0 {
			paidAtStart := collectionPaidBefore(mandate.Payments, cycleStart)
			row.OpeningArrears = materialCollectionShortfall(previous - paidAtStart)
			priorExcess := math.Max(0, paidAtStart-previous)
			row.InstallmentDue = collectionMoney(math.Max(0, entry.Expected-priorExcess))
			row.TotalExpected = collectionMoney(row.OpeningArrears + row.InstallmentDue)
			row.ReceivedInCycle = received
			row.AppliedToArrears = collectionMoney(math.Min(row.OpeningArrears, received))
			row.AppliedToInstallment = collectionMoney(math.Min(row.InstallmentDue, math.Max(0, received-row.AppliedToArrears)))
			row.Shortfall = materialCollectionShortfall(row.TotalExpected - math.Min(row.TotalExpected, received))
			row.OutstandingNow = materialCollectionShortfall(previous + entry.Expected - collectionPaidBefore(mandate.Payments, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)))
			if shortfall < minimumCollectionShortfall {
				return row, false
			}
			row.Category = "no_collection"
			if received > 0 {
				row.Category = "partial"
			}
			cumulative := 0.0
			for _, payment := range mandate.Payments {
				cumulative += payment.Amount
				if collectionMoney(cumulative) >= collectionMoney(previous+entry.Expected) {
					row.CompletedAt = payment.Date.Format("2006-01-02")
					_, cycleEnd := collectionWindow(month)
					row.SettledLate = !collectionDate(payment.Date).Before(cycleEnd)
					break
				}
			}
			return row, true
		}
		previous += entry.Expected
	}
	return row, false
}

func (h *ReportHandler) collectionCashReceived(userID int, start, cutoff time.Time) ([]collectionCashTotal, error) {
	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		return nil, fmt.Errorf("branch access: %w", err)
	}
	query := `SELECT COALESCE(c.branch_id, 0), COALESCE(b.branch_name, ''),
		COALESCE(m.status, 'Unlinked'), COALESCE(SUM(p.amount), 0)
		FROM payments p
		LEFT JOIN mandates m ON m.id = p.mandate_id
		LEFT JOIN customers c ON c.id = m.customer_id
		LEFT JOIN branches b ON b.id = c.branch_id
		WHERE p.status = 'Successful' AND p.payment_date >= ? AND p.payment_date < ?`
	args := []any{start.Format("2006-01-02"), cutoff.Format("2006-01-02")}
	if !hasAllBranches {
		if len(branchIDs) == 0 {
			return []collectionCashTotal{}, nil
		}
		query += " AND c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, branchID := range branchIDs {
			args = append(args, branchID)
		}
	}
	query += " GROUP BY c.branch_id, b.branch_name, m.status ORDER BY b.branch_name, m.status"
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]collectionCashTotal, 0)
	for rows.Next() {
		var total collectionCashTotal
		if err := rows.Scan(&total.BranchID, &total.BranchName, &total.Status, &total.Amount); err != nil {
			return nil, err
		}
		total.Amount = collectionMoney(total.Amount)
		result = append(result, total)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (h *ReportHandler) loadCollectionMandates(userID int, month, today time.Time) ([]collectionMandate, error) {
	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		return nil, fmt.Errorf("branch access: %w", err)
	}
	query := `SELECT m.id, m.request_id, m.customer_id, m.total_amount, m.installment_amount,
		m.start_date, m.end_date, m.frequency, m.frequency_type, m.status,
		TRIM(CONCAT(c.first_name, ' ', IFNULL(c.middle_name, ''), ' ', c.surname)),
		COALESCE(c.check_number, ''), COALESCE(c.account_number, ''), COALESCE(c.branch_id, 0), COALESCE(b.branch_name, '')
		FROM mandates m JOIN customers c ON c.id = m.customer_id
		LEFT JOIN branches b ON b.id = c.branch_id
		WHERE LOWER(TRIM(m.status)) = 'active'
		AND m.start_date < ?`
	args := []any{month.AddDate(0, 1, 0).Format("2006-01-02")}
	if !hasAllBranches {
		if len(branchIDs) == 0 {
			return []collectionMandate{}, nil
		}
		query += " AND c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, branchID := range branchIDs {
			args = append(args, branchID)
		}
	}
	query += " ORDER BY 10, m.id"
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mandates := make([]collectionMandate, 0)
	ids := make([]any, 0)
	indices := make(map[int]int)
	for rows.Next() {
		var mandate collectionMandate
		if err := rows.Scan(&mandate.MandateID, &mandate.RequestID, &mandate.CustomerID, &mandate.TotalAmount,
			&mandate.InstallmentAmount, &mandate.Start, &mandate.End, &mandate.Frequency,
			&mandate.FrequencyType, &mandate.Status, &mandate.CustomerName, &mandate.CheckNumber,
			&mandate.AccountNumber, &mandate.BranchID, &mandate.BranchName); err != nil {
			return nil, err
		}
		mandate.CustomerName = strings.Join(strings.Fields(mandate.CustomerName), " ")
		indices[mandate.MandateID] = len(mandates)
		mandates = append(mandates, mandate)
		ids = append(ids, mandate.MandateID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(ids) == 0 {
		return mandates, nil
	}
	query = `SELECT mandate_id, payment_date, amount FROM payments
		WHERE status = 'Successful' AND payment_date IS NOT NULL AND amount > 0
		AND payment_date < ? AND mandate_id IN (` + inClausePlaceholders(len(ids)) + `)
		ORDER BY payment_date, id`
	args = append([]any{today.AddDate(0, 0, 1).Format("2006-01-02")}, ids...)
	payments, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer payments.Close()
	for payments.Next() {
		var mandateID int
		var payment collectionPayment
		if err := payments.Scan(&mandateID, &payment.Date, &payment.Amount); err != nil {
			return nil, err
		}
		if index, ok := indices[mandateID]; ok {
			mandates[index].Payments = append(mandates[index].Payments, payment)
		}
	}
	if err := payments.Err(); err != nil {
		return nil, err
	}
	return mandates, nil
}

func (h *ReportHandler) PeriodCollectionReport(w http.ResponseWriter, r *http.Request) {
	h.collectionPeriodReport(w, r, false)
}

func (h *ReportHandler) CollectionExceptionsReport(w http.ResponseWriter, r *http.Request) {
	h.collectionPeriodReport(w, r, true)
}

func (h *ReportHandler) collectionPeriodReport(w http.ResponseWriter, r *http.Request, exceptions bool) {
	userID, ok := r.Context().Value(UserIDKey).(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	today := collectionDate(time.Now().In(time.FixedZone("EAT", 3*60*60)))
	monthText := strings.TrimSpace(r.URL.Query().Get("month"))
	if monthText == "" {
		monthText = monthlyCollectionPaymentMonth(today)
	}
	month, err := time.Parse("2006-01", monthText)
	if err != nil {
		http.Error(w, "invalid month; use YYYY-MM", http.StatusBadRequest)
		return
	}
	start, end := collectionWindow(month)
	asOf := end.AddDate(0, 0, -1)
	if today.Before(asOf) {
		asOf = today
	}
	if text := strings.TrimSpace(r.URL.Query().Get("as_of")); text != "" {
		asOf, err = time.Parse("2006-01-02", text)
		if err != nil {
			http.Error(w, "invalid as_of; use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
	}
	if asOf.Before(start) || !asOf.Before(end) || asOf.After(today) {
		http.Error(w, "as_of must be within the collection window and not in the future", http.StatusBadRequest)
		return
	}
	mandates, err := h.loadCollectionMandates(userID, month, today)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.HasPrefix(err.Error(), "branch access:") {
			status = http.StatusForbidden
		}
		http.Error(w, "failed to load collection report", status)
		return
	}
	cutoff := asOf.AddDate(0, 0, 1)
	cashReceived, err := h.collectionCashReceived(userID, start, cutoff)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.HasPrefix(err.Error(), "branch access:") {
			status = http.StatusForbidden
		}
		http.Error(w, "failed to total successful payments", status)
		return
	}
	periodRows := make([]periodCollectionRow, 0)
	exceptionRows := make([]collectionExceptionRow, 0)
	for _, mandate := range mandates {
		if exceptions {
			if row, include := calculateCollectionException(mandate, month, cutoff); include {
				exceptionRows = append(exceptionRows, row)
			}
		} else {
			row := calculatePeriodCollection(mandate, month, cutoff)
			if row.Expected > 0 || row.ScheduledThisMonth > 0 || row.Received > 0 {
				periodRows = append(periodRows, row)
			}
		}
	}
	var resultRows any = periodRows
	if exceptions {
		resultRows = exceptionRows
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"month": monthText, "period_start": start.Format("2006-01-02"),
		"period_end": end.AddDate(0, 0, -1).Format("2006-01-02"), "as_of": asOf.Format("2006-01-02"),
		"provisional": cutoff.Before(end), "cash_received_by_status": cashReceived, "rows": resultRows,
	})
}
