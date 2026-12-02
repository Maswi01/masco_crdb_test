package models

import "time"

type Customer struct {
	ID            int       `json:"id"`
	FirstName     string    `json:"first_name"`
	MiddleName    *string   `json:"middle_name,omitempty"`
	Surname       string    `json:"surname"`
	CheckNumber   string    `json:"check_number"`
	AccountNumber string    `json:"account_number"`
	PhoneNumber   *string   `json:"phone_number,omitempty"`
	BranchID      int       `json:"branch_id"`
	BranchName    string    `json:"branch_name"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}
