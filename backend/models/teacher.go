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
	// AssignedSubjects is computed (teacher_assignments -> subjects), never a
	// column: it is what the directory shows instead of the free-text subject.
	AssignedSubjects string `json:"assigned_subjects" db:"-"`
	// ClassID is the class to lead on onboarding/role-change and the current
	// leadership assignment on detail reads. It is not a teachers column.
	ClassID   int    `json:"class_id" db:"-"`
	ClassName string `json:"class_name,omitempty" db:"-"`
}
