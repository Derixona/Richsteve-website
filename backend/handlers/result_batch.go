package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"school-backend/helpers"
)

// This file adds batch score saving.
//
// WHY. The score entry grid let a teacher type marks into every cell, but only
// an individual save ever reached the database. Entering a class's marks and
// then navigating away, refreshing, or closing the tab silently discarded
// everything typed -- no warning, no error, just work that was never there. The
// fix is not a frontend one: the browser cannot be the thing that decides marks
// were stored. The complete set of entries is sent in one request, the server
// validates every one of them, and only then does anything get written.

// maxBatchEntries bounds a single batch. The largest real sheet is a class of
// students across their subjects, which is far below this; the limit exists so
// an authenticated caller cannot make the server hold an arbitrary amount of
// work in memory while validating.
const maxBatchEntries = 2000

// scoreEntry is one cell of the grid: this student's CA and exam mark for this
// subject.
type scoreEntry struct {
	StudentID int     `json:"student_id"`
	SubjectID int     `json:"subject_id"`
	CAScore   float64 `json:"ca_score"`
	ExamScore float64 `json:"exam_score"`
}

// batchSaveRequest is the whole sheet as the browser sends it.
type batchSaveRequest struct {
	ClassID   int          `json:"class_id"`
	SessionID int          `json:"session_id"`
	TermID    int          `json:"term_id"`
	Entries   []scoreEntry `json:"entries"`
}

// entryProblem says which entry was rejected and why, in the terms the grid can
// highlight: the row it came from and the student it belongs to.
//
// Every problem in a batch is reported together rather than one per round trip.
// A teacher who mistyped three marks should be told about all three at once,
// not discover them one save at a time.
type entryProblem struct {
	Index     int    `json:"index"`
	StudentID int    `json:"student_id"`
	SubjectID int    `json:"subject_id"`
	Message   string `json:"message"`
}

// SaveResultsBatch saves a whole score sheet in one transaction.
//
// TEACHER ONLY. Admin and admin staff review, remark and publish results; they
// do not enter subject scores. The authorization check below is the single gate
// shared with the single-subject save -- see authorizeScoreWrite.
//
// ATOMIC BY DESIGN. This follows the behaviour the existing single-subject save
// already had: it validates every score before writing any, and returns 400
// with nothing written if any fail. A partial batch would be actively harmful
// in this application -- the review screen reports a student's result as
// complete or not, and a batch that half-applied would leave a class looking
// finished at a glance while some marks were silently missing, with no record
// of which ones. So: all entries or none.
//
// What that costs is that one bad mark blocks the other 200. That is a real
// cost, and it is why the response lists EVERY offending entry, so fixing the
// batch is one round trip rather than a hunt.
func (h *ResultHandler) SaveResultsBatch(w http.ResponseWriter, r *http.Request) {
	var req batchSaveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// SHAPE FIRST, BEFORE ANY LOOKUP. A malformed or oversized request is
	// answerable from the bytes alone, so it is answered from the bytes alone:
	// refusing it here costs no database round trip and gives the caller the same
	// 400 whether or not a session happens to be active. Checking these after the
	// session policy below would make an empty sheet report "no active session"
	// on a school that has one, and would let a caller send an arbitrarily large
	// body to a server that then had to talk to the database to reject it.
	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 {
		writeJSONError(w, http.StatusBadRequest, "Class, session and term are required")
		return
	}
	if len(req.Entries) == 0 {
		writeJSONError(w, http.StatusBadRequest, "No scores were submitted")
		return
	}
	if len(req.Entries) > maxBatchEntries {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("A batch may contain at most %d entries", maxBatchEntries))
		return
	}

	// The same session policy the single-subject save uses: a teacher is pinned
	// to the school's active session whatever the request body claims.
	sessionID, err := effectiveResultSession(h.DB, r, req.SessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "save batch results: active session lookup")
		return
	}
	req.SessionID = sessionID

	// The caller is resolved to a teacher ONCE, and then each distinct subject is
	// checked against that teacher's assignments. Resolving inside the loop would
	// re-run the same lookup for every subject in the sheet to learn the same
	// answer.
	teacherID, ok := h.authorizeScoreWriter(w, r)
	if !ok {
		return
	}

	// WHO MAY WRITE THIS. Every subject named in the batch must be one this
	// teacher is assigned to teach in this class.
	//
	// The check is made per DISTINCT subject rather than against a single one,
	// because the request format carries a subject_id per entry -- the grid
	// sends one subject at a time today, but a batch spanning two subjects is
	// expressible, and authorizing only the first entry's subject would let a
	// teacher append marks for a subject they do not teach to a batch they are
	// allowed to send.
	//
	// Refusing the whole batch when ANY subject is unassigned is the correct
	// failure: the batch is atomic, so a partly-authorized batch is not a thing
	// this endpoint can honour. It also runs BEFORE the per-entry validation
	// below, deliberately: a caller who may not write to this class at all is
	// told so, rather than being handed a row-by-row account of a sheet they had
	// no business sending.
	seenSubjects := make(map[int]bool, len(req.Entries))
	for _, entry := range req.Entries {
		if entry.SubjectID == 0 || seenSubjects[entry.SubjectID] {
			continue
		}
		seenSubjects[entry.SubjectID] = true
		// Every subject in the batch must be one this teacher is assigned to
		// teach in this class -- CA and exam alike. A teacher may hold several
		// assignments; each distinct subject is checked, and class-teacher
		// status does not substitute for an assignment.
		if !h.requireAssignedSubject(w, r, teacherID, req.ClassID, entry.SubjectID) {
			return
		}
	}
	if len(seenSubjects) == 0 {
		// Unreachable in practice: an entry with no subject is skipped by the
		// authorization loop above and is then rejected by validateBatchEntries,
		// so any batch that reaches the write had at least one subject to
		// authorize. The guard stays anyway, because the alternative if that
		// reasoning is ever wrong is writing entered_by = 0 into the audit column
		// -- an author of "nobody" on a mark that somebody did enter.
		writeJSONError(w, http.StatusBadRequest, "No subject was identified for any score in this batch")
		return
	}

	// The `results` table denormalises class, session, term and subject as TEXT
	// rather than IDs, so the names have to be resolved before anything is
	// written. Doing it here also proves each ID refers to a real row -- which is
	// why it comes before the publication check, whose query is written in terms
	// of those names.
	className, sessionName, termName, err := h.resultContextNames(req.ClassID, req.SessionID, req.TermID)
	if err != nil {
		writeAcademicLookupError(w, err, "save batch results: result context lookup")
		return
	}

	// PUBLISHED RESULTS ARE READ-ONLY. Enforced here, inside the write path,
	// rather than only by disabling the inputs on the page.
	blocked, err := h.resultsArePublished(className, sessionName, termName)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check the publication state")
		return
	}
	if blocked {
		writeJSONError(w, http.StatusConflict,
			"These results have already been published and can no longer be edited.")
		return
	}

	// The class roster and the class's subjects, each fetched once.
	//
	// This is what makes "does this student belong to this class" answerable
	// without a query per entry -- and it is the check that was missing before:
	// the previous save looked a student up by ID alone, so a request naming a
	// student in another class wrote a result row against that class's name,
	// putting marks on a student who was never in the room.
	roster, err := h.classRoster(className)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the class roster")
		return
	}
	classSubjects, err := h.classSubjectNames(req.ClassID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the class subjects")
		return
	}

	problems := validateBatchEntries(req.Entries, roster, classSubjects)
	if len(problems) > 0 {
		writeBatchValidationError(w, problems)
		return
	}

	// Everything is valid. One transaction, so a failure part way through
	// leaves the database exactly as it was.
	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	for _, entry := range req.Entries {
		total := h.ResultService.CalculateTotal(entry.CAScore, entry.ExamScore)
		grade := h.ResultService.CalculateGrade(total)
		remark := h.ResultService.CalculateRemark(grade)

		// No error-swallowing `continue` here. In a batch, a row that failed to
		// write is the whole problem -- the caller was told the batch succeeded
		// only if every row landed, so one failure must abort the transaction
		// rather than quietly shrink it.
		//
		// This is an Exec rather than a prepared statement reused across the loop
		// because the pgx stdlib driver already prepares and caches every
		// parameterised statement it sees, so an explicit Prepare would add a
		// second, redundant round trip and a stmt to close for no gain.
		//
		// entered_by is written only on INSERT and never moved by DO UPDATE, so
		// it records who first entered this mark; updated_by records who last
		// touched it. The DO UPDATE carries `WHERE results.is_published = FALSE`
		// as a second, independent guard against rewriting a published result.
		res, err := tx.Exec(`
			INSERT INTO results
			(student_id, student_reg_number, subject, ca_score, exam_score, total_score, grade, remark, term, session, class, created_at, entered_by, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), $12, $12, NOW())
			ON CONFLICT (student_id, subject, session, term) DO UPDATE SET
			ca_score = EXCLUDED.ca_score,
			exam_score = EXCLUDED.exam_score,
			total_score = EXCLUDED.total_score,
			grade = EXCLUDED.grade,
			remark = EXCLUDED.remark,
			class = EXCLUDED.class,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
			WHERE results.is_published = FALSE
		`,
			entry.StudentID, roster[entry.StudentID], classSubjects[entry.SubjectID],
			entry.CAScore, entry.ExamScore, total, grade, remark,
			termName, sessionName, className, scoreAuthorLabel(teacherID),
		)
		if err != nil {
			// The driver's message is logged, not returned: it can name columns,
			// constraints and values, and a 500 body is not the place for the
			// schema. The student ID is enough for the caller to know which row
			// the batch died on, and the whole transaction is about to roll back
			// anyway, so nothing was saved either way.
			log.Printf("Failed to save the score for student %d in the batch for class %s: %v", entry.StudentID, className, err)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to save the score for student %d", entry.StudentID))
			return
		}
		// Zero rows changed means the conflict target matched a row whose
		// DO UPDATE was filtered out -- i.e. a published result. The batch is
		// atomic, so this aborts it rather than reporting a save that did not
		// happen for that student.
		if affected, affErr := res.RowsAffected(); affErr == nil && affected == 0 {
			writeJSONError(w, http.StatusConflict,
				fmt.Sprintf("The published result for student %d can no longer be edited.", entry.StudentID))
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save results")
		return
	}

	// The saved list is returned so the grid can mark exactly which cells the
	// server now holds, rather than assuming the ones it sent arrived.
	saved := make([]map[string]int, 0, len(req.Entries))
	for _, entry := range req.Entries {
		saved = append(saved, map[string]int{"student_id": entry.StudentID, "subject_id": entry.SubjectID})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     fmt.Sprintf("Saved %d score entries", len(req.Entries)),
		"saved_count": len(req.Entries),
		"saved":       saved,
	})
}

// resultContextNames resolves the class, session and term IDs into the names
// the `results` table stores, and reports the first one that does not exist.
//
// "DOES NOT EXIST" AND "COULD NOT BE LOOKED UP" ARE DIFFERENT ANSWERS. This used
// to answer `fmt.Errorf("invalid class")` for every failure, so a database that
// was unreachable was reported to the admin as a bad class ID -- and, because
// nothing was logged, the real failure left no trace anywhere. A missing row is
// the caller's problem and keeps its specific message; anything else is this
// server's, is logged here, and comes back as helpers.ErrAcademicLookup for the
// handler to answer 500 to (see writeAcademicLookupError).
func (h *ResultHandler) resultContextNames(classID, sessionID, termID int) (className, sessionName, termName string, err error) {
	if err = h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return "", "", "", resultContextError("invalid class", err)
	}
	if err = h.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return "", "", "", resultContextError("invalid session", err)
	}
	if err = h.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return "", "", "", resultContextError("invalid term", err)
	}
	return className, sessionName, termName, nil
}

// resultContextError splits a failed context lookup into the two cases described
// on resultContextNames.
func resultContextError(message string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New(message)
	}
	log.Printf("result context lookup failed (%s): %v", message, err)
	return helpers.ErrAcademicLookup
}

// classRoster maps every student ID in a class to their registration number.
//
// Membership is `students.class` compared to the class name, which is how this
// schema has always defined it (`students.class` is the class NAME, and results
// denormalise the same way). Students are not filtered by status: a mark can
// legitimately be corrected for someone who has since graduated or transferred,
// and narrowing this would turn a backfill into a rejected batch.
func (h *ResultHandler) classRoster(className string) (map[int]string, error) {
	rows, err := h.DB.Query("SELECT id, reg_number FROM students WHERE class = $1", className)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roster := make(map[int]string)
	for rows.Next() {
		var id int
		var regNumber string
		if err := rows.Scan(&id, &regNumber); err != nil {
			return nil, err
		}
		roster[id] = regNumber
	}
	return roster, rows.Err()
}

// classSubjectNames maps every subject ID offered by a class to its name.
//
// This is the check that stops a score being filed under a subject the class
// does not take -- which would produce a result row that the review screen and
// the student's own result page both show, under a subject that appears on no
// timetable and in no other student's result.
func (h *ResultHandler) classSubjectNames(classID int) (map[int]string, error) {
	rows, err := h.DB.Query(`
		SELECT s.id, s.name
		FROM class_subjects cs
		JOIN subjects s ON s.id = cs.subject_id
		WHERE cs.class_id = $1
	`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subjects := make(map[int]string)
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		subjects[id] = name
	}
	return subjects, rows.Err()
}

// validateBatchEntries checks every entry against the roster, the class's
// subjects, the score ranges and the other entries in the batch, and returns
// every problem it finds. An empty result means the batch is safe to write.
//
// It reads only from maps already in memory, so a rejected batch costs no
// database work beyond the two lookups the caller already made.
func validateBatchEntries(entries []scoreEntry, roster map[int]string, classSubjects map[int]string) []entryProblem {
	problems := make([]entryProblem, 0)
	seen := make(map[[2]int]bool, len(entries))

	for i, entry := range entries {
		add := func(msg string) {
			problems = append(problems, entryProblem{
				Index:     i,
				StudentID: entry.StudentID,
				SubjectID: entry.SubjectID,
				Message:   msg,
			})
		}

		switch {
		case entry.StudentID == 0:
			add("No student was identified for this score")
			continue
		case roster[entry.StudentID] == "":
			// Covers both "no such student" and "a student in a different
			// class" -- from this batch's point of view they are the same
			// refusal, and the message does not confirm whether the ID exists.
			add("This student is not in the selected class")
			continue
		}

		if entry.SubjectID == 0 {
			add("No subject was identified for this score")
			continue
		}
		if classSubjects[entry.SubjectID] == "" {
			add("This subject is not offered by the selected class")
			continue
		}

		// A repeated (student, subject) pair is a bug in the caller, not a
		// later-wins situation: the upsert would take whichever came last and
		// silently drop the other, which is exactly the kind of quiet loss this
		// whole change exists to prevent.
		key := [2]int{entry.StudentID, entry.SubjectID}
		if seen[key] {
			add("This student's score for this subject appears twice in the batch")
			continue
		}
		seen[key] = true

		switch {
		case entry.CAScore < 0 || entry.CAScore > 30:
			add("The CA score must be between 0 and 30")
		case entry.ExamScore < 0 || entry.ExamScore > 70:
			add("The exam score must be between 0 and 70")
		}
	}

	// The problems come out in the order the entries were submitted, which is
	// the order the teacher is looking at them, so the grid can highlight them
	// top to bottom without re-sorting.
	return problems
}

// writeBatchValidationError reports a rejected batch with the same 400 the
// single-subject save uses, plus the per-entry detail the grid needs.
func writeBatchValidationError(w http.ResponseWriter, problems []entryProblem) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":  fmt.Sprintf("%d score(s) could not be saved. Nothing was changed.", len(problems)),
		"errors": problems,
	})
}
