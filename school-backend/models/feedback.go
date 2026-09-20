package models

import "time"

// Feedback is one visitor submission from the public feedback form.
//
// Name and Email are pointers because the column is nullable and anonymous
// feedback is a supported case, not a fallback: a NULL name is rendered as
// "Anonymous" by the admin screen, and a NULL email simply means the visitor
// left no way to be contacted. Scanning either into a plain string would turn
// every anonymous submission into a scan error.
//
// The same applies to Rating (no rating given) and to AdminNotes /
// ReviewedAt / ReviewedBy, which are NULL until an administrator actually
// reviews the row.
type Feedback struct {
	ID         int        `json:"id" db:"id"`
	Name       *string    `json:"name" db:"name"`
	Email      *string    `json:"email" db:"email"`
	Category   string     `json:"category" db:"category"`
	Rating     *int       `json:"rating" db:"rating"`
	Message    string     `json:"message" db:"message"`
	Status     string     `json:"status" db:"status"`
	AdminNotes *string    `json:"admin_notes" db:"admin_notes"`
	ReviewedAt *time.Time `json:"reviewed_at" db:"reviewed_at"`
	ReviewedBy *string    `json:"reviewed_by" db:"reviewed_by"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at" db:"updated_at"`
}

// The feedback categories and their display labels.
//
// These constants are the single source of truth shared by the public form's
// dropdown, the admin filters, and the server-side validation that refuses
// anything else. They exist so that the value stored in the database is never
// taken from the visitor's own text: the form submits one of these slugs, and
// a request supplying anything outside the set is rejected rather than stored
// and escaped later.
const (
	FeedbackCategorySuggestion    = "suggestion"
	FeedbackCategoryComplaint     = "complaint"
	FeedbackCategoryWebsiteIssue  = "website_issue"
	FeedbackCategorySchoolService = "school_service"
	FeedbackCategoryCompliment    = "compliment"
	FeedbackCategoryGeneral       = "general"
	FeedbackCategoryOther         = "other"
)

// Feedback lifecycle states. Feedback is never deleted by the application --
// FeedbackStatusArchived is how a row leaves the working list, so retiring a
// submission does not destroy the record of it.
const (
	FeedbackStatusNew      = "new"
	FeedbackStatusReviewed = "reviewed"
	FeedbackStatusResolved = "resolved"
	FeedbackStatusArchived = "archived"
)

// FeedbackOption is one choice in a category or status list: Value is what is
// stored and compared, Label is what a person reads.
type FeedbackOption struct {
	Value string
	Label string
}

// FeedbackCategories lists every category in the order the form offers them,
// and is what the public dropdown, the admin category filter and the
// server-side validator all iterate. A value that is not in this slice is not
// a category, by definition.
var FeedbackCategories = []FeedbackOption{
	{FeedbackCategorySuggestion, "Suggestion"},
	{FeedbackCategoryComplaint, "Complaint"},
	{FeedbackCategoryWebsiteIssue, "Website Issue"},
	{FeedbackCategorySchoolService, "School Service"},
	{FeedbackCategoryCompliment, "Compliment"},
	{FeedbackCategoryGeneral, "General Feedback"},
	{FeedbackCategoryOther, "Other"},
}

// FeedbackStatuses lists every review state, in the order the workflow moves
// through them, so the admin filter reads as a lifecycle rather than an
// arbitrary set.
var FeedbackStatuses = []FeedbackOption{
	{FeedbackStatusNew, "New"},
	{FeedbackStatusReviewed, "Reviewed"},
	{FeedbackStatusResolved, "Resolved"},
	{FeedbackStatusArchived, "Archived"},
}

// FeedbackCategoryLabel returns the display label for a stored category value,
// falling back to the value itself so an unrecognised row renders as something
// rather than as a blank cell.
func FeedbackCategoryLabel(value string) string {
	for _, option := range FeedbackCategories {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

// FeedbackStatusLabel returns the display label for a stored status value.
func FeedbackStatusLabel(value string) string {
	for _, option := range FeedbackStatuses {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

// IsValidFeedbackCategory reports whether value is one of the categories the
// form may submit. This is the check the server performs on the submitted
// category; the public dropdown is a convenience, not the rule.
func IsValidFeedbackCategory(value string) bool {
	for _, option := range FeedbackCategories {
		if option.Value == value {
			return true
		}
	}
	return false
}

// IsValidFeedbackStatus reports whether value is a status an administrator may
// set. A status arriving from a browser is never trusted directly -- this is
// what it is checked against.
func IsValidFeedbackStatus(value string) bool {
	for _, option := range FeedbackStatuses {
		if option.Value == value {
			return true
		}
	}
	return false
}
