package services

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"sort"
)

// ResultService handles all result-related calculations and database operations
type ResultService struct {
	DB *sql.DB
}

// NewResultService creates a new result service instance
func NewResultService(db *sql.DB) *ResultService {
	return &ResultService{DB: db}
}

// GradeThresholds defines the grade boundaries
var GradeThresholds = map[string]float64{
	"A": 75.0, // 75+
	"B": 65.0, // 65-74
	"C": 55.0, // 55-64
	"D": 40.0, // 40-54
	"E": 0.0,  // 0-39
}

// CalculateTotal computes the total score from CA and Exam scores
func (rs *ResultService) CalculateTotal(caScore, examScore float64) float64 {
	return caScore + examScore
}

// CalculateGrade determines the letter grade based on total score
func (rs *ResultService) CalculateGrade(totalScore float64) string {
	if totalScore >= GradeThresholds["A"] {
		return "A"
	} else if totalScore >= GradeThresholds["B"] {
		return "B"
	} else if totalScore >= GradeThresholds["C"] {
		return "C"
	} else if totalScore >= GradeThresholds["D"] {
		return "D"
	}
	return "E"
}

// CalculateRemark provides a text remark based on the grade
func (rs *ResultService) CalculateRemark(grade string) string {
	remarks := map[string]string{
		"A": "Excellent",
		"B": "Very Good",
		"C": "Good",
		"D": "Pass",
		"E": "Fail",
	}
	if remark, exists := remarks[grade]; exists {
		return remark
	}
	return "Unknown"
}

// StudentResult represents a student's result with calculated fields
type StudentResult struct {
	StudentID        int
	StudentName      string
	StudentRegNumber string
	CAScore          float64
	ExamScore        float64
	TotalScore       float64
	Grade            string
	Remark           string
	Average          float64
	Position         int
}

// CalculateAverages computes each student's average score across all subjects for a class/session/term
func (rs *ResultService) CalculateAverages(classID, sessionID, termID int) (map[int]float64, error) {
	query := `
		SELECT r.student_id, AVG(r.total_score) as average
		FROM results r
		WHERE r.class = (SELECT name FROM classes WHERE id = $1)
		  AND r.session = (SELECT name FROM academic_sessions WHERE id = $2)
		  AND r.term = (SELECT name FROM terms WHERE id = $3)
		GROUP BY r.student_id
	`

	rows, err := rs.DB.Query(query, classID, sessionID, termID)
	if err != nil {
		log.Printf("Error calculating averages: %v", err)
		return nil, fmt.Errorf("calculate averages: %w", err)
	}
	defer rows.Close()

	averages := make(map[int]float64)
	for rows.Next() {
		var studentID int
		var average float64
		if err := rows.Scan(&studentID, &average); err != nil {
			log.Printf("Error scanning average: %v", err)
			return nil, fmt.Errorf("scan average: %w", err)
		}
		averages[studentID] = average
	}

	return averages, rows.Err()
}

// CalculatePositions computes the rank/position of each student based on their average
// Handles ties consistently (e.g., if two students tie for 2nd, both get position 2, next is 4)
func (rs *ResultService) CalculatePositions(classID, sessionID, termID int) (map[int]int, error) {
	averages, err := rs.CalculateAverages(classID, sessionID, termID)
	if err != nil {
		return nil, err
	}

	// Create slice of averages sorted in descending order
	type studentAverage struct {
		studentID int
		average   float64
	}

	var sorted []studentAverage
	for studentID, average := range averages {
		sorted = append(sorted, studentAverage{studentID, average})
	}

	// Sort by average descending
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].average != sorted[j].average {
			return sorted[i].average > sorted[j].average
		}
		return sorted[i].studentID < sorted[j].studentID // Tie-breaker: by student ID
	})

	positions := make(map[int]int)
	for i, sa := range sorted {
		position := i + 1
		if i > 0 && sorted[i-1].average == sa.average {
			position = positions[sorted[i-1].studentID]
		}
		positions[sa.studentID] = position
	}

	return positions, nil
}

// ValidateResultCompletion checks if all results for a class/session/term are complete
func (rs *ResultService) ValidateResultCompletion(classID, sessionID, termID int) (complete bool, missingCount int, subjects []string, err error) {
	// Get all students in the class
	className := ""
	if err := rs.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return false, 0, nil, fmt.Errorf("get class name: %w", err)
	}

	sessionName := ""
	if err := rs.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return false, 0, nil, fmt.Errorf("get session name: %w", err)
	}

	termName := ""
	if err := rs.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return false, 0, nil, fmt.Errorf("get term name: %w", err)
	}

	// Get all subjects for this class
	subjectRows, err := rs.DB.Query(`
		SELECT s.name FROM subjects s
		JOIN class_subjects cs ON s.id = cs.subject_id
		WHERE cs.class_id = $1
	`, classID)
	if err != nil {
		return false, 0, nil, fmt.Errorf("get subjects: %w", err)
	}
	defer subjectRows.Close()

	var classSubjects []string
	for subjectRows.Next() {
		var subject string
		if err := subjectRows.Scan(&subject); err != nil {
			return false, 0, nil, fmt.Errorf("scan subject: %w", err)
		}
		classSubjects = append(classSubjects, subject)
	}

	if len(classSubjects) == 0 {
		return false, 0, nil, fmt.Errorf("no subjects found for class")
	}

	// For each subject, check if all students in the class have a result.
	// Counted by status, matching the roster the scores were entered against
	// (see GetStudentsForClassAndSubject) -- a mismatch here would make a
	// fully-entered class look permanently incomplete.
	studentCount := 0
	if err := rs.DB.QueryRow("SELECT COUNT(*) FROM students WHERE class = $1 AND status = 'active'", className).Scan(&studentCount); err != nil {
		return false, 0, nil, fmt.Errorf("count students: %w", err)
	}

	missingSubjects := []string{}
	for _, subject := range classSubjects {
		resultCount := 0
		if err := rs.DB.QueryRow(`
			SELECT COUNT(*) FROM results
			WHERE class = $1 AND session = $2 AND term = $3 AND subject = $4
		`, className, sessionName, termName, subject).Scan(&resultCount); err != nil {
			return false, 0, nil, fmt.Errorf("count results: %w", err)
		}

		if resultCount < studentCount {
			missingSubjects = append(missingSubjects, subject)
		}
	}

	if len(missingSubjects) > 0 {
		return false, len(missingSubjects), missingSubjects, nil
	}

	return true, 0, nil, nil
}

// PublishResults marks all results for a class as published
func (rs *ResultService) PublishResults(classID, sessionID, termID int, publishedBy string) error {
	// Start transaction
	tx, err := rs.DB.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Verify completion first
	complete, _, _, err := rs.ValidateResultCompletion(classID, sessionID, termID)
	if err != nil {
		return fmt.Errorf("validate completion: %w", err)
	}
	if !complete {
		return fmt.Errorf("result compilation is incomplete; cannot publish")
	}

	className := ""
	if err := tx.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return fmt.Errorf("get class name: %w", err)
	}

	sessionName := ""
	if err := tx.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return fmt.Errorf("get session name: %w", err)
	}

	termName := ""
	if err := tx.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return fmt.Errorf("get term name: %w", err)
	}

	// Update or insert result publication record
	_, err = tx.Exec(`
		INSERT INTO result_publications (class_id, session_id, term_id, status, published_by, published_at)
		VALUES ($1, $2, $3, 'published', $4, NOW())
		ON CONFLICT (class_id, session_id, term_id) DO UPDATE SET
		status = 'published',
		published_by = EXCLUDED.published_by,
		published_at = NOW(),
		updated_at = NOW()
	`, classID, sessionID, termID, publishedBy)
	if err != nil {
		return fmt.Errorf("update publication: %w", err)
	}

	// Get the publication ID
	var pubID int
	if err := tx.QueryRow(`
		SELECT id FROM result_publications
		WHERE class_id = $1 AND session_id = $2 AND term_id = $3
	`, classID, sessionID, termID).Scan(&pubID); err != nil {
		return fmt.Errorf("get publication id: %w", err)
	}

	// Mark all results as published
	_, err = tx.Exec(`
		UPDATE results
		SET is_published = TRUE, publication_id = $1, published_by = $2, published_at = NOW()
		WHERE class = $3 AND session = $4 AND term = $5
	`, pubID, publishedBy, className, sessionName, termName)
	if err != nil {
		return fmt.Errorf("update results: %w", err)
	}

	// Persist each student's class position (computed from their average
	// across all subjects) onto every one of their subject result rows, so
	// GetStudentResults can report position alongside each subject score.
	positions, err := rs.CalculatePositions(classID, sessionID, termID)
	if err != nil {
		return fmt.Errorf("calculate positions: %w", err)
	}
	for studentID, position := range positions {
		if _, err := tx.Exec(`
			UPDATE results
			SET position = $1
			WHERE student_id = $2 AND class = $3 AND session = $4 AND term = $5
		`, position, studentID, className, sessionName, termName); err != nil {
			return fmt.Errorf("update position for student %d: %w", studentID, err)
		}
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// GetStudentResults retrieves all published results for a student
func (rs *ResultService) GetStudentResults(studentID int) ([]map[string]interface{}, error) {
	query := `
		SELECT
			r.subject, r.ca_score, r.exam_score, r.total_score, r.grade, r.remark,
			r.term, r.session, r.class, r.position, r.published_at
		FROM results r
		WHERE r.student_id = $1 AND r.is_published = TRUE
		ORDER BY r.session DESC, r.term DESC
	`

	rows, err := rs.DB.Query(query, studentID)
	if err != nil {
		return nil, fmt.Errorf("query results: %w", err)
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var subject, grade, remark, term, session, class string
		var caScore, examScore, totalScore float64
		// results.position is nullable: a row can be published before the
		// class position is computed, or edited afterwards. Scanning it into a
		// plain int made the whole request fail with "scan result: converting
		// NULL to int is unsupported", so the student saw no results at all.
		var position sql.NullInt64
		var publishedAt sql.NullTime

		if err := rows.Scan(&subject, &caScore, &examScore, &totalScore, &grade, &remark, &term, &session, &class, &position, &publishedAt); err != nil {
			return nil, fmt.Errorf("scan result: %w", err)
		}

		result := map[string]interface{}{
			"subject":      subject,
			"ca_score":     caScore,
			"exam_score":   examScore,
			"total_score":  totalScore,
			"grade":        grade,
			"remark":       remark,
			"term":         term,
			"session":      session,
			"class":        class,
			"position":     position.Int64, // 0 when not yet ranked
			"published_at": publishedAt.Time,
		}
		results = append(results, result)
	}

	return results, rows.Err()
}

// RoundToTwoDecimals rounds a float to 2 decimal places
func RoundToTwoDecimals(value float64) float64 {
	return math.Round(value*100) / 100
}
