package models

import "time"

// Student status values. GRADUATED students are preserved permanently and
// excluded from normal active-class listings; INACTIVE/TRANSFERRED cover
// students who have left the school without graduating. PENDING covers a
// self-registration that the school office has not yet approved -- such an
// account cannot log in and is not counted as a student in any class listing.
const (
	StudentStatusActive      = "active"
	StudentStatusGraduated   = "graduated"
	StudentStatusInactive    = "inactive"
	StudentStatusTransferred = "transferred"
	StudentStatusPending     = "pending"
)

// DepartureReasons are the approved reasons a student may leave the school
// without graduating, keyed by the value stored in students.departure_reason.
// Graduation is deliberately not in this list: it is recorded through the
// status/graduated_at/graduation_session_id columns instead, so a student who
// transferred or withdrew is never reported as an academic graduate.
var DepartureReasons = map[string]string{
	"transfer":   "School transfer",
	"withdrawal": "Withdrawal",
	"relocation": "Family relocation",
	"other":      "Other (see note)",
}

// DepartureStatusForReason maps an approved departure reason to the lifecycle
// status it sets. Only a genuine move to another school becomes
// 'transferred'; every other reason becomes 'inactive', so the two are not
// conflated in reports.
func DepartureStatusForReason(reason string) string {
	if reason == "transfer" {
		return StudentStatusTransferred
	}
	return StudentStatusInactive
}

// DepartureReasonLabel is the human-readable form of a stored reason. Unknown
// values (e.g. a reason recorded before this list existed) are returned
// unchanged rather than hidden.
func DepartureReasonLabel(reason string) string {
	if label, ok := DepartureReasons[reason]; ok {
		return label
	}
	return reason
}

// StudentStatusLabel is the human-readable form of a lifecycle status, used
// wherever a status is shown to staff.
func StudentStatusLabel(status string) string {
	switch status {
	case StudentStatusActive:
		return "Active"
	case StudentStatusGraduated:
		return "Graduated"
	case StudentStatusTransferred:
		return "Transferred"
	case StudentStatusInactive:
		return "Left school"
	case StudentStatusPending:
		return "Awaiting approval"
	default:
		return status
	}
}

type Student struct {
	FullName            string     `json:"full_name" db:"full_name"`
	PhoneNumber         string     `json:"phone_number" db:"phone_number"`
	Email               string     `json:"email" db:"email"`
	Class               string     `json:"class" db:"class"`
	Session             string     `json:"session" db:"session"`
	Payment             int        `json:"payment" db:"payment"`
	RegNumber           string     `json:"reg_number" db:"reg_number"`
	UserName            string     `json:"user_name" db:"user_name"`
	PasswordHashed      string     `json:"-" db:"password_hashed"`
	TempPassword        string     `json:"-" db:"-"`
	IsFirstLogin        bool       `json:"is_first_login" db:"is_first_login"`
	Role                string     `json:"role" db:"role"`
	ID                  int        `json:"id" db:"id"`
	Gender              string     `json:"gender" db:"gender"`
	Status              string     `json:"status" db:"status"`
	IsActive            bool       `json:"is_active" db:"is_active"`
	AvatarPath          string     `json:"avatar_path" db:"avatar_path"`
	GraduationSessionID *int       `json:"graduation_session_id" db:"graduation_session_id"`
	GraduatedAt         *time.Time `json:"graduated_at" db:"graduated_at"`
	GraduatedBy         string     `json:"graduated_by" db:"graduated_by"`
	CreatedAt           time.Time  `json:"created_at" db:"created_at"`

	// SMSConsent records whether the applicant agreed, on the public
	// registration form, to receive transactional SMS. It defaults to FALSE in
	// the database -- see migrations/023_sms_notifications.sql -- so every
	// student who existed before SMS did is opted out, and opting in is an act
	// the applicant performs rather than one the school assumes.
	SMSConsent bool `json:"sms_consent" db:"sms_consent"`

	GuardianName         string `json:"guardian_name,omitempty" db:"guardian_name"`
	GuardianEmail        string `json:"guardian_email,omitempty" db:"guardian_email"`
	GuardianPhone        string `json:"guardian_phone,omitempty" db:"guardian_phone"`
	GuardianRelationship string `json:"guardian_relationship,omitempty" db:"guardian_relationship"`
}
