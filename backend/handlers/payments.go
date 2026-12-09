package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
)

type PaymentsHandler struct {
	DB *sql.DB
}

func (h *PaymentsHandler) ListPayments(w http.ResponseWriter, r *http.Request) {

}

// HandlePaymentCallback processes CRDB payment status callbacks
func (h *PaymentsHandler) HandlePaymentCallback(requestId string, status string, data CrdbPaymentStatusData, rawData json.RawMessage, logCallback func(string, string, int, string, *string, *float64, *string, json.RawMessage)) error {
	// Check if mandate exists and is Active
	var mandateID int
	var mandateStatus string
	var mandateTotalAmount float64
	// Restructured mandates share a request_id; the newest row is the current one.
	err := h.DB.QueryRow(`SELECT id, status, total_amount FROM mandates WHERE request_id = ? ORDER BY id DESC LIMIT 1`, requestId).Scan(&mandateID, &mandateStatus, &mandateTotalAmount)
	if err != nil {
		return err
	}

	if mandateStatus != "Active" {
		return sql.ErrNoRows // Mandate not active
	}

	// Normalize status
	paymentStatus := "Failed"
	switch strings.ToLower(status) {
	case "success":
		paymentStatus = "Successful"
	case "failed":
		paymentStatus = "Failed"
	case "insufficient_amount":
		paymentStatus = "Insufficient Amount"
	}

	// Set amount to 0 for failed/insufficient payments
	var amount *float64
	if data.Amount != nil {
		v := float64(*data.Amount)
		amount = &v
	}
	if paymentStatus != "Successful" {
		amount = new(float64)
		*amount = 0
	}

	// Replay protection: a callback repeating a known transaction reference is acknowledged
	// without recording (and crediting) the payment a second time.
	if paymentStatus == "Successful" && data.TransactionReference != nil && strings.TrimSpace(*data.TransactionReference) != "" {
		var existing int
		dupErr := h.DB.QueryRow(`SELECT COUNT(*) FROM payments WHERE mandate_id = ? AND transaction_reference = ? AND status = 'Successful'`, mandateID, *data.TransactionReference).Scan(&existing)
		if dupErr != nil {
			return dupErr
		}
		if existing > 0 {
			return nil
		}
	}

	// For successful payments, validate against mandate balance
	var finalAmount *float64
	var shouldCompleteMandate bool
	const graceTolerance = 1000.0 // 1000 TZS tolerance for rounding errors

	if paymentStatus == "Successful" && amount != nil {
		// Calculate total already paid (successful payments only)
		var totalPaid float64
		err := h.DB.QueryRow(`
			SELECT COALESCE(SUM(amount), 0) FROM payments 
			WHERE mandate_id = ? AND status = 'Successful'
		`, mandateID).Scan(&totalPaid)
		if err != nil {
			return err
		}

		remainingBalance := mandateTotalAmount - totalPaid
		newTotal := totalPaid + *amount

		// Check if payment would exceed mandate amount beyond tolerance
		if newTotal > mandateTotalAmount+graceTolerance {
			return sql.ErrNoRows // Reject overpayment
		}

		// If payment completes the mandate (within tolerance), cap it and mark as completed
		if newTotal >= mandateTotalAmount-graceTolerance {
			// Cap the amount to not exceed total_amount
			cappedAmount := remainingBalance
			finalAmount = &cappedAmount
			shouldCompleteMandate = true
		} else {
			finalAmount = amount
			shouldCompleteMandate = false
		}
	} else {
		finalAmount = amount
		shouldCompleteMandate = false
	}

	// Log callback
	logCallback("payment", requestId, int(data.Reference), status, data.Remarks, finalAmount, data.TransactionReference, rawData)

	// INSERT new payment record
	_, err = h.DB.Exec(`
		INSERT INTO payments (mandate_id, amount, status, transaction_reference, failure_reason, payment_date, processed_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW())
	`,
		mandateID,
		finalAmount,
		paymentStatus,
		data.TransactionReference,
		data.Remarks,
		data.CollectionDate)
	if err != nil {
		return err
	}

	// If mandate should be completed, update its status
	if shouldCompleteMandate {
		_, err = h.DB.Exec(`UPDATE mandates SET status = 'Completed' WHERE id = ?`, mandateID)
		if err != nil {
			return err
		}
	}

	return nil
}
