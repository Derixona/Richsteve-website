package models

import "time"

// AcademicSession represents a school year (e.g., 2026/2027)
type AcademicSession struct {
	ID     int    `json:"id" db:"id"`
	Name   string `json:"name" db:"name"`
	Status string `json:"status" db:"status"` // active, inactive
	// RegistrationOpen is the admin-controlled window for PUBLIC student
	// registration. It is deliberately independent of Status: a session is
	// active all year, while its intake opens and closes within it, so
	// "active with registration closed" is a normal state and not a
	// contradiction. Only the active session can be opened; see
	// AcademicSessionHandler.SetRegistration and helpers.RegistrationState.
	RegistrationOpen bool      `json:"registration_open" db:"registration_open"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
}

// Term represents a school term (First Term, Second Term, Third Term)
type Term struct {
	ID        int       `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	SessionID int       `json:"session_id" db:"session_id"`
	Status    string    `json:"status" db:"status"` // draft, active, closed
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// Class represents an official school class
type Class struct {
	ID        int       `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"` // Primary 1-6, JSS 1-3, SS 1-3
	Arm       *string   `json:"arm" db:"arm"`   // Optional: A, B, C for streams
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// Subject represents a school subject
type Subject struct {
	ID        int       `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	Code      *string   `json:"code" db:"code"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// ClassSubject represents the relationship between classes and subjects
type ClassSubject struct {
	ID        int       `json:"id" db:"id"`
	ClassID   int       `json:"class_id" db:"class_id"`
	SubjectID int       `json:"subject_id" db:"subject_id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// ResultPublication tracks when results are published for a class
type ResultPublication struct {
	ID          int        `json:"id" db:"id"`
	ClassID     int        `json:"class_id" db:"class_id"`
	SessionID   int        `json:"session_id" db:"session_id"`
	TermID      int        `json:"term_id" db:"term_id"`
	Status      string     `json:"status" db:"status"` // draft, compiled, published
	PublishedAt *time.Time `json:"published_at" db:"published_at"`
	PublishedBy *string    `json:"published_by" db:"published_by"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at" db:"updated_at"`
}

// ResultAuditLog tracks all changes to results
type ResultAuditLog struct {
	ID        int         `json:"id" db:"id"`
	ResultID  int         `json:"result_id" db:"result_id"`
	Action    string      `json:"action" db:"action"` // created, updated, published
	ChangedBy *string     `json:"changed_by" db:"changed_by"`
	OldValues interface{} `json:"old_values" db:"old_values"` // JSON
	NewValues interface{} `json:"new_values" db:"new_values"` // JSON
	ChangedAt time.Time   `json:"changed_at" db:"changed_at"`
}

// ParentChild represents the relationship between parents and students
type ParentChild struct {
	ID        int       `json:"id" db:"id"`
	ParentID  int       `json:"parent_id" db:"parent_id"`
	StudentID int       `json:"student_id" db:"student_id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// PromotionHistory records a student's class change (or graduation) at the
// end of a term, preserving academic history instead of overwriting it.
type PromotionHistory struct {
	ID                int       `json:"id" db:"id"`
	StudentID         int       `json:"student_id" db:"student_id"`
	PreviousClass     string    `json:"previous_class" db:"previous_class"`
	NewClass          *string   `json:"new_class" db:"new_class"` // NULL when Status == "graduated"
	AcademicSessionID int       `json:"academic_session_id" db:"academic_session_id"`
	PromotedAt        time.Time `json:"promoted_at" db:"promoted_at"`
	PromotedBy        string    `json:"promoted_by" db:"promoted_by"`
	Status            string    `json:"status" db:"status"` // promoted, graduated
}

// PromotionPath defines the standard next class for every official class.
// SS 3 intentionally has no entry -- SS 3 students graduate instead of
// being promoted to another active class.
var PromotionPath = map[string]string{
	"Primary 1": "Primary 2",
	"Primary 2": "Primary 3",
	"Primary 3": "Primary 4",
	"Primary 4": "Primary 5",
	"Primary 5": "Primary 6",
	"Primary 6": "JSS 1",
	"JSS 1":     "JSS 2",
	"JSS 2":     "JSS 3",
	"JSS 3":     "SS 1",
	"SS 1":      "SS 2",
	"SS 2":      "SS 3",
}

// OfficialClasses lists every class in promotion order, from the youngest
// to the graduating class. This is the single source of truth reused by
// registration, result entry, promotion, and reporting.
var OfficialClasses = []string{
	"Primary 1", "Primary 2", "Primary 3", "Primary 4", "Primary 5", "Primary 6",
	"JSS 1", "JSS 2", "JSS 3",
	"SS 1", "SS 2", "SS 3",
}
