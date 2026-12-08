package models

import "time"

type Parent struct {
	Status         string    `json:"status" db:"status"`
	ID             int       `json:"id" db:"id"`
	FullName       string    `json:"full_name" db:"full_name"`
	PhoneNumber    string    `json:"phone_number" db:"phone_number"`
	Email          string    `json:"email" db:"email"`
	UserName       string    `json:"user_name" db:"user_name"`
	PasswordHashed string    `json:"-" db:"password_hashed"`
	TempPassword   string    `json:"-" db:"-"`
	IsFirstLogin   bool      `json:"is_first_login" db:"is_first_login"`
	Role           string    `json:"role" db:"role"`
	ChildRegNumber string    `json:"child_reg_number" db:"child_reg_number"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`

	// SMSConsent records whether this guardian agreed to receive
	// transactional SMS. It defaults to FALSE in the database and is set only
	// by the registration form the office submits on their behalf -- see
	// migrations/023_sms_notifications.sql. Nothing may text a parent whose
	// value is false, and there is no code path that infers consent from the
	// mere presence of a phone number.
	SMSConsent bool `json:"sms_consent" db:"sms_consent"`
}
