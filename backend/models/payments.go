package models

import "time"

// Payment status values. payment_status is the authoritative, server-set
// state of a Paystack transaction -- it is only ever moved to "success"
// after the backend independently verifies the transaction with Paystack.
//
// It says what the GATEWAY did, and nothing about what the school decided.
// A payment that Paystack confirmed is 'success' whether or not anyone at the
// school has looked at it yet; see ApprovalStatus below for that half.
const (
	PaymentStatusPending   = "pending"
	PaymentStatusSuccess   = "success"
	PaymentStatusFailed    = "failed"
	PaymentStatusAbandoned = "abandoned"
)

// Payment initialization lifecycle states (Migration 039). Independent from
// payment_status (gateway payment outcome) and approval_status (school review),
// tracking the cross-instance initialization/lease/checkout-persistence phase.
const (
	PaymentInitInitializing = "initializing"
	PaymentInitReady        = "ready"
	PaymentInitFailed       = "init_failed"
	PaymentInitUncertain    = "init_uncertain"
	PaymentInitSuperseded   = "superseded"
	PaymentInitManualReview = "manual_review_required"
)

// Principal allocation statuses (Migration 040).
const (
	PrincipalAllocUnallocated                 = "unallocated"
	PrincipalAllocVerifiedAwaitingApproval    = "verified_awaiting_approval"
	PrincipalAllocReconstructedAwaitingApp    = "reconstructed_awaiting_approval"
	PrincipalAllocAllocatedVerified           = "allocated_verified"
	PrincipalAllocReconstructedVerified       = "reconstructed_verified"
	PrincipalAllocManualReconciliationReq     = "manual_reconciliation_required"
	PrincipalAllocRejectedNoAllocation        = "rejected_no_allocation"
)

// Approval status values. approval_status is the school's own decision about a
// verified payment, and it is deliberately a SEPARATE column from
// payment_status rather than more values folded into it.
//
// The two answer different questions and can legitimately disagree:
//
//	payment_status = 'success', approval_status = 'pending'   the money is
//	    confirmed by Paystack and the office has not reviewed it. NOT paid.
//	payment_status = 'success', approval_status = 'approved'  the school has
//	    accepted it. This is the only combination that counts as paid.
//	payment_status = 'success', approval_status = 'rejected'  the money moved
//	    but the school did not accept the payment. NOT paid, and the fee
//	    remains outstanding so it can be paid again.
//
// Overloading payment_status with 'awaiting_approval' or 'rejected' would have
// destroyed the ability to state the first and third of those, and would have
// collided with the terminal-state logic in reconcilePayment that guarantees a
// payment settles exactly once.
//
// Only the Main Admin may set anything other than 'pending' here. That is
// enforced by PaymentHandler.UpdatePaymentStatus and by the route it is
// registered on, server-side in both cases -- never by hiding a button.
const (
	// PaymentApprovalPending means Paystack verified the transaction and the
	// school has not decided about it yet. This is what the Paystack flow
	// writes, and it is the state the admin payment queue is made of.
	PaymentApprovalPending = "pending"
	// PaymentApprovalApproved means the Main Admin accepted the payment. Only
	// this makes the amount count toward the student's paid balance, and only
	// reaching it sends the receipt.
	PaymentApprovalApproved = "approved"
	// PaymentApprovalRejected means the Main Admin declined the payment. The
	// Paystack transaction is left exactly as it is -- money genuinely moved --
	// and the fee stays outstanding.
	PaymentApprovalRejected = "rejected"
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
	ApprovalStatus    string     `json:"approval_status" db:"approval_status"`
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
