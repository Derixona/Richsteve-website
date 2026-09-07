package models

import "time"

type Student struct {
	FullName       string    `json:"full_name" db:"full_name"`
	PhoneNumber    string    `json:"phone_number" db:"phone_number"`
	Email          string    `json:"email" db:"email"`
	Class          string    `json:"class" db:"class"`
	Session        string    `json:"session" db:"session"`
	Payment        int       `json:"payment" db:"payment"`
	RegNumber      string    `json:"reg_number" db:"reg_number"`
	UserName       string    `json:"user_name" db:"user_name"`
	PasswordHashed string    `json:"-" db:"password_hashed"`
	TempPassword   string    `json:"-" db:"-"`
	IsFirstLogin   bool      `json:"is_first_login" db:"is_first_login"`
	Role           string    `json:"role" db:"role"`
	ID             int       `json:"id" db:"id"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}
