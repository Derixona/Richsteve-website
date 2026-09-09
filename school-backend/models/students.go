package models

import "time"

// Student status values. GRADUATED students are preserved permanently and
// excluded from normal active-class listings; INACTIVE/TRANSFERRED cover
// students who have left the school without graduating.
const (
	StudentStatusActive      = "active"
	StudentStatusGraduated   = "graduated"
	StudentStatusInactive    = "inactive"
	StudentStatusTransferred = "transferred"
)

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
}
