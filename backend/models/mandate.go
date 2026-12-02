package models

import "time"

type Mandate struct {
	ID                int       `json:"id"`
	CustomerID        int       `json:"customer_id"`
	CustomerName      string    `json:"customer_name"`
	CheckNumber       string    `json:"check_number"`
	BranchName        string    `json:"branch_name"`
	TotalAmount       float64   `json:"total_amount"`
	InstallmentAmount float64   `json:"installment_amount"`
	StartDate         time.Time `json:"start_date"`
	EndDate           time.Time `json:"end_date"`
	Frequency         int       `json:"frequency"`
	FrequencyType     string    `json:"frequency_type"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
}
