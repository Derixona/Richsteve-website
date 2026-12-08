package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"
)

// ResultService handles all result-related calculations and database operations
type ResultService struct {
	DB *sql.DB
}

// resultQuerier is the read surface shared by *sql.DB and *sql.Tx. Publishing
// has to validate and rank INSIDE its transaction: done on the pool, those
// reads can see a different set of rows from the writes that follow them, so a
// class could be published while a score entered in between is ranked against
// a stale average. The internal helpers take this interface so the public
// methods keep working on the pool and PublishResults can pass its tx.
type resultQuerier interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
	QueryRow(query string, args ...interface{}) *sql.Row
}

// The refusals a publish request can be legitimately answered with.
//
// PublishResults fails in two ways that are nothing alike: the class is not
// ready to publish, or a write failed. The first is a normal answer to a
// well-formed request and the admin can act on it; the second is this server's
// fault and its detail (a driver error naming the host and role) must not reach
// the admin. Until these sentinels existed the handler had one branch for both,
// and answered a failed write with a 400 carrying the driver's text.
//
// errors.Is separates them, including through the "validate completion: %w"
// wrap PublishResults puts around the first one.
var (
	// ErrResultsIncomplete means at least one subject in the class is missing a
	// score for at least one student.
	ErrResultsIncomplete = errors.New("result compilation is incomplete; cannot publish")
	// ErrNoSubjectsConfigured means the class has no subjects attached, so
	// there is nothing to compile.
	ErrNoSubjectsConfigured = errors.New("no subjects found for class")
)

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
	return RoundToTwoDecimals(caScore + examScore)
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
	return calculateAverages(rs.DB, classID, sessionID, termID)
}

func calculateAverages(q resultQuerier, classID, sessionID, termID int) (map[int]float64, error) {
	query := `
		SELECT r.student_id, AVG(r.total_score) as average
		FROM results r
		WHERE r.class = (SELECT name FROM classes WHERE id = $1)
		  AND r.session = (SELECT name FROM academic_sessions WHERE id = $2)
		  AND r.term = (SELECT name FROM terms WHERE id = $3)
        AND EXISTS(SELECT 1 FROM result_workflow_pupils p WHERE p.class_id=$1 AND p.session_id=$2 AND p.term_id=$3 AND p.student_id=r.student_id)
        AND EXISTS(SELECT 1 FROM result_workflow_subjects sub WHERE sub.class_id=$1 AND sub.session_id=$2 AND sub.term_id=$3 AND sub.subject=r.subject)
		GROUP BY r.student_id
	`

	rows, err := q.Query(query, classID, sessionID, termID)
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
	return calculatePositions(rs.DB, classID, sessionID, termID)
}

func calculatePositions(q resultQuerier, classID, sessionID, termID int) (map[int]int, error) {
	averages, err := calculateAverages(q, classID, sessionID, termID)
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
	return validateResultCompletion(rs.DB, classID, sessionID, termID)
}

func validateResultCompletion(q resultQuerier, classID, sessionID, termID int) (complete bool, missingCount int, subjects []string, err error) {
	// Get all students in the class
	className := ""
	if err := q.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return false, 0, nil, fmt.Errorf("get class name: %w", err)
	}

	sessionName := ""
	if err := q.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return false, 0, nil, fmt.Errorf("get session name: %w", err)
	}

	termName := ""
	if err := q.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return false, 0, nil, fmt.Errorf("get term name: %w", err)
	}

	subjectRows, err := q.Query(`SELECT subject FROM result_workflow_subjects WHERE class_id=$1 AND session_id=$2 AND term_id=$3 ORDER BY subject`, classID, sessionID, termID)
	if err != nil {
		return false, 0, nil, fmt.Errorf("get subjects: %w", err)
	}
	var classSubjects []string
	for subjectRows.Next() {
		var name string
		if err = subjectRows.Scan(&name); err != nil {
			subjectRows.Close()
			return false, 0, nil, err
		}
		classSubjects = append(classSubjects, name)
	}
	err = subjectRows.Err()
	subjectRows.Close()
	if err != nil {
		return false, 0, nil, err
	}
	if len(classSubjects) == 0 {
		return false, 0, nil, ErrNoSubjectsConfigured
	}
	var studentCount int
	if err = q.QueryRow(`SELECT COUNT(*) FROM result_workflow_pupils WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, classID, sessionID, termID).Scan(&studentCount); err != nil {
		return false, 0, nil, err
	}
	if studentCount == 0 {
		return false, 0, nil, ErrResultsIncomplete
	}
	missingSubjects := []string{}
	for _, subject := range classSubjects {
		var resultCount int
		if err = q.QueryRow(`SELECT COUNT(DISTINCT r.student_id) FROM results r
 JOIN result_workflow_pupils p ON p.student_id=r.student_id AND p.class_id=$5 AND p.session_id=$6 AND p.term_id=$7
 WHERE r.class=$1 AND r.session=$2 AND r.term=$3 AND r.subject=$4
 AND r.ca_score BETWEEN 0 AND 30 AND r.exam_score BETWEEN 0 AND 70`, className, sessionName, termName, subject, classID, sessionID, termID).Scan(&resultCount); err != nil {
			return false, 0, nil, err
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
	// Start transaction. REPEATABLE READ, not the default: the validation and
	// ranking below must describe the same snapshot as the publication writes,
	// or a score entered concurrently could be ranked against a stale average
	// or published for a class the validation never saw. Under READ COMMITTED
	// every statement takes a fresh snapshot, so putting them in one
	// transaction alone would not be enough.
	tx, err := rs.DB.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	if err := rs.PublishResultsInTransaction(tx, classID, sessionID, termID, publishedBy); err != nil {
		return err
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// PublishResultsInTransaction lets the office-review workflow hold its state
// lock in the SAME transaction as publication, completion validation and ranks.
func (rs *ResultService) PublishResultsInTransaction(tx *sql.Tx, classID, sessionID, termID int, publishedBy string) error {
	var err error
	// Verify completion first
	complete, _, _, err := validateResultCompletion(tx, classID, sessionID, termID)
	if err != nil {
		return fmt.Errorf("validate completion: %w", err)
	}
	if !complete {
		return ErrResultsIncomplete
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
        AND student_id IN (SELECT student_id FROM result_workflow_pupils WHERE class_id=$6 AND session_id=$7 AND term_id=$8)
        AND subject IN (SELECT subject FROM result_workflow_subjects WHERE class_id=$6 AND session_id=$7 AND term_id=$8)
	`, pubID, publishedBy, className, sessionName, termName, classID, sessionID, termID)
	if err != nil {
		return fmt.Errorf("update results: %w", err)
	}

	// Persist each student's class position (computed from their average
	// across all subjects) onto every one of their subject result rows, so
	// GetStudentResults can report position alongside each subject score.
	positions, err := calculatePositions(tx, classID, sessionID, termID)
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

	return nil
}

// subjectStandingJoin ranks an entered subject result against entered results
// in exactly the same historical class/session/term/subject. Do not join the
// current student roster: transfers or graduation must not change old ranks.
// COUNT of strictly higher totals gives competition ranks (1, 2, 2, 4).
// Missing result rows are absent, while a genuinely entered zero is included.
// IDs remain internal; only rank and number of entrants reach the response.
const subjectStandingJoin = `
	LEFT JOIN LATERAL (
		SELECT CASE WHEN COUNT(*) > 0 THEN 1 + COUNT(*) FILTER (
		           WHERE peer.ca_score + peer.exam_score > r.ca_score + r.exam_score
		       ) ELSE 0 END AS subject_position,
		       COUNT(*) AS subject_entries
		FROM results peer
		WHERE peer.class = r.class AND peer.session = r.session
		  AND peer.term = r.term AND peer.subject = r.subject
		  AND peer.ca_score IS NOT NULL AND peer.exam_score IS NOT NULL
	) standing ON TRUE
`

// GetStudentResults retrieves all published results for a student
func (rs *ResultService) GetStudentResults(studentID int) ([]map[string]interface{}, error) {
	query := `
		SELECT
			r.subject, r.ca_score, r.exam_score, r.total_score, r.grade, r.remark,
			r.term, r.session, r.class, r.position, r.published_at,
			standing.subject_position, standing.subject_entries
		FROM results r
	` + subjectStandingJoin + `
		WHERE r.student_id = $1 AND r.is_published = TRUE
		ORDER BY r.session DESC, r.term DESC
	`

	rows, err := rs.DB.Query(query, studentID)
	if err != nil {
		return nil, fmt.Errorf("query results: %w", err)
	}
	defer rows.Close()

	// The admin remarks for this student, keyed by (session, term) NAME.
	//
	// `results` denormalises session and term as text while result_remarks keys
	// them by ID, so the names are the only thing the two tables share. This is
	// fetched once and looked up per row rather than joined into the query
	// above: a join would repeat the remark on every one of the student's
	// subject rows, and any later miscount of that join would multiply the
	// student's results instead of leaving them alone.
	//
	// A failure here degrades the page rather than breaking it -- the scores are
	// the thing the student came for, and losing them because a remark could not
	// be read would be the worse outcome.
	remarks := map[string]string{}
	teacherRemarks := map[string]string{}
	remarkRows, err := rs.DB.Query(`
		SELECT acs.name, t.name, rr.admin_remark, rr.teacher_remark
		FROM result_remarks rr
		JOIN academic_sessions acs ON acs.id = rr.session_id
		JOIN terms t ON t.id = rr.term_id
		WHERE rr.student_id = $1
	`, studentID)
	if err != nil {
		log.Printf("Warning: could not load admin remarks for student %d: %v", studentID, err)
	} else {
		for remarkRows.Next() {
			var sessionName, termName, remark, teacherRemark string
			if err := remarkRows.Scan(&sessionName, &termName, &remark, &teacherRemark); err != nil {
				log.Printf("Warning: could not read an admin remark for student %d: %v", studentID, err)
				continue
			}
			remarks[sessionName+"\x00"+termName] = remark
			teacherRemarks[sessionName+"\x00"+termName] = teacherRemark
		}
		remarkRows.Close()
	}

	var results []map[string]interface{}
	for rows.Next() {
		var subject, grade, remark, term, session, class string
		var caScore, examScore, totalScore float64
		// results.position is nullable: a row can be published before the
		// class position is computed, or edited afterwards. Scanning it into a
		// plain int made the whole request fail with "scan result: converting
		// NULL to int is unsupported", so the student saw no results at all.
		var position sql.NullInt64
		var subjectPosition, subjectEntries int
		var publishedAt sql.NullTime

		if err := rows.Scan(&subject, &caScore, &examScore, &totalScore, &grade, &remark, &term, &session, &class, &position, &publishedAt, &subjectPosition, &subjectEntries); err != nil {
			return nil, fmt.Errorf("scan result: %w", err)
		}

		result := map[string]interface{}{
			"subject":          subject,
			"ca_score":         caScore,
			"exam_score":       examScore,
			"total_score":      totalScore,
			"grade":            grade,
			"remark":           remark,
			"term":             term,
			"session":          session,
			"class":            class,
			"position":         position.Int64, // 0 when not yet ranked
			"published_at":     publishedAt.Time,
			"subject_position": subjectPosition,
			"subject_entries":  subjectEntries,
			// Empty when the office has not written one for this term. The
			// student's page shows nothing rather than a placeholder.
			"admin_remark":   remarks[session+"\x00"+term],
			"teacher_remark": teacherRemarks[session+"\x00"+term],
		}
		results = append(results, result)
	}

	return results, rows.Err()
}

// RoundToTwoDecimals rounds a float to 2 decimal places
func RoundToTwoDecimals(value float64) float64 {
	return math.Round(value*100) / 100
}

// ---------------------------------------------------------------------------
// The review workspace's two queries.
//
// Score ENTRY stays subject-by-subject (one teacher, one subject, one column of
// marks at a time), but REVIEWING a class is a different question: for this
// class, this session, this term, who is finished and who is not, and what does
// each student's full result look like? Answering that per subject would mean
// opening every subject in turn, which is what the old page forced an admin to
// do and why nobody could see a half-entered class at a glance.
//
// Neither query writes anything. Publishing still goes through PublishResults,
// which re-runs ValidateResultCompletion, so the review screen can never be the
// thing that decides a class is finished.
// ---------------------------------------------------------------------------

// ClassResultRow is one student's line in the class review list: how many of
// their expected subjects have a score, what they average, and whether their
// results have already gone out.
type ClassResultRow struct {
	StudentID        int     `json:"student_id"`
	FullName         string  `json:"full_name"`
	RegNumber        string  `json:"reg_number"`
	AvatarPath       string  `json:"avatar_path"`
	SubjectsEntered  int     `json:"subjects_entered"`
	SubjectsExpected int     `json:"subjects_expected"`
	Average          float64 `json:"average"`
	Position         int     `json:"position"`
	Published        bool    `json:"published"`
}

// ClassResultOverview returns one row per active student in the class, in
// alphabetical order.
//
// The LEFT JOIN is what makes this a completeness report rather than a list of
// whoever happens to have scores: a student with nothing entered still appears,
// with SubjectsEntered at 0, instead of vanishing from the page. That is the
// whole point -- the students missing from a result are the ones an admin needs
// to see.
//
// subjectsExpected is counted from class_subjects, the same table the score
// entry page uses to decide which subjects a class even has, so a class whose
// subject list changes immediately reports different completeness here.
func (rs *ResultService) ClassResultOverview(classID, sessionID, termID int) ([]ClassResultRow, int, error) {
	className, sessionName, termName, err := rs.classSessionTermNames(classID, sessionID, termID)
	if err != nil {
		return nil, 0, err
	}

	expected := 0
	if err := rs.DB.QueryRow(
		"SELECT COUNT(*) FROM result_workflow_subjects WHERE class_id=$1 AND session_id=$2 AND term_id=$3", classID, sessionID, termID,
	).Scan(&expected); err != nil {
		return nil, 0, fmt.Errorf("count expected subjects: %w", err)
	}

	// GROUP BY s.id is enough: id is the primary key of students, so every other
	// column of that table is functionally dependent on it.
	//
	// avatar_path is selected raw and coalesced in Go rather than as
	// COALESCE(s.avatar_path, '') in the select list, because the aggregated
	// form is one more expression Postgres has to prove is dependent on the
	// grouping key.
	//
	// The placeholders are numbered from 1 with no gaps. `results` denormalises
	// class/session/term as text, so all three joins are on names, and classID
	// (used above for the expected-subject count and the name lookup) is
	// deliberately not among the parameters -- a driver-level bind error is what
	// an unused placeholder buys, not a harmless extra argument.
	rows, err := rs.DB.Query(`
		SELECT s.student_id, s.full_name, s.reg_number, s.avatar_path,
		       COUNT(r.id)                     AS subjects_entered,
		       COALESCE(AVG(r.total_score), 0) AS average,
		       COALESCE(MAX(r.position), 0)    AS position,
		       COALESCE(BOOL_OR(r.is_published), FALSE) AS published
		FROM result_workflow_pupils s
		LEFT JOIN results r
		  ON r.student_id = s.student_id
		 AND r.class   = $1
		 AND r.session = $2
		 AND r.term    = $3
		WHERE s.class_id=$4 AND s.session_id=$5 AND s.term_id=$6
        GROUP BY s.student_id,s.full_name,s.reg_number,s.avatar_path
		ORDER BY s.full_name
	`, className, sessionName, termName, classID, sessionID, termID)
	if err != nil {
		return nil, 0, fmt.Errorf("class result overview: %w", err)
	}
	defer rows.Close()

	out := make([]ClassResultRow, 0)
	for rows.Next() {
		var row ClassResultRow
		var avatar sql.NullString
		if err := rows.Scan(&row.StudentID, &row.FullName, &row.RegNumber, &avatar,
			&row.SubjectsEntered, &row.Average, &row.Position, &row.Published); err != nil {
			return nil, 0, fmt.Errorf("scan class result row: %w", err)
		}
		row.AvatarPath = avatar.String
		row.SubjectsExpected = expected
		row.Average = RoundToTwoDecimals(row.Average)
		out = append(out, row)
	}
	return out, expected, rows.Err()
}

// SubjectScoreRow is one subject line on a student's result, whether or not a
// score has been entered for it yet.
type SubjectScoreRow struct {
	Subject         string  `json:"subject"`
	CAScore         float64 `json:"ca_score"`
	ExamScore       float64 `json:"exam_score"`
	TotalScore      float64 `json:"total_score"`
	Grade           string  `json:"grade"`
	Remark          string  `json:"remark"`
	Entered         bool    `json:"entered"`
	SubjectPosition int     `json:"subject_position"`
	SubjectEntries  int     `json:"subject_entries"`
}

// StudentTermResult is one student's complete result for a class/session/term.
type StudentTermResult struct {
	StudentID     int               `json:"student_id"`
	FullName      string            `json:"full_name"`
	RegNumber     string            `json:"reg_number"`
	AvatarPath    string            `json:"avatar_path"`
	ClassName     string            `json:"class"`
	SessionName   string            `json:"session"`
	TermName      string            `json:"term"`
	Subjects      []SubjectScoreRow `json:"subjects"`
	TotalObtained float64           `json:"total_obtained"`
	TotalPossible float64           `json:"total_possible"`
	Average       float64           `json:"average"`
	Position      int               `json:"position"`
	ClassSize     int               `json:"class_size"`
	Published     bool              `json:"published"`
	// AdminRemark is the office's sentence about this student's WHOLE term,
	// which is a different thing from the per-subject Remark on each
	// SubjectScoreRow above ("Excellent"). It lives in result_remarks, keyed by
	// (student, session, term) -- see migration 018 for why it is not a column
	// on `results`. Empty here means no remark has been written, which is the
	// normal state for every result until an admin adds one.
	AdminRemark string `json:"admin_remark"`
	// RemarkBy and RemarkAt say who last touched it and when, so the review
	// screen can show that the sentence currently on screen was written by
	// someone, at some point, rather than being unattributed text.
	RemarkBy string `json:"remark_by"`
	RemarkAt string `json:"remark_at"`
}

// StudentTermResult assembles one student's full result.
//
// The subjects come from class_subjects via a LEFT JOIN, not from the results
// table, so a subject the student has no score for is still listed -- with
// Entered false -- rather than silently absent. An admin reviewing a result
// needs to see "Further Mathematics was never entered", not a shorter list that
// looks complete.
//
// The average is taken over the subjects actually entered. Averaging over
// every expected subject would report a lower average for a student whose
// teacher has simply not finished, which is a statement about the office rather
// than about the student.
func (rs *ResultService) StudentTermResult(studentID, classID, sessionID, termID int) (StudentTermResult, error) {
	var out StudentTermResult
	out.StudentID = studentID

	var avatar sql.NullString
	if err := rs.DB.QueryRow(
		"SELECT full_name, reg_number, avatar_path FROM result_workflow_pupils WHERE student_id=$1 AND class_id=$2 AND session_id=$3 AND term_id=$4", studentID, classID, sessionID, termID,
	).Scan(&out.FullName, &out.RegNumber, &avatar); err != nil {
		return out, fmt.Errorf("load student: %w", err)
	}
	out.AvatarPath = avatar.String

	className, sessionName, termName, err := rs.classSessionTermNames(classID, sessionID, termID)
	if err != nil {
		return out, err
	}
	out.ClassName = className
	out.SessionName = sessionName
	out.TermName = termName

	rows, err := rs.DB.Query(`
		SELECT sub.subject,
		       COALESCE(r.ca_score, 0), COALESCE(r.exam_score, 0), COALESCE(r.total_score, 0),
		       COALESCE(r.grade, ''), COALESCE(r.remark, ''),
		       COALESCE(r.position, 0),
		       COALESCE(r.is_published, FALSE),
		       (r.id IS NOT NULL) AS entered,
		       standing.subject_position, standing.subject_entries
		FROM result_workflow_subjects sub
		LEFT JOIN results r
		  ON r.student_id = $1
		 AND r.subject    = sub.subject
		 AND r.class      = $2
		 AND r.session    = $3
		 AND r.term       = $4
	`+subjectStandingJoin+`
		WHERE sub.class_id=$5 AND sub.session_id=$6 AND sub.term_id=$7
		ORDER BY sub.subject
	`, studentID, className, sessionName, termName, classID, sessionID, termID)
	if err != nil {
		return out, fmt.Errorf("load student result rows: %w", err)
	}
	defer rows.Close()

	// Position and Published are per-ROW columns in the query (they live on
	// `results`, one row per subject), so they are read into locals and folded
	// into the student-level totals here. Scanning them straight into out.Position
	// / out.Published would reassign them on every iteration, leaving whatever
	// the last subject alphabetically happened to carry -- so a student whose
	// final subject had no score yet would report position 0 and "unpublished"
	// even though the rest of the result was entered and published.
	out.Subjects = make([]SubjectScoreRow, 0)
	enteredCount := 0
	for rows.Next() {
		var s SubjectScoreRow
		var rowPosition int
		var rowPublished bool
		if err := rows.Scan(&s.Subject, &s.CAScore, &s.ExamScore, &s.TotalScore,
			&s.Grade, &s.Remark, &rowPosition, &rowPublished, &s.Entered, &s.SubjectPosition, &s.SubjectEntries); err != nil {
			return out, fmt.Errorf("scan student result row: %w", err)
		}
		if s.Entered {
			enteredCount++
			out.TotalObtained += s.TotalScore
			// Position is written identically across a student's rows at publish
			// time, so any row carrying one is authoritative. Published is a
			// disjunction: one published subject means the result is out.
			if rowPosition > 0 {
				out.Position = rowPosition
			}
			if rowPublished {
				out.Published = true
			}
		}
		out.Subjects = append(out.Subjects, s)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	// Every expected subject is worth 100 (CA 30 + Exam 70), which is where the
	// CHECK constraints in migration 001 already cap each half.
	out.TotalPossible = float64(len(out.Subjects)) * 100
	if enteredCount > 0 {
		out.Average = RoundToTwoDecimals(out.TotalObtained / float64(enteredCount))
	}
	out.TotalObtained = RoundToTwoDecimals(out.TotalObtained)

	// Class size for the "3rd of 24" framing. Counted with the same status
	// filter as the roster, so it matches the list the admin is looking at.
	if err := rs.DB.QueryRow(
		"SELECT COUNT(*) FROM result_workflow_pupils WHERE class_id=$1 AND session_id=$2 AND term_id=$3", classID, sessionID, termID,
	).Scan(&out.ClassSize); err != nil {
		return out, fmt.Errorf("count class size: %w", err)
	}

	// The admin remark for this student, this session, this term.
	//
	// The lookup is by ID, not by name, and it is keyed on all three: that is
	// precisely what stops a remark written for one term from appearing against
	// another. A missing row is not an error -- it is what every result looks
	// like before an admin has written anything, which is the normal case.
	var remarkAt sql.NullTime
	err = rs.DB.QueryRow(
		"SELECT admin_remark, COALESCE(updated_by, ''), updated_at FROM result_remarks WHERE student_id = $1 AND session_id = $2 AND term_id = $3",
		studentID, sessionID, termID,
	).Scan(&out.AdminRemark, &out.RemarkBy, &remarkAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("load admin remark: %w", err)
	}
	if remarkAt.Valid {
		out.RemarkAt = remarkAt.Time.Format(time.RFC3339)
	}

	return out, nil
}

// classSessionTermNames resolves the three display names a result is stored
// under. `results` denormalises class/session/term as text (migration 001), so
// every read and write on that table goes through these names rather than IDs
// -- resolving them in one place is what keeps the review queries agreeing with
// SaveSubjectResults about which rows belong to the selection.
func (rs *ResultService) classSessionTermNames(classID, sessionID, termID int) (className, sessionName, termName string, err error) {
	if err = rs.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return "", "", "", fmt.Errorf("get class name: %w", err)
	}
	if err = rs.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return "", "", "", fmt.Errorf("get session name: %w", err)
	}
	if err = rs.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return "", "", "", fmt.Errorf("get term name: %w", err)
	}
	return className, sessionName, termName, nil
}
