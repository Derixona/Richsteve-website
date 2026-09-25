package models

import "time"

type Teacher struct {
	FullName       string    `json:"full_name" db:"full_name"`
	PhoneNumber    string    `json:"phone_number" db:"phone_number"`
	Email          string    `json:"email" db:"email"`
	EmployeeNumber string    `json:"employee_number" db:"employee_number"`
	Subject        string    `json:"subject" db:"subject"`
	EmployeeRole   string    `json:"employee_role" db:"employee_role"`
	UserName       string    `json:"user_name" db:"user_name"`
	PasswordHashed string    `json:"-" db:"password_hashed"`
	IsFirstLogin   bool      `json:"is_first_login" db:"is_first_login"`
	IsPresent      bool      `json:"is_present" db:"is_present"`
	LastPresentAt  time.Time `json:"last_present_at" db:"last_present_at"`
	AvatarPath     string    `json:"avatar_path" db:"avatar_path"`
	Role           string    `json:"role" db:"role"`
	ID             int       `json:"id" db:"id"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}
