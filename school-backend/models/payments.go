package models

import "time"

// Payment status values. payment_status is the authoritative, server-set
// state of a Paystack transaction -- it is only ever moved to "success"
// after the backend independently verifies the transaction with Paystack.
const (
	PaymentStatusPending   = "pending"
	PaymentStatusSuccess   = "success"
	PaymentStatusFailed    = "failed"
	PaymentStatusAbandoned = "abandoned"
)

type Payment struct {
	ID                int        `json:"id" db:"id"`
	StudentID         int        `json:"student_id" db:"student_id"`
	StudentRegNumber  string     `json:"student_reg_number" db:"student_reg_number"`
	StudentClass      string     `json:"student_class" db:"student_class"`
	StudentName       string     `json:"student_name" db:"student_name"`
	PaidBy            string     `json:"paid_by" db:"paid_by"`
	AmountPaid        float64    `json:"amount_paid" db:"amount_paid"`
	DatePaid          time.Time  `json:"date_paid" db:"date_paid"`
	PaymentSucceed    bool       `json:"payment_succeed" db:"payment_succeed"`
	PaymentMethod     string     `json:"payment_method" db:"payment_method"`
	ApprovedBy        string     `json:"approved_by" db:"approved_by"`
	ApprovedAt        *time.Time `json:"approved_at" db:"approved_at"`
	PaymentReference  string     `json:"payment_reference" db:"payment_reference"`
	PaymentStatus     string     `json:"payment_status" db:"payment_status"`
	FeeType           string     `json:"fee_type" db:"fee_type"`
	AcademicSessionID *int       `json:"academic_session_id" db:"academic_session_id"`
	TermID            *int       `json:"term_id" db:"term_id"`
	Gateway           string     `json:"gateway" db:"gateway"`
	VerifiedAt        *time.Time `json:"verified_at" db:"verified_at"`
}

// FeeStructure represents the amount due for a fee type in a given
// class/session/term, defined centrally by the school administration.
type FeeStructure struct {
	ID        int       `json:"id" db:"id"`
	ClassID   int       `json:"class_id" db:"class_id"`
	SessionID int       `json:"session_id" db:"session_id"`
	TermID    int       `json:"term_id" db:"term_id"`
	FeeType   string    `json:"fee_type" db:"fee_type"`
	Amount    float64   `json:"amount" db:"amount"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
