package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"

	"github.com/gorilla/mux"
)

// This file is the whole HTTP surface of the public feedback feature:
//
//	GET  /feedback                     the public form            (anyone)
//	POST /feedback                     the public submission      (anyone)
//	GET  /admin/feedback               the admin management screen (admin only)
//	GET  /admin/feedback/{id}          one submission as JSON      (admin only)
//	PUT  /admin/feedback/{id}/status   change the review state     (admin only)
//	PUT  /admin/feedback/{id}/notes    write the internal note     (admin only)
//
// The page handler for /admin/feedback lives here rather than in pages.go so
// the feature is one file to read. It is still a *PageHandler method, because
// every other server-rendered dashboard page goes through PageHandler.render,
// which is what merges in the sidebar profile card and fills the notification
// badge -- reimplementing that here would give the page a sidebar that does not
// match the rest of the portal.
//
// THE PUBLIC ENDPOINT IS UNTRUSTED. It is the only route in this file that
// anyone on the internet can reach, and it is treated as such: the body is
// size-capped, every value is validated server-side, the response never carries
// an internal ID or a database error, and three cheap anti-abuse checks run
// before any of it touches the database.

// feedbackMaxBodyBytes caps the request body. A maximum-length message is
// 4000 characters, which is at most 16 KiB even in a 4-byte-per-character
// script, so 32 KiB accepts every legitimate submission with room for the
// other fields and refuses a body designed to occupy memory.
const feedbackMaxBodyBytes = 32 << 10

// The anti-abuse thresholds. They are deliberately gentle: the goal is to make
// bulk submission tedious, not to interrogate a parent who is filing a
// complaint twice because the first attempt hit a validation error.
const (
	// feedbackMinSubmitInterval is measured from the last STORED submission,
	// not from the last attempt. A visitor who mistypes their email and
	// resubmits immediately is not throttled; a script that has just landed a
	// submission is.
	feedbackMinSubmitInterval = 20 * time.Second
	// feedbackMaxSubmissionsPerHour counts attempts of every outcome, so a
	// script cannot use failing requests to keep probing the endpoint.
	feedbackMaxSubmissionsPerHour = 5
	// feedbackMinFillSeconds is the time-trap floor: the form records when it
	// was rendered, and a submission that comes back faster than this was not
	// typed by a person.
	feedbackMinFillSeconds = 2
	// feedbackThrottleMaxClients bounds the throttle's memory. See
	// feedbackThrottle.allow for what happens at the bound.
	feedbackThrottleMaxClients = 5000
)

// FeedbackHandler serves the public feedback endpoint and the admin API that
// manages what it stores.
type FeedbackHandler struct {
	DB       *sql.DB
	Service  *services.FeedbackService
	Throttle *feedbackThrottle
}

// NewFeedbackHandler wires a handler to its database.
func NewFeedbackHandler(db *sql.DB) *FeedbackHandler {
	return &FeedbackHandler{
		DB:       db,
		Service:  services.NewFeedbackService(db),
		Throttle: newFeedbackThrottle(),
	}
}

// service returns the feedback service, creating it on first use so a
// zero-value handler (as a test may construct) still works.
func (h *FeedbackHandler) service() *services.FeedbackService {
	if h.Service == nil {
		h.Service = services.NewFeedbackService(h.DB)
	}
	return h.Service
}

// throttle returns the anti-abuse limiter, creating it on first use for the
// same reason.
func (h *FeedbackHandler) throttle() *feedbackThrottle {
	if h.Throttle == nil {
		h.Throttle = newFeedbackThrottle()
	}
	return h.Throttle
}

// ---------------------------------------------------------------------------
// Anti-abuse
// ---------------------------------------------------------------------------

// feedbackThrottle is a per-client submission limiter held in memory.
//
// WHY IN MEMORY AND NOT A TABLE. A rate limit needs a short-lived counter, not
// a permanent record: writing one row per visitor into the database would mean
// the school holds a log of who visited the website and when, which is exactly
// the personal data this feature is built not to collect (see the note at the
// top of migrations/020_public_feedback.sql). The cost of that choice is
// stated plainly rather than hidden: the counts are PER SERVER PROCESS, so
// they reset on restart and are not shared between instances. For a school
// website behind one process that is the right trade; an installation that
// scales to several instances would want a shared store, and this is the piece
// to change.
type feedbackThrottle struct {
	mu      sync.Mutex
	clients map[string]*feedbackClientRecord
	// now is injectable so a test can advance time without sleeping.
	now func() time.Time
}

// feedbackClientRecord is one client's short history.
type feedbackClientRecord struct {
	// attempts holds every submission attempt in the last hour, whatever the
	// outcome, and is what the hourly cap is measured against.
	attempts []time.Time
	// lastStored is when a submission from this client was last written to the
	// database, and is what the minimum interval is measured from.
	lastStored time.Time
}

func newFeedbackThrottle() *feedbackThrottle {
	return &feedbackThrottle{clients: map[string]*feedbackClientRecord{}, now: time.Now}
}

// allow reports whether this client may attempt a submission now, and records
// the attempt when it says yes.
//
// It returns a reason as well as a decision so the caller can answer with
// something a person can act on -- "you have already sent us feedback, please
// wait a moment" rather than a bare 429.
func (t *feedbackThrottle) allow(key string) (bool, string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	cutoff := now.Add(-time.Hour)

	// Drop the whole map when it grows past the bound, rather than letting an
	// attacker with a large address pool turn the limiter itself into the
	// memory exhaustion it exists to prevent. This does clear every client's
	// history, so a determined attacker can reset the counters by flooding
	// from many addresses -- and the honest assessment is that the minimum
	// interval is then briefly unenforced. The endpoint still validates every
	// field and still writes only a bounded row, so what is lost is rate
	// limiting, not safety.
	if len(t.clients) > feedbackThrottleMaxClients {
		log.Printf("feedback: throttle map exceeded %d clients; resetting to bound memory use", feedbackThrottleMaxClients)
		t.clients = map[string]*feedbackClientRecord{}
	}

	record, ok := t.clients[key]
	if !ok {
		record = &feedbackClientRecord{}
		t.clients[key] = record
	}

	// Prune this client's expired attempts. Only the requesting client's slice
	// is trimmed: a full sweep on every request would make each submission cost
	// O(clients), so stale entries for clients that never come back are
	// reclaimed by the map reset above instead.
	kept := record.attempts[:0]
	for _, at := range record.attempts {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	record.attempts = kept

	if len(record.attempts) >= feedbackMaxSubmissionsPerHour {
		return false, "You have sent us several messages already. Please try again a little later."
	}
	if !record.lastStored.IsZero() && now.Sub(record.lastStored) < feedbackMinSubmitInterval {
		return false, "We have already received your feedback. Please wait a moment before sending another."
	}

	record.attempts = append(record.attempts, now)
	return true, ""
}

// recordStored notes that a submission from this client was written to the
// database, which starts the minimum-interval cooldown.
func (t *feedbackThrottle) recordStored(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	record, ok := t.clients[key]
	if !ok {
		record = &feedbackClientRecord{}
		t.clients[key] = record
	}
	record.lastStored = t.now()
}

// clientKey identifies the submitting client for rate limiting.
//
// IT USES RemoteAddr AND DELIBERATELY NOT X-Forwarded-For. That header is
// supplied by the client unless a trusted proxy rewrites it, so reading it
// would let a spammer bypass the limit entirely by inventing a new value on
// every request -- a rate limiter keyed on attacker-controlled input is not a
// rate limiter. RemoteAddr is the actual peer address of the TCP connection
// and cannot be forged from the far end. A deployment that puts this server
// behind a reverse proxy would want to read the header the proxy sets, but
// only after confirming the proxy is the one setting it; that is a deployment
// decision, not a default.
func clientKey(r *http.Request) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if remote == "" {
		// No peer address at all (a synthetic request in a test). Grouping
		// these under one key keeps the limiter working rather than silently
		// exempting them.
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

// ---------------------------------------------------------------------------
// The public endpoint
// ---------------------------------------------------------------------------

// feedbackSubmission is the wire shape of one submission, shared by both
// encodings the endpoint accepts. Every field is a string because the form
// posts strings; ratingValue additionally accepts a bare JSON number so a
// programmatic client is not forced to quote it.
type feedbackSubmission struct {
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Category string      `json:"category"`
	Rating   ratingValue `json:"rating"`
	Message  string      `json:"message"`
	// Website is the honeypot. It is hidden from people and never labelled as
	// anything a visitor should fill in; see SubmitFeedback.
	Website string `json:"website"`
	// FormStarted is the unix time the form was rendered, used as a
	// time-trap. See feedbackMinFillSeconds.
	FormStarted string `json:"form_started"`
}

// ratingValue accepts a rating from either encoding: the radio group on the
// form sends its value as a string, and a JSON client may reasonably send a
// bare number. Both normalise to the string form, which is parsed and range
// checked in one place afterwards.
type ratingValue string

func (v *ratingValue) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	switch {
	case trimmed == "null" || trimmed == `""`:
		*v = ""
		return nil
	case strings.HasPrefix(trimmed, `"`):
		var decoded string
		if err := json.Unmarshal(data, &decoded); err != nil {
			return err
		}
		*v = ratingValue(decoded)
		return nil
	default:
		// A bare number, or something that will fail the range/parse check
		// below with a message the visitor can act on.
		*v = ratingValue(trimmed)
		return nil
	}
}

// feedbackNotice maps a redirect code to the message the public page shows.
//
// THE CODE IS THE ONLY THING THAT TRAVELS IN THE URL. Reflecting a validation
// message would put visitor-supplied text (or a crafted string) into a link
// that the server then renders, so the redirect carries a short fixed code and
// the text is looked up here, on the server, from a closed set.
var feedbackNotice = map[string]struct {
	Kind    string // "success", "error", or "info"
	Message string
}{
	"sent": {
		"success",
		"Thank you for your feedback! Your feedback has been received and will help us improve Richsteve Academy.",
	},
	"name":     {"error", "Please check the name you entered and try again."},
	"email":    {"error", "Please check the email address you entered, or leave it empty."},
	"category": {"error", "Please choose one of the listed feedback types."},
	"rating":   {"error", "Please rate between 1 and 5, or leave the rating blank."},
	"message":  {"error", "Please write your feedback before submitting."},
	"rate":     {"error", "We have already received your feedback. Please wait a moment before sending another."},
	"spam":     {"error", "Your submission could not be processed. Please try again."},
	"invalid":  {"error", "Something was wrong with that submission. Please check the form and try again."},
	"error":    {"error", "We could not save your feedback just now. Please try again in a moment."},
}

// SubmitFeedback stores one public submission.
//
// This is the untrusted endpoint. The order of the checks is deliberate:
// the cheap, state-only guards run first so that a flood is turned away before
// the server spends anything parsing a body or reaching the database, and the
// content validation runs last, immediately before the insert.
func (h *FeedbackHandler) SubmitFeedback(w http.ResponseWriter, r *http.Request) {
	// Cap the body before anything reads it, so a request cannot make the
	// server allocate an unbounded buffer.
	r.Body = http.MaxBytesReader(w, r.Body, feedbackMaxBodyBytes)

	key := clientKey(r)

	if allowed, reason := h.throttle().allow(key); !allowed {
		// Logged with the client key, without the submission's content: the
		// message text is the visitor's, and it does not belong in the server
		// log.
		log.Printf("feedback: submission from %s refused by the rate limiter", key)
		h.reject(w, r, http.StatusTooManyRequests, "rate", reason)
		return
	}

	submission, ok := decodeFeedbackSubmission(w, r)
	if !ok {
		h.reject(w, r, http.StatusBadRequest, "invalid", "Something was wrong with that submission. Please check the form and try again.")
		return
	}

	// HONEYPOT. The field is hidden in the form and has no label a person would
	// fill in, so anything in it was put there by something that read the HTML
	// rather than looked at it.
	//
	// The submission is refused rather than silently accepted. Quietly
	// reporting success while storing nothing is the usual honeypot technique,
	// and it is the wrong one here: the field is named "website", which is
	// exactly what a browser's autofill may offer to populate, and a real
	// parent whose message was accepted-looking but discarded would never know
	// to try again. A clear error costs the spam bot one hint and costs a
	// person nothing.
	if strings.TrimSpace(submission.Website) != "" {
		log.Printf("feedback: honeypot field was filled by %s; submission refused", key)
		h.reject(w, r, http.StatusBadRequest, "spam", "Your submission could not be processed. Please try again.")
		return
	}

	// TIME TRAP. Only a floor: a submission that comes back faster than a
	// person could have typed it is automated. There is deliberately no upper
	// bound, because someone who opens the page, goes to a meeting and submits
	// two hours later has done nothing wrong, and refusing them to catch a bot
	// that waits would trade a real visitor for a hypothetical one.
	//
	// This is a speed bump, not a security control: the value is in the
	// request and can be forged. It is here because it costs nothing and stops
	// the simplest scripts.
	if started, err := strconv.ParseInt(strings.TrimSpace(submission.FormStarted), 10, 64); err == nil {
		if time.Since(time.Unix(started, 0)) < feedbackMinFillSeconds*time.Second {
			log.Printf("feedback: submission from %s arrived faster than a person could type it", key)
			h.reject(w, r, http.StatusBadRequest, "spam", "Your submission could not be processed. Please try again.")
			return
		}
	}

	rating, ok := parseFeedbackRating(string(submission.Rating))
	if !ok {
		h.reject(w, r, http.StatusBadRequest, "rating", "Please rate between 1 and 5, or leave the rating blank.")
		return
	}

	input := services.FeedbackInput{
		Name:     submission.Name,
		Email:    submission.Email,
		Category: submission.Category,
		Rating:   rating,
		Message:  submission.Message,
	}

	if _, err := h.service().Create(r.Context(), input); err != nil {
		var invalid *services.FeedbackValidationError
		if errors.As(err, &invalid) {
			// A field-level rejection is safe to explain: it is about what the
			// visitor typed, and says nothing about the system.
			code := invalid.Field
			if _, known := feedbackNotice[code]; !known {
				code = "invalid"
			}
			h.reject(w, r, http.StatusBadRequest, code, invalid.Message)
			return
		}
		// Anything else is the server's problem. The detail goes to the log;
		// the visitor gets a generic message, because a database error text or
		// a driver message is not theirs to see and can describe the schema.
		log.Printf("feedback: failed to store submission from %s: %v", key, err)
		h.reject(w, r, http.StatusInternalServerError, "error", "We could not save your feedback just now. Please try again in a moment.")
		return
	}

	h.throttle().recordStored(key)

	if feedbackWantsJSON(r) {
		// The new row's ID is deliberately NOT returned. It is an internal
		// identifier the visitor has no use for, and handing out sequential
		// IDs from a public endpoint tells anyone watching how much feedback
		// the school receives.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"message": "Thank you for your feedback! Your feedback has been received and will help us improve Richsteve Academy.",
		})
		return
	}

	// The no-JavaScript path. Redirecting after a POST is what stops a refresh
	// from resubmitting: the browser's last request becomes a GET, which
	// carries no body.
	http.Redirect(w, r, "/feedback?notice=sent", http.StatusSeeOther)
}

// reject answers a refused submission in whichever shape the caller speaks:
// JSON for the form's script, a redirect with a notice code for a plain form
// post.
func (h *FeedbackHandler) reject(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	if feedbackWantsJSON(r) {
		writeJSONError(w, status, message)
		return
	}
	notice := code
	if _, known := feedbackNotice[notice]; !known {
		notice = "invalid"
	}
	http.Redirect(w, r, "/feedback?notice="+notice, http.StatusSeeOther)
}

// feedbackWantsJSON reports whether the caller expects a JSON answer. The
// public form's script sets both signals; a plain HTML form sets neither.
func feedbackWantsJSON(r *http.Request) bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Requested-With")), "XMLHttpRequest")
}

// decodeFeedbackSubmission reads a submission from a JSON or form-encoded
// body. It reports false when the body cannot be read at all, which the caller
// answers with a generic message rather than the decoder's own error -- that
// text names internal Go types.
func decodeFeedbackSubmission(w http.ResponseWriter, r *http.Request) (feedbackSubmission, bool) {
	var submission feedbackSubmission

	if feedbackWantsJSON(r) {
		decoder := json.NewDecoder(r.Body)
		// Unknown fields are refused: the form sends a known set, so an extra
		// key means the request was not built by this page, and silently
		// ignoring it would hide a client drifting out of step with the server.
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&submission); err != nil {
			return submission, false
		}
		// A second JSON value in the body is not part of the contract and
		// usually means something other than the form is talking to us.
		if decoder.More() {
			return submission, false
		}
		return submission, true
	}

	if err := r.ParseForm(); err != nil {
		return submission, false
	}
	submission.Name = r.PostForm.Get("name")
	submission.Email = r.PostForm.Get("email")
	submission.Category = r.PostForm.Get("category")
	submission.Rating = ratingValue(r.PostForm.Get("rating"))
	submission.Message = r.PostForm.Get("message")
	submission.Website = r.PostForm.Get("website")
	submission.FormStarted = r.PostForm.Get("form_started")
	return submission, true
}

// parseFeedbackRating turns the submitted rating text into a value the service
// will accept: nil for "not given", or a pointer to 1-5. Anything else is
// reported as invalid rather than clamped, because a rating of 9 is not a
// rating of 5 and quietly storing one as the other would put a number in the
// school's reports that nobody chose.
func parseFeedbackRating(raw string) (*int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil || value < 1 || value > 5 {
		return nil, false
	}
	return &value, true
}

// ---------------------------------------------------------------------------
// The public page
// ---------------------------------------------------------------------------

// FeedbackForm renders the public feedback form.
//
// It is a *PageHandler method so it goes through the same render path as the
// home and gallery pages: the public layout with the school's own header,
// navigation and footer, which is what makes the page part of the website
// rather than a form bolted onto it.
//
// The page needs no authentication of any kind. It is registered on the root
// router in main.go, deliberately NOT on the authenticated subrouter, so a
// visitor who has never signed in can reach it.
func (h *PageHandler) FeedbackForm(w http.ResponseWriter, r *http.Request) {
	notice := strings.TrimSpace(r.URL.Query().Get("notice"))

	data := map[string]interface{}{
		"Title":      "Feedback",
		"Categories": models.FeedbackCategories,
		// The time-trap stamp. Rendered here, per request, so a page left open
		// in a tab still submits a plausible value.
		"FormStarted": time.Now().Unix(),
	}

	// The notice is resolved from the server's own table by code. Nothing from
	// the query string is echoed onto the page, so a crafted link cannot put
	// text of its own into the site.
	if entry, ok := feedbackNotice[notice]; ok {
		data["NoticeMessage"] = entry.Message
		data["NoticeKind"] = entry.Kind
		data["Submitted"] = entry.Kind == "success"
		// A message of its own is only meaningful next to the form.
		data["FormVisible"] = entry.Kind != "success"
	} else {
		data["FormVisible"] = true
	}

	h.render(w, r, []string{"../frontend/templates/layout.html", "../frontend/templates/public/feedback.html"}, "layout", data)
}

// ---------------------------------------------------------------------------
// Admin API
// ---------------------------------------------------------------------------

// requireAdmin re-checks the caller's role inside the handler.
//
// Every route below is already wrapped in RequireRole("admin") in main.go, so
// this is a second check rather than the only one. It is here because the rule
// it enforces is the one the whole feature turns on -- only the main admin
// reads feedback, and admin staff explicitly do not -- and a future change to
// the route wiring should not be able to open a student's complaint about a
// teacher to every member of staff without something failing.
func requireAdmin(w http.ResponseWriter, r *http.Request, action string) bool {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can "+action+" feedback.")
		return false
	}
	return true
}

// feedbackIDParam reads and validates the {id} path variable.
func feedbackIDParam(r *http.Request) (int, bool) {
	raw := strings.TrimSpace(mux.Vars(r)["id"])
	if raw == "" {
		return 0, false
	}
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// AdminFeedbackDetail returns one submission as JSON, for the admin screen's
// detail modal.
func (h *FeedbackHandler) AdminFeedbackDetail(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r, "view") {
		return
	}
	id, ok := feedbackIDParam(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "A valid feedback ID is required.")
		return
	}

	item, err := h.service().Get(r.Context(), id)
	if errors.Is(err, services.ErrFeedbackNotFound) {
		writeJSONError(w, http.StatusNotFound, "That feedback could not be found.")
		return
	}
	if err != nil {
		log.Printf("feedback: failed to load feedback %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load that feedback.")
		return
	}

	writeJSON(w, http.StatusOK, feedbackDetailJSON(item))
}

// feedbackDetailJSON is the shape the detail modal reads. It carries display
// labels alongside the stored values so the browser never has to know that
// "website_issue" means "Website Issue" -- that mapping stays in Go, in
// models/feedback.go, where the form and the filters read it too.
func feedbackDetailJSON(item models.Feedback) map[string]interface{} {
	detail := map[string]interface{}{
		"id":             item.ID,
		"name":           "",
		"email":          "",
		"category":       item.Category,
		"category_label": models.FeedbackCategoryLabel(item.Category),
		"rating":         0,
		"message":        item.Message,
		"status":         item.Status,
		"status_label":   models.FeedbackStatusLabel(item.Status),
		"admin_notes":    "",
		"submitted_at":   item.CreatedAt.Format("Jan 2, 2006 3:04 PM"),
		"reviewed_at":    "",
		"reviewed_by":    "",
	}
	if item.Name != nil {
		detail["name"] = *item.Name
	}
	if item.Email != nil {
		detail["email"] = *item.Email
	}
	if item.Rating != nil {
		detail["rating"] = *item.Rating
	}
	if item.AdminNotes != nil {
		detail["admin_notes"] = *item.AdminNotes
	}
	if item.ReviewedAt != nil {
		detail["reviewed_at"] = item.ReviewedAt.Format("Jan 2, 2006 3:04 PM")
	}
	if item.ReviewedBy != nil {
		detail["reviewed_by"] = *item.ReviewedBy
	}
	return detail
}

// AdminFeedbackSetStatus changes a submission's review state.
//
// The status is taken from the body and validated against the fixed set in the
// service. It is never read from the route, and it is never trusted: a status
// the browser invents is refused rather than stored.
func (h *FeedbackHandler) AdminFeedbackSetStatus(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r, "manage") {
		return
	}
	id, ok := feedbackIDParam(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "A valid feedback ID is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, feedbackMaxBodyBytes)
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// The reviewer recorded against the change is the authenticated account's
	// own label, taken from the session -- not anything in the request. The
	// admin portal has exactly one admin account (admin_credentials.account_id
	// = 'admin'), and deriving the label from the verified role rather than
	// from the body is what stops a caller writing someone else's name into the
	// audit column.
	if err := h.service().UpdateStatus(r.Context(), id, payload.Status, "admin"); err != nil {
		var invalid *services.FeedbackValidationError
		switch {
		case errors.As(err, &invalid):
			writeJSONError(w, http.StatusBadRequest, invalid.Message)
		case errors.Is(err, services.ErrFeedbackNotFound):
			writeJSONError(w, http.StatusNotFound, "That feedback could not be found.")
		default:
			log.Printf("feedback: failed to update status of feedback %d: %v", id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update that feedback.")
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  payload.Status,
		"message": "Feedback marked as " + strings.ToLower(models.FeedbackStatusLabel(payload.Status)) + ".",
	})
}

// AdminFeedbackSetNotes replaces the office's internal note on a submission.
//
// These notes are internal and are never rendered on any public page. The
// endpoint is admin-only, and the field is not present in any response the
// public endpoint produces.
func (h *FeedbackHandler) AdminFeedbackSetNotes(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r, "manage") {
		return
	}
	id, ok := feedbackIDParam(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "A valid feedback ID is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, feedbackMaxBodyBytes)
	var payload struct {
		AdminNotes string `json:"admin_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.service().UpdateNotes(r.Context(), id, payload.AdminNotes); err != nil {
		var invalid *services.FeedbackValidationError
		switch {
		case errors.As(err, &invalid):
			writeJSONError(w, http.StatusBadRequest, invalid.Message)
		case errors.Is(err, services.ErrFeedbackNotFound):
			writeJSONError(w, http.StatusNotFound, "That feedback could not be found.")
		default:
			log.Printf("feedback: failed to update notes on feedback %d: %v", id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update that feedback.")
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Notes saved."})
}

// writeJSON is the small success-response helper used by the admin endpoints.
func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// ---------------------------------------------------------------------------
// The admin page
// ---------------------------------------------------------------------------

// feedbackAdminRow is one row of the admin table, already resolved for
// display.
//
// The template receives these instead of models.Feedback because the display
// decisions belong here, on the server, next to the data and behind Go's
// escaping: an anonymous submission arrives as the literal word "Anonymous"
// rather than as a null the template has to remember to handle, and the
// category and status arrive as their human labels rather than as slugs.
//
// Nothing here is user-supplied HTML. Go's html/template escapes every value
// interpolated into the page, so a submission whose message is a <script> tag
// is rendered as the visible text "<script>" and never executes. That is the
// guarantee this screen relies on, and it is why the message is never
// re-inserted into the DOM from a JSON response without the same escaping (see
// window.escapeHTML in the page's own script).
type feedbackAdminRow struct {
	ID            int
	Name          string
	Email         string
	IsAnonymous   bool
	Category      string
	CategoryLabel string
	Rating        int
	HasRating     bool
	Message       string
	Status        string
	StatusLabel   string
	StatusClass   string
	SubmittedAt   string
	ReviewedAt    string
	ReviewedBy    string
}

// feedbackAdminFilter is the filter form's own state, as the template needs to
// see it.
//
// It is a separate type from services.FeedbackFilter because the service's
// Rating is a *int -- the right shape for a SQL argument, where "no filter" and
// "filter on 1" must be distinguishable -- and a template cannot test a pointer
// for presence without arithmetic it should not be doing. Here the same idea is
// spelled out as a plain number plus a boolean, which is what the <select>
// needs to decide which option is selected.
type feedbackAdminFilter struct {
	Search      string
	Status      string
	Category    string
	RatingValue int
	HasRating   bool
}

// Filtered reports whether any filter is applied, so the empty table can say
// "nothing matches this filter" rather than "nothing has been received" --
// which are very different things to tell the office.
func (f feedbackAdminFilter) Filtered() bool {
	return f.Search != "" || f.Status != "" || f.Category != "" || f.HasRating
}

// feedbackAdminView is the page's whole data bag.
type feedbackAdminView struct {
	Rows       []feedbackAdminRow
	Categories []models.FeedbackOption
	Statuses   []models.FeedbackOption
	Summary    services.FeedbackSummary

	Filter   feedbackAdminFilter
	Filtered bool

	Total int
	Shown int

	// Paging. PageQuery is the current filter already serialised as a query
	// string WITHOUT the page parameter, so the pager links can append
	// "page=N" to it and keep every other choice intact.
	Page       int
	TotalPages int
	PrevPage   int
	NextPage   int
	PageQuery  string
}

// feedbackStatusClass maps a status to the badge style the dashboard already
// defines, so a state reads at a glance in the table.
func feedbackStatusClass(status string) string {
	switch status {
	case models.FeedbackStatusNew:
		return "badge-pending"
	case models.FeedbackStatusReviewed:
		return "badge-paid"
	case models.FeedbackStatusResolved:
		return "badge-paid"
	case models.FeedbackStatusArchived:
		return "badge-muted"
	default:
		return "badge-muted"
	}
}

// Feedback renders the admin feedback management screen.
//
// Filtering and search are done by the SERVER, from query parameters, rather
// than by filtering a fully-rendered table in the browser. Two reasons, and
// the second is the one that decided it: the query is indexed and paged, so it
// does not degrade as submissions accumulate the way a page holding every row
// does; and the results arrive through Go's template escaping rather than
// through string concatenation in a browser, which is what keeps a submission
// containing markup from being able to run as markup on this page.
func (h *PageHandler) AdminFeedback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	feedbackService := services.NewFeedbackService(h.DB)

	query := r.URL.Query()
	filter := services.FeedbackFilter{
		Status:   strings.TrimSpace(query.Get("status")),
		Category: strings.TrimSpace(query.Get("category")),
		Search:   strings.TrimSpace(query.Get("q")),
		Limit:    services.FeedbackDefaultLimit,
	}
	pageNumber := 1
	if raw := strings.TrimSpace(query.Get("page")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 1 {
			pageNumber = parsed
		}
	}
	filter.Offset = (pageNumber - 1) * services.FeedbackDefaultLimit

	// An unrecognised filter value is dropped rather than passed through. The
	// service already refuses to build a clause from one, but clearing it here
	// also keeps the form from rendering a selection that cannot exist.
	if filter.Status != "" && !models.IsValidFeedbackStatus(filter.Status) {
		filter.Status = ""
	}
	if filter.Category != "" && !models.IsValidFeedbackCategory(filter.Category) {
		filter.Category = ""
	}
	if raw := strings.TrimSpace(query.Get("rating")); raw != "" {
		if rating, err := strconv.Atoi(raw); err == nil && rating >= 1 && rating <= 5 {
			filter.Rating = &rating
		}
	}

	page, err := feedbackService.List(ctx, filter)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to load feedback", err)
		return
	}
	summary, err := feedbackService.Summary(ctx)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to summarise feedback", err)
		return
	}

	rows := make([]feedbackAdminRow, 0, len(page.Items))
	for _, item := range page.Items {
		row := feedbackAdminRow{
			ID:            item.ID,
			Email:         "—",
			Category:      item.Category,
			CategoryLabel: models.FeedbackCategoryLabel(item.Category),
			Message:       item.Message,
			Status:        item.Status,
			StatusLabel:   models.FeedbackStatusLabel(item.Status),
			StatusClass:   feedbackStatusClass(item.Status),
			SubmittedAt:   item.CreatedAt.Format("Jan 2, 2006 3:04 PM"),
			// Anonymous feedback is labelled, not left blank. An empty Name cell
			// reads as a rendering fault or as data that failed to load, which
			// is a worse thing to put in front of the office than the word that
			// says what it actually is.
			Name:        "Anonymous",
			IsAnonymous: true,
		}
		if item.Name != nil && strings.TrimSpace(*item.Name) != "" {
			row.Name = *item.Name
			row.IsAnonymous = false
		}
		if item.Email != nil && strings.TrimSpace(*item.Email) != "" {
			row.Email = *item.Email
		}
		if item.Rating != nil {
			row.Rating = *item.Rating
			row.HasRating = true
		}
		if item.ReviewedAt != nil {
			row.ReviewedAt = item.ReviewedAt.Format("Jan 2, 2006 3:04 PM")
		}
		if item.ReviewedBy != nil {
			row.ReviewedBy = *item.ReviewedBy
		}
		rows = append(rows, row)
	}

	// Paging state. TotalPages is derived from the FILTERED total, not from
	// the whole table, so "page 3 of 4" describes the set the admin is actually
	// looking at.
	totalPages := (page.Total + services.FeedbackDefaultLimit - 1) / services.FeedbackDefaultLimit
	if totalPages < 1 {
		totalPages = 1
	}

	viewFilter := feedbackAdminFilter{
		Search:   filter.Search,
		Status:   filter.Status,
		Category: filter.Category,
	}
	if filter.Rating != nil {
		viewFilter.RatingValue = *filter.Rating
		viewFilter.HasRating = true
	}

	// The filter, serialised for the pager links. Built with url.Values so the
	// search text is percent-encoded rather than pasted into a query string
	// where a "&" in someone's feedback search would silently become another
	// parameter.
	pageQuery := url.Values{}
	if viewFilter.Search != "" {
		pageQuery.Set("q", viewFilter.Search)
	}
	if viewFilter.Status != "" {
		pageQuery.Set("status", viewFilter.Status)
	}
	if viewFilter.Category != "" {
		pageQuery.Set("category", viewFilter.Category)
	}
	if viewFilter.HasRating {
		pageQuery.Set("rating", strconv.Itoa(viewFilter.RatingValue))
	}
	encodedQuery := pageQuery.Encode()
	if encodedQuery != "" {
		encodedQuery += "&"
	}

	h.render(w, r,
		[]string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/feedback.html"},
		"dashboard-layout",
		map[string]interface{}{
			"Title": "Visitor Feedback",
			"Role":  "admin",
			"View": feedbackAdminView{
				Rows:       rows,
				Categories: models.FeedbackCategories,
				Statuses:   models.FeedbackStatuses,
				Summary:    summary,
				Filter:     viewFilter,
				Filtered:   viewFilter.Filtered(),
				Total:      page.Total,
				Shown:      len(rows),
				Page:       pageNumber,
				TotalPages: totalPages,
				PrevPage:   pageNumber - 1,
				NextPage:   pageNumber + 1,
				PageQuery:  encodedQuery,
			},
		})
}
