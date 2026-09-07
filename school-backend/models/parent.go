package models

import "time"

type Parent struct {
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
}
