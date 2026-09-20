package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"

	"school-backend/models"
)

// FeedbackService owns every read and write of the `feedback` table: the
// public form's INSERT, and the admin screen's list, detail, status and note
// updates.
//
// WHY THIS IS A SERVICE AND NOT CODE IN THE HANDLER. Two callers with very
// different trust levels write and read this table -- an anonymous public
// endpoint, and an admin-only screen -- and the rules that matter (what a
// valid submission is, what a valid status is, what the search actually
// matches) must be the same for both and must not be re-derived per request.
// Keeping them here also means the validation is testable without an HTTP
// request in the way.
//
// UNTRUSTED INPUT. Everything the public endpoint passes in arrived from the
// open internet, so this service validates rather than assumes: the category
// is checked against the fixed set, the rating against 1-5, the message
// against a length floor and ceiling, and the email address is parsed rather
// than pattern-matched. The database's CHECK constraints are the backstop
// behind those checks, not the first line of defence.

// Field limits, applied server-side. The form's own maxlength attributes are a
// convenience for the visitor and are never the reason a value is accepted.
//
// FeedbackMessageMinLen exists because the first thing a spam bot sends is an
// empty or one-character body. It is deliberately low -- a short "the gallery
// is broken" is legitimate feedback -- so the floor is set to reject noise
// rather than to judge usefulness.
const (
	FeedbackNameMaxLen    = 120
	FeedbackEmailMaxLen   = 254 // the RFC 5321 maximum for an email address
	FeedbackMessageMinLen = 5
	FeedbackMessageMaxLen = 4000
	FeedbackNotesMaxLen   = 4000

	// FeedbackDefaultLimit and FeedbackMaxLimit bound the admin list. 50 is what
	// one page shows; 200 is the ceiling a request may ask for, so a crafted
	// ?limit=100000 cannot ask the server to materialise the whole table.
	FeedbackDefaultLimit = 50
	FeedbackMaxLimit     = 200
)

// ErrFeedbackNotFound is returned when a feedback ID does not exist, so a
// caller can answer 404 without inspecting driver-specific error text.
var ErrFeedbackNotFound = errors.New("feedback not found")

// FeedbackValidationError is a rejected input value, tagged with the field it
// belongs to so the form can put the message beside the right control instead
// of showing one generic failure for the whole submission.
type FeedbackValidationError struct {
	Field   string
	Message string
}

func (e *FeedbackValidationError) Error() string { return e.Message }

// FeedbackInput is one submission from the public form, already parsed into
// typed values by the handler. Rating is a pointer because "no rating given"
// and "rated zero" are different things, and only the first is meaningful.
type FeedbackInput struct {
	Name     string
	Email    string
	Category string
	Rating   *int
	Message  string
}

// Validate checks a submission and returns the first problem found, or nil.
//
// It NORMALISES as well as checks: the returned input has its whitespace
// trimmed and a blank category resolved to 'general'. Trimming here rather
// than at each use is what stops "   " from being stored as a name, and stops
// a message of only spaces from passing the length floor.
func (in FeedbackInput) Validate() (FeedbackInput, error) {
	out := in

	out.Name = strings.TrimSpace(in.Name)
	out.Email = strings.TrimSpace(in.Email)
	out.Category = strings.TrimSpace(in.Category)
	out.Message = strings.TrimSpace(in.Message)

	if out.Name != "" && len([]rune(out.Name)) > FeedbackNameMaxLen {
		return out, &FeedbackValidationError{"name", fmt.Sprintf("Name must be %d characters or fewer.", FeedbackNameMaxLen)}
	}

	if out.Email != "" {
		if len(out.Email) > FeedbackEmailMaxLen {
			return out, &FeedbackValidationError{"email", "That email address is too long."}
		}
		// net/mail rather than a regular expression: an address is a small
		// grammar, and the hand-rolled patterns that usually stand in for it
		// reject valid addresses and accept invalid ones in roughly equal
		// measure.
		parsed, err := mail.ParseAddress(out.Email)
		if err != nil || parsed.Address != out.Email {
			return out, &FeedbackValidationError{"email", "Please enter a valid email address, or leave the field empty."}
		}
	}

	// A blank category is not an error: the form offers "General Feedback" as
	// its default and a visitor who does not pick one has still not told a lie.
	// An unrecognised one IS an error -- it means the value did not come from
	// the form, and storing it would put a category in the database that the
	// admin filters cannot select.
	if out.Category == "" {
		out.Category = models.FeedbackCategoryGeneral
	} else if !models.IsValidFeedbackCategory(out.Category) {
		return out, &FeedbackValidationError{"category", "Please choose one of the listed feedback types."}
	}

	if out.Rating != nil && (*out.Rating < 1 || *out.Rating > 5) {
		return out, &FeedbackValidationError{"rating", "Please rate between 1 and 5, or leave the rating blank."}
	}

	if out.Message == "" {
		return out, &FeedbackValidationError{"message", "Please write your feedback before submitting."}
	}
	messageLen := len([]rune(out.Message))
	if messageLen < FeedbackMessageMinLen {
		return out, &FeedbackValidationError{"message", fmt.Sprintf("Please write at least %d characters so we can understand your feedback.", FeedbackMessageMinLen)}
	}
	if messageLen > FeedbackMessageMaxLen {
		return out, &FeedbackValidationError{"message", fmt.Sprintf("Please keep your feedback under %d characters.", FeedbackMessageMaxLen)}
	}

	return out, nil
}

// FeedbackService reads and writes the feedback table.
type FeedbackService struct {
	DB *sql.DB
}

// NewFeedbackService returns a service backed by db.
func NewFeedbackService(db *sql.DB) *FeedbackService {
	return &FeedbackService{DB: db}
}

// feedbackColumns is the one column list every read uses, in the one order
// scanFeedbackRow expects. Naming it once means the list and the scan cannot
// drift apart silently.
const feedbackColumns = `id, name, email, category, rating, message, status, admin_notes, reviewed_at, reviewed_by, created_at, updated_at`

// Create stores one validated submission and returns its new ID.
//
// The input is validated again here even though the handler already did, and
// that is not redundant caution: this is the method that writes, so it is the
// one that has to be safe for any caller. A future second caller -- an import
// script, an admin-entered record -- gets the same guarantees for free.
func (s *FeedbackService) Create(ctx context.Context, in FeedbackInput) (int, error) {
	valid, err := in.Validate()
	if err != nil {
		return 0, err
	}

	// NULL rather than '' for an absent name, email or rating. An empty string
	// is a value the visitor chose not to supply; NULL is the absence of one,
	// and it is what lets the admin screen tell "anonymous" from "typed
	// nothing" without guessing.
	var name, email any
	if valid.Name != "" {
		name = valid.Name
	}
	if valid.Email != "" {
		email = valid.Email
	}
	var rating any
	if valid.Rating != nil {
		rating = *valid.Rating
	}

	var id int
	err = s.DB.QueryRowContext(ctx, `
		INSERT INTO feedback (name, email, category, rating, message)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, name, email, valid.Category, rating, valid.Message).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert feedback: %w", err)
	}
	return id, nil
}

// FeedbackFilter is the admin list's query: which rows to show, and how many.
// Every field is optional; the zero value means "everything, newest first".
type FeedbackFilter struct {
	Status   string
	Category string
	Rating   *int
	Search   string
	Limit    int
	Offset   int
}

// FeedbackSummary is the count behind each status, for the admin summary
// cards. Total is every row, including archived ones.
type FeedbackSummary struct {
	Total    int
	New      int
	Reviewed int
	Resolved int
	Archived int
}

// FeedbackPage is one page of results plus the size of the set it was drawn
// from, so the admin screen can say "12 of 340" instead of implying that the
// page is everything.
type FeedbackPage struct {
	Items  []models.Feedback
	Total  int
	Limit  int
	Offset int
}

// whereClause builds the filter's SQL and its arguments, numbering
// placeholders from $1 in the order the clauses are appended.
//
// Values are always passed as bound parameters -- never interpolated into the
// statement text -- so a search box cannot become an injection point. The one
// thing that IS assembled from input is the placeholder NUMBER, and that comes
// from a counter this function owns, not from the request.
func (f FeedbackFilter) whereClause() (string, []any) {
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 4)

	if f.Status != "" && models.IsValidFeedbackStatus(f.Status) {
		args = append(args, f.Status)
		clauses = append(clauses, "status = $"+strconv.Itoa(len(args)))
	}
	if f.Category != "" && models.IsValidFeedbackCategory(f.Category) {
		args = append(args, f.Category)
		clauses = append(clauses, "category = $"+strconv.Itoa(len(args)))
	}
	if f.Rating != nil {
		args = append(args, *f.Rating)
		clauses = append(clauses, "rating = $"+strconv.Itoa(len(args)))
	}
	if term := strings.TrimSpace(f.Search); term != "" {
		// One parameter, matched against three columns: name, email and the
		// message itself. A visitor searching "fees" is asking "where is
		// 'fees' mentioned", not "which field did I mean".
		//
		// The term is wrapped in % here, in Go, and any % or _ the visitor
		// typed is escaped first -- otherwise searching for "100%" would match
		// every row, and "a_b" would match "a b".
		args = append(args, "%"+escapeLikePattern(term)+"%")
		n := "$" + strconv.Itoa(len(args))
		// coalesce because name and email are nullable: NULL ILIKE '%x%' is
		// NULL, not false, and a row with no name at all would be dropped from
		// a search that should have found it by its message text.
		clauses = append(clauses, "(coalesce(name, '') ILIKE "+n+` ESCAPE '\'`+
			" OR coalesce(email, '') ILIKE "+n+` ESCAPE '\'`+
			" OR message ILIKE "+n+` ESCAPE '\'`+")")
	}

	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// escapeLikePattern neutralises the wildcards ILIKE would otherwise read out
// of the visitor's own search text. Without it, a search for "100%" matches
// every row and "_" matches any single character, so the results would not
// correspond to what was typed.
//
// The backslash is escaped first, and first is the only order that works: if
// '%' were replaced before '\', the backslash just added would be escaped
// again on the next step.
func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// normalizePaging clamps the requested limit and offset into range, so a
// crafted ?limit= or ?offset= cannot make the server fetch an unbounded set or
// a negative window.
func (f FeedbackFilter) normalizePaging() (limit, offset int) {
	limit = f.Limit
	if limit <= 0 {
		limit = FeedbackDefaultLimit
	}
	if limit > FeedbackMaxLimit {
		limit = FeedbackMaxLimit
	}
	offset = f.Offset
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// List returns one page of feedback matching the filter, newest first, along
// with the total number of matching rows.
//
// The count is a second query rather than a window function so that the
// filtered total stays correct with LIMIT applied; both share whereClause, so
// the count and the page can never be answering about different sets.
func (s *FeedbackService) List(ctx context.Context, filter FeedbackFilter) (FeedbackPage, error) {
	limit, offset := filter.normalizePaging()
	where, args := filter.whereClause()

	page := FeedbackPage{Items: []models.Feedback{}, Total: 0, Limit: limit, Offset: offset}

	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM feedback`+where, args...).Scan(&page.Total); err != nil {
		return page, fmt.Errorf("count feedback: %w", err)
	}

	// The LIMIT/OFFSET placeholders continue the numbering where the WHERE
	// clause stopped, which is why the argument list is appended to rather than
	// rebuilt.
	query := `SELECT ` + feedbackColumns + ` FROM feedback` + where +
		` ORDER BY created_at DESC, id DESC LIMIT $` + strconv.Itoa(len(args)+1) +
		` OFFSET $` + strconv.Itoa(len(args)+2)
	args = append(args, limit, offset)

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return page, fmt.Errorf("query feedback: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		item, err := scanFeedbackRow(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, fmt.Errorf("iterate feedback: %w", err)
	}
	return page, nil
}

// Summary returns the count behind each status. It is one round trip with
// FILTER aggregates rather than five COUNT queries, which matters on Neon
// where every round trip carries latency -- the same reasoning the home page's
// statistics query already follows.
func (s *FeedbackService) Summary(ctx context.Context) (FeedbackSummary, error) {
	var summary FeedbackSummary
	err := s.DB.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'new'),
			COUNT(*) FILTER (WHERE status = 'reviewed'),
			COUNT(*) FILTER (WHERE status = 'resolved'),
			COUNT(*) FILTER (WHERE status = 'archived')
		FROM feedback
	`).Scan(&summary.Total, &summary.New, &summary.Reviewed, &summary.Resolved, &summary.Archived)
	if err != nil {
		return summary, fmt.Errorf("summarise feedback: %w", err)
	}
	return summary, nil
}

// CountNew returns how many submissions are still unreviewed. It backs the
// sidebar badge, which is why it is a single indexed COUNT rather than a call
// to Summary.
func (s *FeedbackService) CountNew(ctx context.Context) (int, error) {
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM feedback WHERE status = 'new'`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count new feedback: %w", err)
	}
	return count, nil
}

// Get returns one submission, or ErrFeedbackNotFound.
func (s *FeedbackService) Get(ctx context.Context, id int) (models.Feedback, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+feedbackColumns+` FROM feedback WHERE id = $1`, id)
	item, err := scanFeedbackRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Feedback{}, ErrFeedbackNotFound
	}
	return item, err
}

// UpdateStatus sets the review state and records who reviewed it and when.
//
// The status is checked against models.FeedbackStatuses here, not trusted from
// the caller: the endpoint that reaches this takes its value from a browser.
//
// reviewed_at/reviewed_by are CLEARED when the row is moved back to 'new'. A
// row whose status says "not yet reviewed" must not also carry a review
// timestamp -- that pair contradicting itself is worse than losing the earlier
// timestamp, because the admin screen prints both side by side.
func (s *FeedbackService) UpdateStatus(ctx context.Context, id int, status, reviewedBy string) error {
	status = strings.TrimSpace(status)
	if !models.IsValidFeedbackStatus(status) {
		return &FeedbackValidationError{"status", "That is not a status feedback can be set to."}
	}

	var result sql.Result
	var err error
	if status == models.FeedbackStatusNew {
		result, err = s.DB.ExecContext(ctx, `
			UPDATE feedback
			SET status = $1, reviewed_at = NULL, reviewed_by = NULL, updated_at = NOW()
			WHERE id = $2
		`, status, id)
	} else {
		result, err = s.DB.ExecContext(ctx, `
			UPDATE feedback
			SET status = $1, reviewed_at = NOW(), reviewed_by = $2, updated_at = NOW()
			WHERE id = $3
		`, status, nullableString(reviewedBy), id)
	}
	if err != nil {
		return fmt.Errorf("update feedback status: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrFeedbackNotFound
	}
	return nil
}

// UpdateNotes replaces the office's internal note on a submission.
//
// An empty note is stored as NULL rather than an empty string, for the same
// reason an absent name is: "no note" is the absence of one, and NULL is how
// the column says that without the admin screen having to treat the empty
// string as a special case.
func (s *FeedbackService) UpdateNotes(ctx context.Context, id int, notes string) error {
	notes = strings.TrimSpace(notes)
	if len([]rune(notes)) > FeedbackNotesMaxLen {
		return &FeedbackValidationError{"admin_notes", fmt.Sprintf("Notes must be %d characters or fewer.", FeedbackNotesMaxLen)}
	}

	result, err := s.DB.ExecContext(ctx, `
		UPDATE feedback SET admin_notes = $1, updated_at = NOW() WHERE id = $2
	`, nullableString(notes), id)
	if err != nil {
		return fmt.Errorf("update feedback notes: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrFeedbackNotFound
	}
	return nil
}

// nullableString turns an empty string into a SQL NULL and anything else into
// itself, for the nullable TEXT columns this service writes.
func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// rowScanner is the part of *sql.Row and *sql.Rows that scanFeedbackRow needs,
// so one scan serves both the single-row and the list path.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanFeedbackRow reads one row in feedbackColumns order.
//
// reviewed_at goes through sql.NullTime before it becomes a *time.Time: the
// driver hands back a NULL as an unassignable value otherwise, and this column
// is NULL for every row that has not been reviewed yet -- which is every row
// when the feature is first deployed.
func scanFeedbackRow(row rowScanner) (models.Feedback, error) {
	var (
		item       models.Feedback
		name       sql.NullString
		email      sql.NullString
		rating     sql.NullInt64
		adminNotes sql.NullString
		reviewedAt sql.NullTime
		reviewedBy sql.NullString
	)
	err := row.Scan(
		&item.ID, &name, &email, &item.Category, &rating, &item.Message,
		&item.Status, &adminNotes, &reviewedAt, &reviewedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Feedback{}, err
		}
		return models.Feedback{}, fmt.Errorf("scan feedback: %w", err)
	}

	if name.Valid {
		item.Name = &name.String
	}
	if email.Valid {
		item.Email = &email.String
	}
	if rating.Valid {
		value := int(rating.Int64)
		item.Rating = &value
	}
	if adminNotes.Valid {
		item.AdminNotes = &adminNotes.String
	}
	if reviewedAt.Valid {
		item.ReviewedAt = &reviewedAt.Time
	}
	if reviewedBy.Valid {
		item.ReviewedBy = &reviewedBy.String
	}
	return item, nil
}
