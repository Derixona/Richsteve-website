package services

import (
	"database/sql"
	"fmt"
	"log"
	"school-backend/models"
)

// ParentService handles parent-related operations
type ParentService struct {
	DB *sql.DB
}

// NewParentService creates a new parent service instance
func NewParentService(db *sql.DB) *ParentService {
	return &ParentService{DB: db}
}

// GetParentChildren retrieves all children linked to a parent
func (ps *ParentService) GetParentChildren(parentID int) ([]models.Student, error) {
	query := `
		SELECT s.id, s.full_name, s.email, s.class, s.session, s.reg_number, s.phone_number,
		       s.user_name, s.role, s.is_first_login, s.created_at, s.avatar_path
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id AND pc.verification_status = 'verified'
		WHERE pc.parent_id = $1 AND s.is_active = TRUE
		ORDER BY s.full_name
	`

	rows, err := ps.DB.Query(query, parentID)
	if err != nil {
		return nil, fmt.Errorf("query children: %w", err)
	}
	defer rows.Close()

	var students []models.Student
	for rows.Next() {
		var s models.Student
		// The last SELECT column is s.avatar_path, so the last Scan target must
		// be AvatarPath. It previously read &s.PasswordHashed, which shifted the
		// values: every Student returned here carried an avatar URL in its
		// PasswordHashed field and an empty AvatarPath, so any password check
		// against one of these rows would fail and the child's photo would never
		// render.
		if err := rows.Scan(&s.ID, &s.FullName, &s.Email, &s.Class, &s.Session,
			&s.RegNumber, &s.PhoneNumber, &s.UserName, &s.Role, &s.IsFirstLogin,
			&s.CreatedAt, &s.AvatarPath); err != nil {
			return nil, fmt.Errorf("scan student: %w", err)
		}
		students = append(students, s)
	}

	return students, rows.Err()
}

// LinkParentToStudent creates a parent-child relationship
func (ps *ParentService) LinkParentToStudent(parentID, studentID int) error {
	// Check if parent exists
	var pcount int
	if err := ps.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE id = $1", parentID).Scan(&pcount); err != nil || pcount == 0 {
		return fmt.Errorf("parent not found")
	}

	// Check if student exists
	var scount int
	if err := ps.DB.QueryRow("SELECT COUNT(*) FROM students WHERE id = $1", studentID).Scan(&scount); err != nil || scount == 0 {
		return fmt.Errorf("student not found")
	}

	// Insert relationship
	_, err := ps.DB.Exec(
		"INSERT INTO parent_children (parent_id, student_id) VALUES ($1, $2) ON CONFLICT (parent_id, student_id) DO NOTHING",
		parentID, studentID,
	)
	if err != nil {
		return fmt.Errorf("link parent to student: %w", err)
	}

	return nil
}

// LinkVerifiedParentToStudent records a link the school office has verified, saying who
// verified it. A link that already exists but was never verified becomes verified.
//
// verification_status is what grants a parent access to a student's records, and until
// this existed nothing ever set it: every link stayed 'pending_verification', so no
// parent's dashboard could show a child (RSA-041).
func (ps *ParentService) LinkVerifiedParentToStudent(parentID, studentID int, verifiedBy string) error {
	_, err := ps.DB.Exec(`
		INSERT INTO parent_children (parent_id, student_id, verification_status, verified_at, verified_by)
		VALUES ($1, $2, 'verified', NOW(), $3)
		ON CONFLICT (parent_id, student_id) DO UPDATE
		SET verification_status = 'verified', verified_at = NOW(), verified_by = EXCLUDED.verified_by
		WHERE parent_children.verification_status <> 'verified'`,
		parentID, studentID, verifiedBy)
	if err != nil {
		return fmt.Errorf("verify parent link: %w", err)
	}
	return nil
}

// UnlinkParentFromStudent removes a parent-child relationship
func (ps *ParentService) UnlinkParentFromStudent(parentID, studentID int) error {
	result, err := ps.DB.Exec(
		"DELETE FROM parent_children WHERE parent_id = $1 AND student_id = $2",
		parentID, studentID,
	)
	if err != nil {
		return fmt.Errorf("unlink parent from student: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return fmt.Errorf("parent-child relationship not found")
	}

	return nil
}

// GetParentByRegNumber retrieves a parent by child's registration number
func (ps *ParentService) GetParentByRegNumber(childRegNumber string) (*models.Parent, error) {
	var parent models.Parent

	// First find the student by registration number
	var studentID int
	if err := ps.DB.QueryRow("SELECT id FROM students WHERE reg_number = $1", childRegNumber).Scan(&studentID); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("student not found")
		}
		return nil, fmt.Errorf("query student: %w", err)
	}

	// Then find the parent linked to this student
	if err := ps.DB.QueryRow(`
		SELECT p.id, p.full_name, p.email, p.phone_number, p.user_name, p.role, p.is_first_login, p.created_at, p.sms_consent
		FROM parents p
		JOIN parent_children pc ON p.id = pc.parent_id
		WHERE pc.student_id = $1
		LIMIT 1
	`, studentID).Scan(&parent.ID, &parent.FullName, &parent.Email, &parent.PhoneNumber,
		&parent.UserName, &parent.Role, &parent.IsFirstLogin, &parent.CreatedAt, &parent.SMSConsent); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("parent not found for this child")
		}
		return nil, fmt.Errorf("query parent: %w", err)
	}

	return &parent, nil
}

// VerifyParentChildRelationship checks if a parent is linked to a student
func (ps *ParentService) VerifyParentChildRelationship(parentID, studentID int) (bool, error) {
	var count int
	if err := ps.DB.QueryRow(
		"SELECT COUNT(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2",
		parentID, studentID,
	).Scan(&count); err != nil {
		return false, fmt.Errorf("verify relationship: %w", err)
	}

	return count > 0, nil
}

// GetAllStudentParents retrieves all parents linked to a student
func (ps *ParentService) GetAllStudentParents(studentID int) ([]models.Parent, error) {
	query := `
		SELECT p.id, p.full_name, p.email, p.phone_number, p.user_name, p.role, p.is_first_login, p.created_at, p.sms_consent
		FROM parents p
		JOIN parent_children pc ON p.id = pc.parent_id
		WHERE pc.student_id = $1 AND p.is_active = TRUE AND pc.verification_status = 'verified'
		ORDER BY p.full_name
	`

	rows, err := ps.DB.Query(query, studentID)
	if err != nil {
		return nil, fmt.Errorf("query parents: %w", err)
	}
	defer rows.Close()

	var parents []models.Parent
	for rows.Next() {
		var p models.Parent
		if err := rows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber,
			&p.UserName, &p.Role, &p.IsFirstLogin, &p.CreatedAt, &p.SMSConsent); err != nil {
			return nil, fmt.Errorf("scan parent: %w", err)
		}
		parents = append(parents, p)
	}

	return parents, rows.Err()
}

// MigrateParentChildRelationships migrates existing parent-child data from child_reg_number field
// This should be run once during data migration
func (ps *ParentService) MigrateParentChildRelationships() (int, error) {
	// Get all parents with child_reg_number set
	rows, err := ps.DB.Query("SELECT id, child_reg_number FROM parents WHERE child_reg_number IS NOT NULL AND child_reg_number != ''")
	if err != nil {
		return 0, fmt.Errorf("query parents: %w", err)
	}
	defer rows.Close()

	migratedCount := 0
	for rows.Next() {
		var parentID int
		var childRegNumber string
		if err := rows.Scan(&parentID, &childRegNumber); err != nil {
			log.Printf("Error scanning parent: %v", err)
			continue
		}

		// Find student by registration number
		var studentID int
		if err := ps.DB.QueryRow("SELECT id FROM students WHERE reg_number = $1", childRegNumber).Scan(&studentID); err != nil {
			log.Printf("Warning: Could not find student with reg number %s for parent %d: %v", childRegNumber, parentID, err)
			continue
		}

		// Link parent to student
		if err := ps.LinkParentToStudent(parentID, studentID); err != nil {
			log.Printf("Warning: Could not link parent %d to student %d: %v", parentID, studentID, err)
			continue
		}

		migratedCount++
	}

	return migratedCount, rows.Err()
}
