package models

import "time"

type Payment struct {
	ID               int        `json:"id" db:"id"`
	StudentID        int        `json:"student_id" db:"student_id"`
	StudentRegNumber string     `json:"student_reg_number" db:"student_reg_number"`
	StudentClass     string     `json:"student_class" db:"student_class"`
	StudentName      string     `json:"student_name" db:"student_name"`
	PaidBy           string     `json:"paid_by" db:"paid_by"`
	AmountPaid       float64    `json:"amount_paid" db:"amount_paid"`
	DatePaid         time.Time  `json:"date_paid" db:"date_paid"`
	PaymentSucceed   bool       `json:"payment_succeed" db:"payment_succeed"`
	PaymentMethod    string     `json:"payment_method" db:"payment_method"`
	ApprovedBy       string     `json:"approved_by" db:"approved_by"`
	ApprovedAt       *time.Time `json:"approved_at" db:"approved_at"`
}
