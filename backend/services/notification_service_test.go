package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the half of a payment receipt that is neither the message
// nor the decision: WHO GETS TOLD, AND BY WHICH MAILER.
//
// The message bodies belong to the email package and are not restated here.
// What is asserted is the routing NotifyPayment performs -- the student through
// email.SendPaymentReceipt and each linked guardian through
// email.SendPaymentReceiptToParent -- because getting it wrong is invisible
// from either side. A version that sent the student's receipt to the parents,
// or one generic receipt to both, or only the first guardian on the account,
// compiles, delivers mail, and is only discovered when a family reads the
// wrong child's name.
//
// The mailers are swapped for recorders rather than stubbed out to nothing, so
// the assertions are about which function was handed which recipient. That is
// the property; that a mail server was reachable is not.

const (
	receiptTestStudentID = 41
	receiptTestPaymentID = 92
	receiptTestAmount    = 15000.00
)

func receiptTestStudent() models.Student {
	return models.Student{
		ID:        receiptTestStudentID,
		FullName:  "Ada Okoro",
		Email:     "ada@example.com",
		RegNumber: "RCCU/2026/001",
	}
}

func receiptTestPayment() models.Payment {
	return models.Payment{
		ID:             receiptTestPaymentID,
		StudentID:      receiptTestStudentID,
		PaidBy:         "Chidi Okoro",
		AmountPaid:     receiptTestAmount,
		DatePaid:       time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC),
		PaymentSucceed: true,
		PaymentMethod:  "paystack",
		FeeType:        "Tuition",
	}
}

// receiptCalls records what each mailer was handed.
type receiptCalls struct {
	// students is every models.Student passed to email.SendPaymentReceipt.
	students []models.Student
	// parents is every (parent, student) pair passed to
	// email.SendPaymentReceiptToParent, in the order the mailer was called.
	parents []models.Parent
	// parentStudents mirrors parents, so a test can check that each guardian's
	// receipt names the child the payment was actually made for.
	parentStudents []models.Student
}

// sealReceiptMailers swaps the two mailers NotifyPayment routes to, for the
// duration of a test. Every receipt that would have been sent is recorded
// instead, so the assertions can name the recipients.
//
// failFor decides which guardian deliveries fail, standing in for one parent's
// mailbox being unreachable. It is passed the parent so a test can pick out a
// specific one. Returning an error for the student's own receipt is driven by
// failStudent instead, since that is a different mailer.
func sealReceiptMailers(t *testing.T, failStudent bool, failFor func(models.Parent) bool) *receiptCalls {
	t.Helper()

	calls := &receiptCalls{}
	previousStudent := sendStudentPaymentReceipt
	previousParent := sendParentPaymentReceipt

	sendStudentPaymentReceipt = func(student models.Student, _ models.Payment) error {
		calls.students = append(calls.students, student)
		if failStudent {
			return errors.New("smtp: connection refused")
		}
		return nil
	}
	sendParentPaymentReceipt = func(parent models.Parent, student models.Student, _ models.Payment) error {
		calls.parents = append(calls.parents, parent)
		calls.parentStudents = append(calls.parentStudents, student)
		if failFor != nil && failFor(parent) {
			return errors.New("smtp: connection refused")
		}
		return nil
	}

	t.Cleanup(func() {
		sendStudentPaymentReceipt = previousStudent
		sendParentPaymentReceipt = previousParent
	})
	return calls
}

// expectLinkedParents queues the parent_children lookup NotifyPayment makes.
//
// The expectation names the join rather than matching the query loosely,
// because which relationship is read is part of the requirement: parent_children
// is the link the rest of this application authorises against, and the legacy
// parents.child_reg_number column is not -- a student can have several guardians
// on their account, and only one of them is named there.
//
// sms_consent is carried here too, because the same row answers both questions
// NotifyPayment asks: who should receive the receipt, and who among them agreed
// to be texted. The models.Parent passed in supplies it, so a test can opt a
// guardian into SMS simply by setting the field.
func expectLinkedParents(mock sqlmock.Sqlmock, studentID int, parents ...models.Parent) {
	rows := sqlmock.NewRows([]string{
		"id", "full_name", "email", "phone_number", "user_name", "role", "is_first_login", "created_at",
		"sms_consent",
	})
	for _, p := range parents {
		rows.AddRow(p.ID, p.FullName, p.Email, p.PhoneNumber, p.UserName, p.Role, p.IsFirstLogin, p.CreatedAt,
			p.SMSConsent)
	}

	mock.ExpectQuery(`JOIN parent_children pc ON p\.id = pc\.parent_id`).
		WithArgs(studentID).
		WillReturnRows(rows)
}

func newReceiptTestService(t *testing.T) (*NotificationService, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	return NewNotificationService(db), mock
}

// TestNotifyPaymentSendsTheStudentAndEveryParentTheirOwnMessage is the routing
// requirement in one test.
//
// The student's receipt goes through email.SendPaymentReceipt, and each linked
// guardian's goes through email.SendPaymentReceiptToParent -- which is to say
// the two parties receive the two DIFFERENT messages the email package
// defines, rather than one body sent to everybody. The bug this pins down is
// the one that was there before: a single generic "Payment Notification"
// message, identical for the student and their parents, composed in this
// package instead of the mailer's own.
//
// Two guardians are linked deliberately. A student with one parent cannot tell
// "each linked parent" apart from "the first one found", and the account model
// here allows more than one.
func TestNotifyPaymentSendsTheStudentAndEveryParentTheirOwnMessage(t *testing.T) {
	student := receiptTestStudent()
	payment := receiptTestPayment()
	mother := models.Parent{ID: 7, FullName: "Chidi Okoro", Email: "chidi@example.com"}
	father := models.Parent{ID: 8, FullName: "Ngozi Okoro", Email: "ngozi@example.com"}

	service, mock := newReceiptTestService(t)
	calls := sealReceiptMailers(t, false, nil)
	expectLinkedParents(mock, receiptTestStudentID, mother, father)

	if err := service.NotifyPayment(student, payment); err != nil {
		t.Fatalf("notifying the family of an approved payment returned %v, want nil", err)
	}

	if len(calls.students) != 1 {
		t.Errorf("the student's receipt was sent %d time(s), want 1", len(calls.students))
	} else if calls.students[0].ID != receiptTestStudentID {
		t.Errorf("the student's receipt was addressed to student %d, want %d",
			calls.students[0].ID, receiptTestStudentID)
	}

	if len(calls.parents) != 2 {
		t.Fatalf("the parent receipt was sent %d time(s), want 2 -- one for each linked "+
			"guardian. A family with two guardians on the account gets told once per "+
			"guardian, not once in total.", len(calls.parents))
	}
	got := map[int]string{calls.parents[0].ID: calls.parents[0].Email, calls.parents[1].ID: calls.parents[1].Email}
	for _, want := range []models.Parent{mother, father} {
		if got[want.ID] != want.Email {
			t.Errorf("parent %d (%s) was not sent a receipt; the parents that were sent one "+
				"are %v", want.ID, want.Email, got)
		}
	}

	// Each guardian's receipt must name the child the payment was made for --
	// that is the field that makes a parent's receipt different from the
	// student's, and it comes from the student the caller identified, not from
	// the parent's own row.
	for i, s := range calls.parentStudents {
		if s.ID != receiptTestStudentID {
			t.Errorf("parent receipt %d was written about student %d, want %d",
				i, s.ID, receiptTestStudentID)
		}
	}
}

// TestOneParentsFailureDoesNotStopTheOthers is the delivery rule for an account
// with more than one guardian.
//
// A parent's mailbox being unreachable is a fault on one address, and the other
// guardians are not implicated in it. Returning at the first failure would leave
// the rest of the family uninformed about a payment the school has already
// accepted -- and the acceptance is a fact by the time this runs, so nobody's
// receipt is restored by withholding anyone else's.
func TestOneParentsFailureDoesNotStopTheOthers(t *testing.T) {
	student := receiptTestStudent()
	payment := receiptTestPayment()
	unreachable := models.Parent{ID: 7, FullName: "Chidi Okoro", Email: "chidi@example.com"}
	reachable := models.Parent{ID: 8, FullName: "Ngozi Okoro", Email: "ngozi@example.com"}

	service, mock := newReceiptTestService(t)
	calls := sealReceiptMailers(t, false, func(p models.Parent) bool { return p.ID == unreachable.ID })
	expectLinkedParents(mock, receiptTestStudentID, unreachable, reachable)

	if err := service.NotifyPayment(student, payment); err != nil {
		t.Fatalf("one guardian's delivery failing returned %v, want nil -- the student's "+
			"receipt reached them, and a parent's mailbox is not the caller's error", err)
	}

	if len(calls.parents) != 2 {
		t.Fatalf("the parent receipt was attempted %d time(s), want 2: the second guardian "+
			"must still be sent theirs after the first fails.\nsent to: %v",
			len(calls.parents), calls.parents)
	}
	if calls.parents[1].ID != reachable.ID {
		t.Errorf("the guardian sent a receipt after the failure was parent %d, want %d",
			calls.parents[1].ID, reachable.ID)
	}
}

// TestAStudentDeliveryFailureIsReportedAndDoesNotStopTheParents is the same
// rule across the two mailers, and it is the one case where an error comes back.
//
// The student's failure is returned because it is the caller's own delivery
// problem and the caller logs it -- but it is not a reason to skip the parents.
// A bounced student address is the normal case this has to survive: school
// accounts are issued by the office and a student may never have logged in,
// while the guardian paying the fees is the party who most needs the receipt.
func TestAStudentDeliveryFailureIsReportedAndDoesNotStopTheParents(t *testing.T) {
	student := receiptTestStudent()
	payment := receiptTestPayment()
	mother := models.Parent{ID: 7, FullName: "Chidi Okoro", Email: "chidi@example.com"}

	service, mock := newReceiptTestService(t)
	calls := sealReceiptMailers(t, true, nil)
	expectLinkedParents(mock, receiptTestStudentID, mother)

	err := service.NotifyPayment(student, payment)
	if err == nil {
		t.Error("the student's receipt failed to send and NotifyPayment returned nil, so the " +
			"caller has no way to log it")
	} else if !strings.Contains(err.Error(), "student") {
		t.Errorf("the error returned is %q. It should say which delivery failed; the caller "+
			"logs it and cannot tell a parent's failure from the student's otherwise.", err)
	}

	if len(calls.parents) != 1 {
		t.Fatalf("the student's delivery failed and %d parent receipt(s) were sent, want 1. "+
			"The student and guardian deliveries are independent.", len(calls.parents))
	}
}

// TestNotifyPaymentWritesNothingToTheDatabase guards the boundary between
// notifying and recording.
//
// NotifyPayment sends mail and does nothing else. The approval that caused it is
// already committed, and this method must not write anything of its own: a
// receipt that failed, or a parent row it decided to touch, would otherwise be
// able to change what the school recorded about the payment. sqlmock fails the
// test on any statement that was not queued, and the only one queued here is the
// read of the student's guardians.
func TestNotifyPaymentWritesNothingToTheDatabase(t *testing.T) {
	service, mock := newReceiptTestService(t)
	calls := sealReceiptMailers(t, false, nil)
	expectLinkedParents(mock, receiptTestStudentID)

	if err := service.NotifyPayment(receiptTestStudent(), receiptTestPayment()); err != nil {
		t.Fatalf("NotifyPayment returned %v, want nil", err)
	}
	if len(calls.parents) != 0 {
		t.Errorf("a student with no linked guardian produced %d parent receipt(s)", len(calls.parents))
	}
}
