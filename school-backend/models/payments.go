package models

import "time"

type Payment struct {
	ID             int       `json:"id" db:"id"`
	StudentID      int       `json:"student_id" db:"student_id"`
	PaidBy         string    `json:"paid_by" db:"paid_by"`
	AmountPaid     float64   `json:"amount_paid" db:"amount_paid"`
	DatePaid       time.Time `json:"date_paid" db:"date_paid"`
	PaymentSucceed bool      `json:"payment_succeed" db:"payment_succeed"`
	PaymentMethod  string    `json:"payment_method" db:"payment_method"`
}
