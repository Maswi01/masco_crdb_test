package models

import "time"

type Payment struct {
	ID             int       `json:"id"`
	MandateID      int       `json:"mandate_id"`
	CustomerID     int       `json:"customer_id"`
	CustomerName   string    `json:"customer_name"`
	BranchName     string    `json:"branch_name"`
	CheckNumber    string    `json:"check_number"`
	Amount         float64   `json:"amount"`
	PaymentDate    time.Time `json:"payment_date"`
	Status         string    `json:"status"`
	ProcessedBy    *string   `json:"processed_by,omitempty"`
	TransactionRef *string   `json:"transaction_reference,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}
