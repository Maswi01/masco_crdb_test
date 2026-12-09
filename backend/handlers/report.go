package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

// ReportHandler handles report-related endpoints
type ReportHandler struct {
	DB *sql.DB
}

type MandateReport struct {
	ID                int       `json:"id"`
	CustomerID        int       `json:"customer_id"`
	TotalAmount       float64   `json:"total_amount"`
	InstallmentAmount float64   `json:"installment_amount"`
	StartDate         string    `json:"start_date"`
	EndDate           string    `json:"end_date"`
	Frequency         int       `json:"frequency"`
	FrequencyType     string    `json:"frequency_type"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	CustomerName      *string   `json:"customer_name,omitempty"`
	CheckNumber       *string   `json:"check_number,omitempty"`
	BranchName        *string   `json:"branch_name,omitempty"`
	PhoneNumber       *string   `json:"phone_number,omitempty"`
	AccountNumber     *string   `json:"account_number,omitempty"`
	RequestID         string    `json:"request_id,omitempty"`
}

type PaymentReport struct {
	ID           int     `json:"id"`
	MandateID    int     `json:"mandate_id"`
	Amount       float64 `json:"amount"`
	PaymentDate  *string `json:"payment_date"`
	Status       string  `json:"status"`
	CustomerName *string `json:"customer_name,omitempty"`
	CheckNumber  *string `json:"check_number,omitempty"`
	BranchName   *string `json:"branch_name,omitempty"`
}

func (h *ReportHandler) ListMandatesReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	query := `
		SELECT m.id, m.customer_id, m.total_amount, m.installment_amount,
			m.start_date, m.end_date, m.frequency, m.frequency_type,
			m.status, m.created_at,
			CONCAT(c.first_name, ' ', IFNULL(c.middle_name, ''), ' ', c.surname) AS customer_name,
			c.check_number, b.branch_name, c.phone_number, c.account_number, m.request_id
		FROM mandates m
		LEFT JOIN customers c ON m.customer_id = c.id
		LEFT JOIN branches b ON c.branch_id = b.id
	`
	args := make([]any, 0)
	if !hasAllBranches {
		query += " WHERE c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}
	query += " ORDER BY m.created_at DESC"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to fetch mandates"})
		return
	}
	defer rows.Close()

	var out []MandateReport
	for rows.Next() {
		var m MandateReport
		var customerName, checkNumber, branchName sql.NullString
		var phoneNumber, accountNumber, requestID sql.NullString
		if err := rows.Scan(
			&m.ID,
			&m.CustomerID,
			&m.TotalAmount,
			&m.InstallmentAmount,
			&m.StartDate,
			&m.EndDate,
			&m.Frequency,
			&m.FrequencyType,
			&m.Status,
			&m.CreatedAt,
			&customerName,
			&checkNumber,
			&branchName,
			&phoneNumber,
			&accountNumber,
			&requestID,
		); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "scan error"})
			return
		}
		m.RequestID = requestID.String
		if customerName.Valid {
			m.CustomerName = &customerName.String
		} else {
			m.CustomerName = nil
		}
		if checkNumber.Valid {
			m.CheckNumber = &checkNumber.String
		} else {
			m.CheckNumber = nil
		}
		if branchName.Valid {
			m.BranchName = &branchName.String
		} else {
			m.BranchName = nil
		}
		if phoneNumber.Valid {
			m.PhoneNumber = &phoneNumber.String
		} else {
			m.PhoneNumber = nil
		}
		if accountNumber.Valid {
			m.AccountNumber = &accountNumber.String
		} else {
			m.AccountNumber = nil
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read mandates"})
		return
	}

	_ = json.NewEncoder(w).Encode(out)
}

func (h *ReportHandler) ListPaymentsReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	query := `
		 SELECT p.id, p.mandate_id, p.amount, p.payment_date AS paid_at, p.status,
			 CONCAT(c.first_name, ' ', IFNULL(c.middle_name, ''), ' ', c.surname) AS customer_name,
			 c.check_number, b.branch_name
		 FROM payments p
		 LEFT JOIN mandates m ON p.mandate_id = m.id
		 LEFT JOIN customers c ON m.customer_id = c.id
		 LEFT JOIN branches b ON c.branch_id = b.id
	`
	args := make([]any, 0)
	if !hasAllBranches {
		query += " WHERE c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}
	query += " ORDER BY p.payment_date DESC"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to fetch payments"})
		return
	}
	defer rows.Close()

	var out []PaymentReport
	for rows.Next() {
		var p PaymentReport
		var paymentDate sql.NullString
		var customerName, checkNumber, branchName sql.NullString
		if err := rows.Scan(
			&p.ID,
			&p.MandateID,
			&p.Amount,
			&paymentDate,
			&p.Status,
			&customerName,
			&checkNumber,
			&branchName,
		); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "scan error"})
			return
		}
		if paymentDate.Valid {
			p.PaymentDate = &paymentDate.String
		} else {
			p.PaymentDate = nil
		}
		if customerName.Valid {
			p.CustomerName = &customerName.String
		} else {
			p.CustomerName = nil
		}
		if checkNumber.Valid {
			p.CheckNumber = &checkNumber.String
		} else {
			p.CheckNumber = nil
		}
		if branchName.Valid {
			p.BranchName = &branchName.String
		} else {
			p.BranchName = nil
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read payments"})
		return
	}

	_ = json.NewEncoder(w).Encode(out)
}

type MonthlyCollectionMonth struct {
	Month       string  `json:"month"`
	Expected    float64 `json:"expected"`
	Paid        float64 `json:"paid"`
	Outstanding float64 `json:"outstanding"`
	HasPaid     bool    `json:"has_paid"`
}

type MonthlyCollectionRow struct {
	MandateID         int                      `json:"mandate_id"`
	CustomerID        int                      `json:"customer_id"`
	CustomerName      string                   `json:"customer_name"`
	CheckNumber       string                   `json:"check_number"`
	BranchName        string                   `json:"branch_name"`
	LoanID            string                   `json:"loan_id"`
	InstallmentAmount float64                  `json:"installment_amount"`
	TotalAmount       float64                  `json:"total_amount"`
	StartDate         string                   `json:"start_date"`
	EndDate           string                   `json:"end_date"`
	FrequencyType     string                   `json:"frequency_type"`
	Frequency         int                      `json:"frequency"`
	Status            string                   `json:"status"`
	Months            []MonthlyCollectionMonth `json:"months"`
}

type MonthlyCollectionCohort struct {
	Month       string                 `json:"month"`
	MaxMonths   int                    `json:"max_months"`
	MonthLabels []string               `json:"month_labels"`
	Rows        []MonthlyCollectionRow `json:"rows"`
}

func monthlyCollectionDisplayMonths(startMonth time.Time, scheduled int, payments map[string]float64) int {
	months := scheduled
	for label := range payments {
		paymentMonth, err := time.Parse("2006-01", label)
		if err != nil {
			continue
		}
		count := (paymentMonth.Year()-startMonth.Year())*12 + int(paymentMonth.Month()-startMonth.Month()) + 1
		if count > months {
			months = count
		}
	}
	return months
}

func monthlyCollectionDueDate(start time.Time, offset, frequency int, frequencyType string) time.Time {
	if frequency < 1 {
		frequency = 1
	}
	switch strings.ToLower(strings.TrimSpace(frequencyType)) {
	case "daily":
		return start.AddDate(0, 0, offset*frequency)
	case "weekly":
		return start.AddDate(0, 0, offset*frequency*7)
	default:
		month := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, start.Location()).AddDate(0, offset*frequency, 0)
		day := start.Day()
		if last := month.AddDate(0, 1, -1).Day(); day > last {
			day = last
		}
		return time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, start.Location())
	}
}

func monthlyCollectionPaymentMonth(payment time.Time) string {
	month := time.Date(payment.Year(), payment.Month(), 1, 0, 0, 0, 0, time.UTC)
	if payment.Day() < 19 {
		month = month.AddDate(0, -1, 0)
	}
	return month.Format("2006-01")
}

func monthlyCollectionEntries(start, end time.Time, total, installment float64, frequency int, frequencyType string, cancelled bool, payments map[string]float64) []MonthlyCollectionMonth {
	startMonth := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	for label := range payments {
		if month, err := time.Parse("2006-01", label); err == nil && month.Before(startMonth) {
			startMonth = month
		}
	}
	expectedByMonth := make(map[string]float64)
	scheduled := 1
	if installment > 0 && total > 0 {
		count := int(math.Ceil(total / installment))
		for offset := 0; offset < count; offset++ {
			due := monthlyCollectionDueDate(start, offset, frequency, frequencyType)
			if !end.IsZero() && due.After(end) {
				break
			}
			expected := math.Min(installment, total-float64(offset)*installment)
			expectedByMonth[due.Format("2006-01")] += expected
			scheduled = (due.Year()-startMonth.Year())*12 + int(due.Month()-startMonth.Month()) + 1
		}
	}
	displayMonths := monthlyCollectionDisplayMonths(startMonth, scheduled, payments)
	entries := make([]MonthlyCollectionMonth, 0, displayMonths)
	remaining := 0.0
	for offset := 0; offset < displayMonths; offset++ {
		label := startMonth.AddDate(0, offset, 0).Format("2006-01")
		paid, hasPaid := payments[label]
		entries = append(entries, MonthlyCollectionMonth{
			Month: label, Expected: expectedByMonth[label], Paid: paid, HasPaid: hasPaid,
		})
		remaining += paid
	}
	for index := range entries {
		allocated := math.Min(entries[index].Expected, math.Max(0, remaining))
		entries[index].Outstanding = entries[index].Expected - allocated
		remaining -= allocated
		if cancelled {
			if allocated <= 0 || entries[index].Outstanding > 0.5 {
				entries[index].Expected = 0
			}
			entries[index].Outstanding = 0
		}
	}
	return entries
}

func (h *ReportHandler) MonthlyCollectionReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	now := time.Now()
	defaultTo := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	defaultFrom := defaultTo.AddDate(0, -23, 0)
	from := defaultFrom
	to := defaultTo
	if s := strings.TrimSpace(r.URL.Query().Get("from")); s != "" {
		if v, e := time.Parse("2006-01", s); e == nil {
			from = time.Date(v.Year(), v.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("to")); s != "" {
		if v, e := time.Parse("2006-01", s); e == nil {
			to = time.Date(v.Year(), v.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	if to.Before(from) {
		to = from
	}
	if to.AddDate(0, -24, 0).After(from) {
		to = from.AddDate(0, 24, 0)
	}

	cohortMonths := make([]string, 0)
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 1, 0) {
		cohortMonths = append(cohortMonths, cur.Format("2006-01"))
	}

	query := `
		SELECT m.id, m.customer_id, m.total_amount, m.installment_amount,
			m.start_date, m.end_date, m.frequency, m.frequency_type, m.status, m.updated_at,
			TRIM(CONCAT(c.first_name, ' ', IFNULL(c.middle_name, ''), ' ', c.surname)) AS customer_name,
			c.check_number, IFNULL(b.branch_name, '') AS branch_name
		FROM mandates m
		LEFT JOIN customers c ON m.customer_id = c.id
		LEFT JOIN branches b ON c.branch_id = b.id
		WHERE m.status NOT IN ('Waiting Approval', 'Rejected')
		  AND m.start_date >= ?
		  AND m.start_date < ?
	`
	args := []any{
		from.Format("2006-01-02"),
		to.AddDate(0, 1, 0).Format("2006-01-02"),
	}
	if !hasAllBranches {
		if len(branchIDs) == 0 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"from": from.Format("2006-01"), "to": to.Format("2006-01"),
				"cohorts": []MonthlyCollectionCohort{},
			})
			return
		}
		query += " AND c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}
	query += " ORDER BY customer_name"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to fetch mandates"})
		return
	}
	defer rows.Close()

	type mandateRec struct {
		MandateID         int
		CustomerID        int
		TotalAmount       float64
		InstallmentAmount float64
		StartDate         time.Time
		EndDate           time.Time
		Frequency         int
		FrequencyType     string
		Status            string
		UpdatedAt         time.Time
		CustomerName      string
		CheckNumber       string
		BranchName        string
	}

	recs := make([]mandateRec, 0)
	mandateIDs := make([]any, 0)
	for rows.Next() {
		var rec mandateRec
		var customerName, checkNumber, branchName sql.NullString
		if err := rows.Scan(
			&rec.MandateID, &rec.CustomerID, &rec.TotalAmount, &rec.InstallmentAmount,
			&rec.StartDate, &rec.EndDate, &rec.Frequency, &rec.FrequencyType, &rec.Status, &rec.UpdatedAt,
			&customerName, &checkNumber, &branchName,
		); err != nil {
			http.Error(w, "failed to read mandates", http.StatusInternalServerError)
			return
		}
		if customerName.Valid {
			rec.CustomerName = strings.Join(strings.Fields(customerName.String), " ")
		}
		if checkNumber.Valid {
			rec.CheckNumber = checkNumber.String
		}
		if branchName.Valid {
			rec.BranchName = branchName.String
		}
		recs = append(recs, rec)
		mandateIDs = append(mandateIDs, rec.MandateID)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read mandates", http.StatusInternalServerError)
		return
	}
	rows.Close()

	paidByMandateMonth := make(map[int]map[string]float64)
	if len(mandateIDs) > 0 {
		payQuery := `
			SELECT mandate_id, payment_date, amount
			FROM payments
			WHERE payment_date IS NOT NULL
			  AND status = 'Successful'
			  AND mandate_id IN (` + inClausePlaceholders(len(mandateIDs)) + `)
		`
		pRows, perr := h.DB.Query(payQuery, mandateIDs...)
		if perr != nil {
			http.Error(w, "failed to fetch payments", http.StatusInternalServerError)
			return
		}
		{
			defer pRows.Close()
			for pRows.Next() {
				var mid int
				var payDate sql.NullTime
				var amt sql.NullFloat64
				if err := pRows.Scan(&mid, &payDate, &amt); err != nil {
					http.Error(w, "failed to read payments", http.StatusInternalServerError)
					return
				}
				if !payDate.Valid {
					continue
				}
				label := monthlyCollectionPaymentMonth(payDate.Time)
				if _, ok := paidByMandateMonth[mid]; !ok {
					paidByMandateMonth[mid] = make(map[string]float64)
				}
				paidByMandateMonth[mid][label] += amt.Float64
			}
			if err := pRows.Err(); err != nil {
				http.Error(w, "failed to read payments", http.StatusInternalServerError)
				return
			}
		}
	}

	cohortMap := make(map[string]*MonthlyCollectionCohort)
	for _, rec := range recs {
		startMonth := time.Date(rec.StartDate.Year(), rec.StartDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		cohortKey := startMonth.Format("2006-01")

		isCancelled := strings.EqualFold(strings.TrimSpace(rec.Status), "Cancelled")
		if isCancelled {
			totalPaid := 0.0
			for _, v := range paidByMandateMonth[rec.MandateID] {
				totalPaid += v
			}
			if totalPaid <= 0 {
				continue
			}
		}

		entries := monthlyCollectionEntries(rec.StartDate, rec.EndDate, rec.TotalAmount, rec.InstallmentAmount,
			rec.Frequency, rec.FrequencyType, isCancelled, paidByMandateMonth[rec.MandateID])
		displayMonths := len(entries)

		loanID := fmt.Sprintf("L-%d", rec.MandateID)
		if rec.BranchName != "" {
			first := strings.ToLower(strings.Fields(rec.BranchName)[0])
			loanID = fmt.Sprintf("%s-%d", first, rec.MandateID)
		}

		// Cancelled mandates are written off at cancellation: the effective
		// obligation equals what was actually paid, so Balance is zero.
		effectiveTotal := rec.TotalAmount
		if isCancelled {
			effectiveTotal = 0
			for _, e := range entries {
				effectiveTotal += e.Paid
			}
		}

		row := MonthlyCollectionRow{
			MandateID:         rec.MandateID,
			CustomerID:        rec.CustomerID,
			CustomerName:      rec.CustomerName,
			CheckNumber:       rec.CheckNumber,
			BranchName:        rec.BranchName,
			LoanID:            loanID,
			InstallmentAmount: rec.InstallmentAmount,
			TotalAmount:       effectiveTotal,
			StartDate:         rec.StartDate.Format("2006-01-02"),
			EndDate:           rec.EndDate.Format("2006-01-02"),
			FrequencyType:     rec.FrequencyType,
			Frequency:         rec.Frequency,
			Status:            rec.Status,
			Months:            entries,
		}

		coh, ok := cohortMap[cohortKey]
		if !ok {
			coh = &MonthlyCollectionCohort{Month: cohortKey}
			cohortMap[cohortKey] = coh
		}
		if displayMonths > coh.MaxMonths {
			coh.MaxMonths = displayMonths
		}
		coh.Rows = append(coh.Rows, row)
	}

	cohorts := make([]MonthlyCollectionCohort, 0, len(cohortMap))
	for i := len(cohortMonths) - 1; i >= 0; i-- {
		m := cohortMonths[i]
		coh, ok := cohortMap[m]
		if !ok {
			continue
		}
		startMonth, _ := time.Parse("2006-01", coh.Month)
		lastMonth := startMonth
		for _, row := range coh.Rows {
			if len(row.Months) == 0 {
				continue
			}
			first, _ := time.Parse("2006-01", row.Months[0].Month)
			last, _ := time.Parse("2006-01", row.Months[len(row.Months)-1].Month)
			if first.Before(startMonth) {
				startMonth = first
			}
			if last.After(lastMonth) {
				lastMonth = last
			}
		}
		coh.MaxMonths = (lastMonth.Year()-startMonth.Year())*12 + int(lastMonth.Month()-startMonth.Month()) + 1
		labels := make([]string, 0, coh.MaxMonths)
		for i := 0; i < coh.MaxMonths; i++ {
			labels = append(labels, startMonth.AddDate(0, i, 0).Format("2006-01"))
		}
		coh.MonthLabels = labels
		cohorts = append(cohorts, *coh)
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"from":    from.Format("2006-01"),
		"to":      to.Format("2006-01"),
		"cohorts": cohorts,
	})
}
