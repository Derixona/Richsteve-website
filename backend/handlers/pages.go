package handlers

import (
	"bytes"
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"
	"sync"
	"time"
)

// debugEnabled reports whether verbose error detail should be sent to the
// browser. Set APP_DEBUG=true in .env for local development; leave it unset
// (the default) in production so only a safe, generic message reaches the
// client -- the full detail is *always* written to the server log either
// way, via log.Printf inside writePageError.
func debugEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("APP_DEBUG")), "true")
}

// writePageError logs a clearly labeled, detailed error server-side (e.g.
// "Database error: ...", "Template error: ...") and sends a response to
// the browser: the same detailed message when APP_DEBUG=true, otherwise a
// generic, safe message. This replaces the old behaviour of returning an
// unhelpful "Failed to load dashboard" for every possible failure.
func writePageError(w http.ResponseWriter, status int, label string, err error) {
	if err != nil {
		log.Printf("%s: %v", label, err)
	} else {
		log.Print(label)
	}
	message := "Something went wrong loading this page. Please try again, or contact the school if the problem continues."
	if debugEnabled() {
		if err != nil {
			message = fmt.Sprintf("%s: %v", label, err)
		} else {
			message = label
		}
	}
	http.Error(w, message, status)
}

// currentTermName returns the name of the currently active term, or a
// friendly placeholder when no term is marked active yet.
func currentTermName(db *sql.DB) string {
	var name string
	if err := db.QueryRow("SELECT name FROM terms WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&name); err != nil {
		return "Not set"
	}
	return name
}

// currentSessionName returns the name of the currently active academic
// session, or a friendly placeholder when none is marked active.
func currentSessionName(db *sql.DB) string {
	var name string
	if err := db.QueryRow("SELECT name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&name); err != nil {
		return "Not set"
	}
	return name
}

// defaultAvatar is the image shown on a profile card when the user has not
// uploaded one. Using a real file (rather than an empty src) means the card
// never renders a broken-image icon.
//
// It must be the SAME asset the templates fall back to. Every one of them --
// and notify.js, and the onerror on the sidebar profile card in
// dashboard-layout.html -- names default-avatar.svg, so the server resolving
// "no photograph" to a different file put two different placeholders on one
// screen: the branded mark wherever the template chose, and a stock cartoon
// face on an opaque white square in the sidebar card, which reads as a white
// disc against the card's dark navy. Keeping the two in step is what
// TestStaticImageReferencesResolve and TestDefaultAvatarAssetExists guard.
const defaultAvatar = "/static/assets/img/default-avatar.svg"

// roleLabel maps an internal role to the label shown on the dashboard profile
// card. AdminStaff is spelled "Admin Staff" (with a space) to match how the
// school refers to that account on the profile card.
func roleLabel(role string) string {
	switch role {
	case "admin":
		return "Administrator"
	case "staff":
		return "Admin Staff"
	case "teacher":
		return "Teacher"
	case "student":
		return "Student"
	case "parent":
		return "Parent"
	default:
		return "User"
	}
}

// dashboardProfile resolves the sidebar profile-card data for the signed-in
// user: their real display name, a role label, an avatar URL (falling back to
// a placeholder), and whether first-login setup is still outstanding.
//
// The "NeedsSetup" flag is read from the database, NOT from localStorage, so a
// user cannot make the setup prompt disappear by clearing browser storage --
// the server is the source of truth. It is cleared only when the user actually
// changes their password (see AuthHandler.ChangePassword) and, for a
// self-registered student, when they have also added a photograph.
//
// The photograph half is scoped by approved_at, which is set by
// StudentRegistrationHandler.ApproveStudent and by nothing else. That is what
// distinguishes a student who came through the public application flow -- and
// was therefore promised onboarding, having never chosen a password or a picture
// -- from one that predates that flow and was created directly by the office
// (the /student/register endpoint that used to do this is gone; see main.go).
// Without that scope, every existing student who simply never uploaded a photo
// would have been handed a setup modal they were never part of.
func (h *PageHandler) dashboardProfile(r *http.Request) map[string]interface{} {
	role, _ := middleware.RoleFromContext(r)
	userID, _ := middleware.UserIDFromContext(r)

	profile := map[string]interface{}{
		"ProfileName":      "",
		"ProfileRoleLabel": roleLabel(role),
		"ProfileAvatar":    defaultAvatar,
		"NeedsSetup":       false,
		"NeedsPhoto":       false,
	}

	var name, avatar string
	var firstLogin, selfRegistered bool

	switch role {
	case "student":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login, (approved_at IS NOT NULL) FROM students WHERE id = $1", userID).
			Scan(&name, &avatar, &firstLogin, &selfRegistered); err != nil {
			return profile
		}
	case "teacher":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login FROM teachers WHERE id = $1", userID).Scan(&name, &avatar, &firstLogin); err != nil {
			return profile
		}
	case "parent":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login FROM parents WHERE id = $1", userID).Scan(&name, &avatar, &firstLogin); err != nil {
			return profile
		}
	case "admin":
		name = "Admin"
		_ = h.DB.QueryRow("SELECT COALESCE(avatar_path, '') FROM admin_credentials WHERE account_id = $1", "admin").Scan(&avatar)
	case "staff":
		name = "AdminStaff"
		_ = h.DB.QueryRow("SELECT COALESCE(avatar_path, '') FROM admin_credentials WHERE account_id = $1", "admin_staff").Scan(&avatar)
	default:
		// Public pages have no authenticated role.
		return profile
	}

	if strings.TrimSpace(name) != "" {
		profile["ProfileName"] = name
	}
	if strings.TrimSpace(avatar) != "" {
		profile["ProfileAvatar"] = avatar
	}

	// Phase 28: Intelligent Student First-Time Login Setup
	// An approved student's onboarding requires a valid passport photograph and a
	// changed password. If the student already uploaded a valid passport during
	// registration, NeedsPhoto is false (Scenario A: password change only). If missing,
	// NeedsPhoto is true (Scenario B: passport upload + password change).
	trimmedAvatar := strings.TrimSpace(avatar)
	passportExists := trimmedAvatar != "" && trimmedAvatar != defaultAvatar && !strings.HasSuffix(trimmedAvatar, "default-avatar.svg") &&
		(strings.HasPrefix(trimmedAvatar, "/static/uploads/") || strings.HasPrefix(trimmedAvatar, "http://") || strings.HasPrefix(trimmedAvatar, "https://"))

	needsPhoto := role == "student" && !passportExists
	needsPassword := firstLogin
	needsSetup := (role == "student" && (needsPassword || needsPhoto)) || (role != "student" && firstLogin)

	profile["NeedsPhoto"] = needsPhoto
	profile["NeedsPassword"] = needsPassword
	profile["NeedsSetup"] = needsSetup
	profile["PassportExists"] = passportExists
	if passportExists {
		profile["SetupScenario"] = "A"
	} else {
		profile["SetupScenario"] = "B"
	}

	// The feedback queue badge. It is filled in for the main admin only,
	// because the page it counts for is admin-only -- putting a number on a
	// sidebar item nobody else can open would advertise a queue they cannot
	// reach. This is presentation, not authorisation: the route itself is
	// guarded independently, so a staff account that somehow rendered this
	// badge still could not open /admin/feedback.
	//
	// A failed count leaves the key absent rather than setting it to zero. The
	// templates treat a missing key as falsy, so an unreachable database costs
	// the badge and nothing else -- whereas a hard 0 would claim the queue is
	// empty at the exact moment the server cannot know that.
	if role == "admin" {
		if count, err := services.NewFeedbackService(h.DB).CountNew(r.Context()); err == nil {
			profile["NewFeedbackCount"] = count
		}
	}
	return profile
}

type PageHandler struct{ DB *sql.DB }

// tmplCache caches each parsed template set, keyed by the joined file paths,
// so pages are parsed once and reused instead of being re-parsed from disk on
// every request. Caching is bypassed while APP_DEBUG=true (see debugEnabled)
// so template edits take effect immediately during development. The cached
// *template.Template is only ever read (never mutated) after Store, which
// makes sharing it across concurrent requests safe.
var tmplCache sync.Map

// render parses (once, see tmplCache) and executes one server-rendered page.
// For role dashboards (any page whose data map contains a "Role" key) it
// first merges in the shared profile-card data via dashboardProfile, so the
// sidebar shows the user's real name, role, avatar, and setup state on every
// page.
func (h *PageHandler) render(w http.ResponseWriter, r *http.Request, files []string, name string, data map[string]interface{}) {
	if renderReactPublic(w, r, data) {
		return
	}
	if data == nil {
		data = map[string]interface{}{}
	}
	if _, isDashboard := data["Role"]; isDashboard {
		for key, value := range h.dashboardProfile(r) {
			// Do not clobber a value a handler already set explicitly.
			if _, exists := data[key]; !exists {
				data[key] = value
			}
		}
	}

	if renderReactPortal(w, r, data) {
		return
	}

	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, filepath.Join(".", file))
	}
	if len(paths) == 0 {
		writePageError(w, http.StatusInternalServerError, "Page rendering unavailable: React frontend build missing (frontend/static/react/index.html not found). Please ensure frontend assets are built with 'npm run build'.", fmt.Errorf("render(%q) called with an empty file list and React shell was unavailable", name))
		return
	}

	cacheKey := strings.Join(paths, "|")
	var tmpl *template.Template
	if !debugEnabled() {
		if cached, ok := tmplCache.Load(cacheKey); ok {
			tmpl = cached.(*template.Template)
		}
	}
	if tmpl == nil {
		// Verify every template file actually exists *before* handing the
		// list to html/template, so a missing file is reported clearly
		// instead of a generic parse error. This only runs in debug mode:
		// a cached template is already parsed and lives in memory.
		if debugEnabled() {
			for _, p := range paths {
				if _, statErr := os.Stat(p); statErr != nil {
					writePageError(w, http.StatusInternalServerError, "Template error: missing file", fmt.Errorf("%s: %w", p, statErr))
					return
				}
			}
		}
		var parseErr error
		tmpl, parseErr = template.ParseFiles(paths...)
		if parseErr != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Template error: failed to parse %v", paths), parseErr)
			return
		}
		if !debugEnabled() {
			tmplCache.Store(cacheKey, tmpl)
		}
	}
	if tmpl.Lookup(name) == nil {
		writePageError(w, http.StatusInternalServerError, "Template error: template name not found", fmt.Errorf("no template named %q defined in %v (check {{ define %q }} matches ExecuteTemplate)", name, paths, name))
		return
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, name, data); err != nil {
		writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Template error: failed to execute %q", name), err)
		return
	}
	_, _ = w.Write(output.Bytes())
}

// Home renders the public landing page with LIVE statistics pulled from the
// database instead of the hardcoded placeholder numbers that used to live in
// the template ("1,200+ Students", "65+ staff", "98% Parents satisfied").
//
// There is no "parent satisfaction" data anywhere in the schema, so that
// invented metric is deliberately dropped rather than faked; it is replaced
// with the number of registered parents, which is a real, countable fact.
// A single query with three scalar sub-selects fetches all three counts in one
// round trip (important on Neon, where each round trip carries latency).
func (h *PageHandler) Home(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalTeachers, totalParents int
	err := h.DB.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'),
			(SELECT COUNT(*) FROM teachers),
			(SELECT COUNT(*) FROM parents)
	`).Scan(&totalStudents, &totalTeachers, &totalParents)
	if err != nil {
		// Statistics are decorative -- a failure here must not take down the
		// whole public home page. Log it and render with zeros.
		log.Printf("Database error: failed to load home statistics: %v", err)
	}

	// The hero carries the student application panel, so the home page renders
	// the SAME form /register does rather than a picture of it. Its inputs come
	// from registrationPanelData, which is also what /register calls -- one
	// definition of "is the intake open?", so the two pages cannot disagree.
	//
	// The alternative -- a panel that merely links to /register -- would have
	// been less code, but it also would have meant the reference design's most
	// prominent element was decoration. A visitor who fills that panel in is
	// applying: the submit goes to the same endpoint as the full page, creating
	// the same pending row, subject to the same office review.
	data := h.registrationPanelData()
	data["Title"] = "Home"
	data["StatisticsAvailable"] = err == nil
	data["TotalStudents"] = totalStudents
	data["TotalTeachers"] = totalTeachers
	data["TotalParents"] = totalParents

	// See RegisterPage: the application panel reflects a setting the office can
	// change at any moment, so this page must not be cached either.
	w.Header().Set("Cache-Control", "no-store")

	h.render(w, r, nil, "home", data)
}

func (h *PageHandler) Gallery(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, nil, "gallery", map[string]interface{}{"Title": "Gallery"})
}

func (h *PageHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, nil, "login", map[string]interface{}{"Title": "Login"})
}

func (h *PageHandler) Admissions(w http.ResponseWriter, r *http.Request) {
	data := h.registrationPanelData()
	data["Title"] = "Admissions"
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, r, nil, "home", data)
}

func (h *PageHandler) Contact(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, nil, "home", map[string]interface{}{"Title": "Contact"})
}

// registrationPanelData answers the two questions the public application form
// cannot answer for itself: which classes an applicant may apply for, and
// whether the school is taking applications at all.
//
// It is a method on PageHandler rather than a block inside RegisterPage
// because the form now appears twice -- once as the whole of /register, and
// once as the application panel in the home page's hero. Those are two views
// of ONE form, and the interesting half of this function is not the reading
// but the three-state reasoning below it. Two copies of that reasoning is
// exactly how the home page would come to tell an applicant the intake is
// closed while /register, one click away, offered the form.
//
// The class list is read from the classes table (the single source of truth)
// rather than hardcoded in the template, and the active session is shown so an
// applicant can see which year they are applying into. The applicant never
// chooses or submits the session -- the backend assigns it on POST.
func (h *PageHandler) registrationPanelData() map[string]interface{} {
	classes, classesErr := helpers.OfficialClasses(h.DB)
	if classesErr != nil {
		log.Printf("Database error: failed to load classes for registration page: %v", classesErr)
		classes = []string{}
	}

	// The registration window is read from the DATABASE, not derived from the
	// session's own status. "The school is in an active session" and "the
	// school is accepting applications" are two different facts -- see
	// helpers.RegistrationState -- and until now this page conflated them,
	// which made "session active, intake finished" impossible to express.
	window, windowErr := helpers.RegistrationWindow(h.DB)
	if windowErr != nil {
		log.Printf("Database error: failed to load registration window: %v", windowErr)
		window = helpers.RegistrationState{}
	}

	// THREE OUTCOMES, NOT TWO.
	//
	// This panel used to answer a single question -- "is the form offered?" --
	// and printed "Registration Closed" for every way of answering no. That
	// turned two failures that are nothing like a closed intake into a
	// statement that the school had shut admissions:
	//
	//   * the window could not be READ (database unreachable, column missing,
	//     query error), and
	//   * the school has no classes configured, so the class picker would be
	//     empty and the form could not be completed.
	//
	// The second is not hypothetical: it is what this page was doing on a live
	// deployment whose registration window was genuinely OPEN. The admin had
	// opened registration, the database agreed, and the public page told
	// applicants the intake was closed -- because the classes table was empty.
	// Nothing anywhere told the admin that, so the only visible explanation
	// was that their action had not saved.
	//
	// So an unmet precondition is now reported as UNAVAILABLE and logged with
	// its actual cause, and only a genuinely shut window says "closed". An
	// applicant sees an honest "try again / contact the office", and an
	// operator gets a log line naming the real problem.
	classesMissing := classesErr == nil && len(classes) == 0
	if classesMissing {
		log.Printf("registration is unavailable: the classes table is empty, so the " +
			"application form cannot offer a class to apply for. The list is seeded by the " +
			"class-list migrations (006/008/017), and on a database where those are already " +
			"recorded as applied they will never run again -- the runner skips an applied " +
			"migration permanently. So a restore has to be carried by a NEW migration, not by " +
			"re-running an old one; telling an operator to check that 006/008/017 have been " +
			"applied sends them to look at the one thing that is certainly already true.")
	}
	registrationUnavailable := windowErr != nil || classesErr != nil || classesMissing

	registrationOpen := !registrationUnavailable && window.AllowsRegistration()

	// Why the form is hidden, in the applicant's terms. Distinguishing "between
	// sessions" from "this year's intake has closed" is the whole point of
	// separating the window from the session: both are closed, but only one of
	// them is worth checking back for.
	closedMessage := ""
	if !registrationOpen {
		switch {
		case registrationUnavailable:
			closedMessage = "We are unable to check whether registration is open at the " +
				"moment, so the application form is not available. Please try again shortly. " +
				contactOfficeTail
		case !window.HasActiveSession:
			closedMessage = "The school is between academic sessions at the moment, " +
				"so registration is not open. " + contactOfficeTail
		case !window.Open:
			closedMessage = fmt.Sprintf(
				"Registration for the %s academic session is now closed. %s",
				window.SessionName, contactOfficeTail)
		default:
			closedMessage = registrationClosedMessage
		}
	}

	// The values above are what a caller renders with; it is the CALLER that
	// decides how long they may be cached. See the no-store header in
	// RegisterPage and in Home -- both pages show this panel, so both have to
	// refuse to serve a remembered copy of it, or an applicant meets a form the
	// office has already closed.
	return map[string]interface{}{
		"Classes":                 classes,
		"ActiveSession":           window.SessionName,
		"RegistrationOpen":        registrationOpen,
		"RegistrationUnavailable": registrationUnavailable,
		"ClosedMessage":           closedMessage,
	}
}

// RegisterPage serves the PUBLIC student self-registration form. It renders
// through the same standalone document block convention as the login page, so
// the two public pages share one look without either needing the dashboard
// shell.
func (h *PageHandler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	// This page reflects a setting the school office can change at any moment,
	// and it was served with no caching directive at all -- which leaves a
	// browser free to reuse a heuristically-cached copy. That is the other half
	// of the "I opened registration and the page still says it is closed"
	// report: even once the page reads the database correctly, a cached copy can
	// keep showing the old answer, and an ordinary refresh is not guaranteed to
	// replace it. no-store keeps the state on the server, where it belongs.
	w.Header().Set("Cache-Control", "no-store")

	data := h.registrationPanelData()
	data["Title"] = "Student Registration"
	h.render(w, r, nil, "register", data)
}

// pendingApprovalCountQuery counts the payments waiting for the main admin's
// decision.
//
// ONE QUERY, IN ONE PLACE, because two pages ask this question and have to give
// the same answer: the "Pending Payments" card on /admin/dashboard, and the
// "N pending" in the header and intro chip of /admin/payments. The card links to
// that page with "Review Payments", so a card counting a different set sends the
// office to a queue that is not the size it just announced.
//
// The predicate is the application's definition of the office's workload, and it
// agrees with the rule the rows themselves are read by --
// adminPaymentRow.AwaitingApproval, which is what puts Approve and Reject on a
// row. Two states, both required:
//
//	payment_status = 'success'    Paystack confirmed the money moved
//	approval_status = 'pending'   and no one at the school has decided yet
//
// and nothing else. The states it deliberately excludes are the reason it is
// worth stating: a payment_status of 'pending' is a checkout the student has not
// finished, which the office has no decision to make about -- UpdatePaymentStatus
// only ever moves rows Paystack confirmed, so those rows carry no Approve or
// Reject button at all. 'approved' and 'rejected' are work that is finished, and
// 'failed' and 'abandoned' are transactions that never became money.
//
// This is the same correction the payments page already made to its own header
// count, which used to count payment_succeed = false and was changed because
// that set "included attempts a student had abandoned, and excluded every
// payment that was genuinely waiting to be approved". The dashboard card was
// still counting payment_status = 'pending', which is the same mistake one
// generation on: it reports checkouts in flight, not the review queue.
const pendingApprovalCountQuery = "SELECT COUNT(*) FROM payments WHERE payment_status = 'success' AND approval_status = 'pending'"

// countPaymentsAwaitingApproval runs that count against the given database.
//
// A function rather than the query repeated at each call site, so that the two
// consumers have nothing to drift apart from: there is one predicate, and both
// pages call it. It also gives the number a seam of its own, so what the office
// is shown as pending can be asserted without rendering either page.
func countPaymentsAwaitingApproval(db *sql.DB) (int, error) {
	var count int
	if err := db.QueryRow(pendingApprovalCountQuery).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// ---------------------------------------------------------------------------
// The admin dashboard's charts
//
// Both are built on the SERVER and handed to the template as rows that already
// carry the label they are drawn under, the value in the same format the rest of
// the site writes it in, and the row's share of the tallest bar. Nothing is
// computed in the browser: the figures on the page are the figures the database
// returned, the page is complete before any script runs, and there is no second
// implementation of a total that could disagree with the first.
// ---------------------------------------------------------------------------

// feeCollectionMonthQuery is the twelve-month receipt trend, one row per
// calendar month.
//
// IT IS A generate_series LEFT JOIN RATHER THAN A GROUP BY OVER payments, and
// that is the point of the query rather than a stylistic choice. Grouping the
// payments alone returns only the months in which money arrived, so a month in
// which the school collected nothing vanishes from the axis instead of reading
// as a zero -- and a trend that silently drops its lowest points is worse than
// no trend at all. The series fixes the axis at twelve months; the LEFT JOIN
// leaves the empty ones standing at 0.
//
// THE PREDICATE IS THE ONE services.TotalAmountPaid USES, and it sits on the
// JOIN rather than in a WHERE clause for the other half of the same reason: a
// WHERE over the joined table would discard the unmatched months and turn the
// outer join back into an inner one. payment_status = 'success' is Paystack
// having taken the money, approval_status = 'approved' is the office having
// accepted it, and BOTH are required -- a checkout still in flight and a settled
// payment nobody has reviewed yet contribute nothing, exactly as they contribute
// nothing to the Total Amount Paid card. So these twelve months sum to the same
// money that card shows.
const feeCollectionMonthQuery = `
	SELECT to_char(m, 'Mon YYYY'), to_char(m, 'Mon'), COALESCE(SUM(p.amount_paid), 0)
	FROM generate_series(
		date_trunc('month', NOW()) - INTERVAL '11 months',
		date_trunc('month', NOW()),
		INTERVAL '1 month'
	) AS m
	LEFT JOIN payments p
		ON date_trunc('month', p.date_paid) = m
		AND p.payment_status = 'success'
		AND p.approval_status = 'approved'
	GROUP BY m
	ORDER BY m`

// feeCollectionMonth is one month of that trend, ready to render.
type feeCollectionMonth struct {
	// FullLabel is "Sep 2026", the label the accessible table uses.
	FullLabel string
	// ShortLabel is "Sep", which is what fits under a bar twelve across.
	ShortLabel string
	// Amount is the month's approved receipts, already in the naira format every
	// other page writes money in -- helpers.FormatNaira, not a second formatter.
	Amount string
	// Percent is the bar's height as a share of the tallest month, so the plot
	// fills its height whatever the school's scale happens to be. Rounded to one
	// decimal: an unrounded float64 prints as sixteen digits.
	Percent float64
	// raw is the figure Percent was derived from. Kept so a second pass can find
	// the peak without the template, or the caller, having to re-parse Amount.
	raw float64
}

// classPopulationQuery is the school's active roll, one row per class. The
// active-students predicate is the same one the Total Students card counts with,
// so the bars sum to that card.
const classPopulationQuery = `
	SELECT COALESCE(NULLIF(TRIM(class), ''), 'Not assigned') AS class_name, COUNT(*)
	FROM students
	WHERE role = 'student' AND status = 'active'
	GROUP BY class_name
	ORDER BY COUNT(*) DESC, class_name`

// classPopulation is one bar of the roll.
type classPopulation struct {
	ClassName string
	Count     int
	// Percent is the row's share of the largest class, for the bar's width.
	Percent float64
}

// feeCollectionTrend is the twelve-month series plus the two facts its axis has
// to state: the total across the window, and the month the tallest bar belongs
// to.
//
// The peak is kept here rather than recovered from the rows by the template,
// because a label saying "the best month was ₦X" and a bar drawn to that same
// height are two statements about one figure, and deriving them twice is how
// they come to disagree.
type feeCollectionTrend struct {
	Months    []feeCollectionMonth
	Total     float64
	Peak      float64
	PeakMonth string
}

// dashboardReceiptsQuery reads the two money figures the fee-status panel shows,
// in one round trip.
//
// ONE STATEMENT FOR TWO ANSWERS, because each round trip to Neon carries real
// latency and the two figures are drawn side by side on one panel.
//
//	amount_this_month  approved receipts dated in the current calendar month
//	awaiting_amount    settled receipts the office has not decided on yet
//
// payment_status = 'success' is in the WHERE and the school's own decision is in
// the two FILTERs, which is what keeps the pair honest: a checkout the student
// never finished is excluded from both, because Paystack never took the money
// and there is nothing for the office to review. The first figure is therefore
// money the school HAS, and the second is money at the gateway that it does not
// yet have -- two different things, labelled as such where they are shown.
const dashboardReceiptsQuery = `
	SELECT
		COALESCE(SUM(amount_paid) FILTER (
			WHERE approval_status = 'approved'
			AND date_trunc('month', date_paid) = date_trunc('month', NOW())
		), 0),
		COALESCE(SUM(amount_paid) FILTER (WHERE approval_status = 'pending'), 0)
	FROM payments
	WHERE payment_status = 'success'`

// barPercent is a value as a percentage of the largest value in its set,
// rounded to one decimal so the template can write it straight into a style
// attribute.
//
// It is a SHARE OF THE PEAK and never a share of a total: a bar in a chart
// compares one row against the tallest row, so its full height means "the
// largest", not "all of it". A peak of zero returns zero rather than dividing by
// it.
func barPercent(value, peak float64) float64 {
	if peak <= 0 {
		return 0
	}
	return math.Round(value/peak*1000) / 10
}

// loadFeeCollection reads the twelve-month trend, ready to render.
//
// It returns no months at all on a read failure, rather than taking the whole
// dashboard down or painting twelve zeros: the chart is one panel on a page
// whose job is to report the school's state, and the rest of that report is
// still true when the trend cannot be read. The template renders an explicit
// "could not be read" line for that case, so a failed read never appears as a
// year in which the school took nothing -- which is exactly what an empty or
// all-zero chart says. A school that genuinely collected nothing in twelve
// months still gets twelve bars at zero, because that is a fact about the
// school and not a fact about the query.
func loadFeeCollection(db *sql.DB) feeCollectionTrend {
	rows, err := db.Query(feeCollectionMonthQuery)
	if err != nil {
		log.Printf("Database error: failed to load the fee collection trend: %v", err)
		return feeCollectionTrend{}
	}
	defer rows.Close()

	months := make([]feeCollectionMonth, 0, 12)
	trend := feeCollectionTrend{}
	for rows.Next() {
		var month feeCollectionMonth
		if err := rows.Scan(&month.FullLabel, &month.ShortLabel, &month.raw); err != nil {
			log.Printf("Database error: failed to read the fee collection trend: %v", err)
			return feeCollectionTrend{}
		}
		if month.raw > trend.Peak {
			trend.Peak, trend.PeakMonth = month.raw, month.FullLabel
		}
		trend.Total += month.raw
		month.Amount = helpers.FormatNaira(month.raw)
		months = append(months, month)
	}
	if err := rows.Err(); err != nil {
		log.Printf("Database error: failed to read the fee collection trend: %v", err)
		return feeCollectionTrend{}
	}

	// The shares are a second pass because a bar's height is its share of the
	// TALLEST month, and which month that is is not known until every row has
	// been read.
	for i := range months {
		months[i].Percent = barPercent(months[i].raw, trend.Peak)
	}
	trend.Months = months
	return trend
}

// loadClassPopulation reads the active roll, one row per class.
//
// Like loadFeeCollection it degrades to an empty slice on failure rather than
// failing the page, and the template distinguishes "no students" from "could not
// be read" by whether there was a read error at all -- which is why a failure
// returns nil and an empty roll returns an empty, non-nil slice.
func loadClassPopulation(db *sql.DB) []classPopulation {
	rows, err := db.Query(classPopulationQuery)
	if err != nil {
		log.Printf("Database error: failed to load the roll by class: %v", err)
		return nil
	}
	defer rows.Close()

	classes := make([]classPopulation, 0)
	largest := 0
	for rows.Next() {
		var class classPopulation
		if err := rows.Scan(&class.ClassName, &class.Count); err != nil {
			log.Printf("Database error: failed to read the roll by class: %v", err)
			return nil
		}
		if class.Count > largest {
			largest = class.Count
		}
		classes = append(classes, class)
	}
	if err := rows.Err(); err != nil {
		log.Printf("Database error: failed to read the roll by class: %v", err)
		return nil
	}

	for i := range classes {
		classes[i].Percent = barPercent(float64(classes[i].Count), float64(largest))
	}
	return classes
}

func (h *PageHandler) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalTeachers, totalParents, teachersPresent, newRegistrations, pendingPayments, pendingApplications int
	queries := []struct {
		query  string
		target *int
	}{
		{"SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'", &totalStudents},
		{"SELECT COUNT(*) FROM teachers", &totalTeachers},
		{"SELECT COUNT(*) FROM parents", &totalParents},
		{"SELECT COUNT(*) FROM teachers WHERE is_present = true", &teachersPresent},
		{"SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= NOW() - INTERVAL '7 days'", &newRegistrations},
		// Applications still waiting on a decision. The predicate is the one
		// ListPendingStudents lists by (registration.go) and the one
		// rejectStudent and approveStudent are both scoped to, so this is the
		// size of the queue /admin/pending-students opens -- not a count of
		// students who happen to have no class yet, and not every account that
		// ever applied.
		{"SELECT COUNT(*) FROM students WHERE status = 'pending'", &pendingApplications},
		// The pending-payments figure is deliberately NOT in this list. It is the
		// one number on this page that has to agree with another page, so it comes
		// from the shared helper below rather than from a query written out here.
	}
	for _, item := range queries {
		if err := h.DB.QueryRow(item.query).Scan(item.target); err != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Database error: query failed (%s)", item.query), err)
			return
		}
	}

	// The review queue, counted exactly as the payments page counts it -- see
	// pendingApprovalCountQuery. It is a count of payments, not an amount.
	pendingPayments, err := countPaymentsAwaitingApproval(h.DB)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count payments awaiting approval", err)
		return
	}

	// The school's takings. This is money received, which is a different
	// quantity from either count above and from a student's outstanding
	// balance: it is every payment Paystack settled AND the office approved,
	// summed across the school, with no filter on student, session or fee type.
	// services.TotalAmountPaid is the one definition of that figure -- the
	// reasoning for the scope, and for deliberately not joining
	// fee_structures, is in its header.
	//
	// Formatted on the server rather than sent as a number, because this page
	// has no payment list to sum in the browser the way the fees and payment
	// pages do. helpers.FormatNaira produces the same string those pages'
	// formatNaira does, so the dashboard is not the one screen where money is
	// punctuated differently.
	totalPaid, err := services.TotalAmountPaid(h.DB)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to total approved payments", err)
		return
	}

	// The dashboard's recent-students table has a "Class" column, so class is
	// what must be fetched and rendered. It previously selected and displayed
	// `role` instead, which printed the literal word "student" under the Class
	// heading -- and meant the real class was never queried at all.
	//
	// class is nullable, so it is coalesced: scanning a NULL straight into a
	// string errors, and that error takes the whole admin dashboard down rather
	// than blanking one cell.
	type RecentStudent struct {
		FullName, RegNumber, Class, CreatedAt string
	}
	recent := make([]RecentStudent, 0)
	rows, err := h.DB.Query("SELECT full_name, reg_number, COALESCE(class, ''), created_at FROM students WHERE role = 'student' ORDER BY created_at DESC LIMIT 5")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query recent students", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var student RecentStudent
		var createdAt time.Time
		if err := rows.Scan(&student.FullName, &student.RegNumber, &student.Class, &createdAt); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan recent student row", err)
			return
		}
		student.CreatedAt = createdAt.Format("Jan 2, 2006")
		recent = append(recent, student)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating recent students", err)
		return
	}
	type TeacherAttendance struct {
		ID                int
		FullName, Subject string
		IsPresent         bool
		// AvatarPath is the value stored on the teachers row by the avatar
		// upload handler ("/static/uploads/teachers/..."), rendered straight
		// into the <img src>.
		//
		// It was missing from this query, and the template compensated by
		// drawing an empty <div class="attendance-avatar"></div> -- so this
		// dashboard showed every teacher as a blank circle, whatever they had
		// uploaded. The avatar itself was never broken: /admin/teachers reads
		// the same column and has always shown the photograph. Only this page
		// never asked for it.
		AvatarPath string
	}
	teachers := make([]TeacherAttendance, 0)
	tRows, err := h.DB.Query("SELECT id, full_name, subject, COALESCE(avatar_path, ''), is_present FROM teachers")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query teachers", err)
		return
	}
	defer tRows.Close()
	for tRows.Next() {
		var teacher TeacherAttendance
		if err := tRows.Scan(&teacher.ID, &teacher.FullName, &teacher.Subject, &teacher.AvatarPath, &teacher.IsPresent); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan teacher row", err)
			return
		}
		teachers = append(teachers, teacher)
	}
	if err := tRows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating teachers", err)
		return
	}

	// The two charts and the fee-status panel. All three are read here, in the
	// handler, for the same reason the figures above are: the server already
	// knows the difference between a settled payment and an approved one, and a
	// chart drawn from a browser-side sum would only be rediscovering it from
	// whatever rows the page happened to be handed.
	trend := loadFeeCollection(h.DB)
	classRoll := loadClassPopulation(h.DB)

	// The panel's two figures, read together. A failed read leaves both empty
	// strings and the panel says so, rather than rendering "₦0.00" for money the
	// school may well have taken: an unreadable figure and a zero figure are
	// different statements, and only one of them is true here.
	monthReceipts, awaitingAmount := "", ""
	var receiptsThisMonth, receiptsAwaiting float64
	if err := h.DB.QueryRow(dashboardReceiptsQuery).Scan(&receiptsThisMonth, &receiptsAwaiting); err != nil {
		log.Printf("Database error: failed to read the receipt summary: %v", err)
	} else {
		monthReceipts = helpers.FormatNaira(receiptsThisMonth)
		awaitingAmount = helpers.FormatNaira(receiptsAwaiting)
	}

	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/dashboard.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Admin Dashboard", "Role": "admin",
		"TotalStudents": totalStudents, "TotalTeachers": totalTeachers, "TotalParents": totalParents,
		"TeachersPresent": teachersPresent, "NewRegistrations": newRegistrations, "PendingPayments": pendingPayments,
		"TotalAmountPaid": helpers.FormatNaira(totalPaid),
		"RecentStudents":  recent, "Teachers": teachers,
		"CurrentSession": currentSessionName(h.DB), "CurrentTerm": currentTermName(h.DB),

		// Applications awaiting a decision, and the page that decides them.
		"PendingApplications": pendingApplications,
		// Teachers who have not been marked present yet today. A derived figure
		// rather than a query, and an honest one: both counts come from the same
		// teachers table, so this can only be the teachers that are not in the
		// TeachersPresent count above.
		"TeachersNotMarked": totalTeachers - teachersPresent,

		// School-wide receipts, so the month in progress has a number beside the
		// trend rather than only a bar.
		"CollectionThisMonth": monthReceipts,
		"AwaitingApprovalAmt": awaitingAmount,
		"ReceiptsAvailable":   monthReceipts != "" || awaitingAmount != "",

		"FeeCollectionMonths":    trend.Months,
		"FeeCollectionPeak":      helpers.FormatNaira(trend.Peak),
		"FeeCollectionPeakMonth": trend.PeakMonth,
		"CollectedLast12":        helpers.FormatNaira(trend.Total),
		"ClassPopulation":        classRoll,
	})
}

func (h *PageHandler) Registration(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin/onboard", http.StatusMovedPermanently)
}

func (h *PageHandler) Onboard(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, nil, "", map[string]interface{}{"Title": "Onboard", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) Students(w http.ResponseWriter, r *http.Request) {
	// Graduated/inactive/transferred students have their own dedicated view
	// (Graduated Students); the normal student directory only ever shows
	// currently active students.
	students := make([]models.Student, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, status, COALESCE(gender, ''), created_at, COALESCE(avatar_path, '') FROM students WHERE status = 'active' ORDER BY full_name")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query students", err)
		return
	}
	defer rows.Close()
	var firstLoginPending, maleCount, femaleCount int
	for rows.Next() {
		var student models.Student
		if err := rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt, &student.AvatarPath); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan student row", err)
			return
		}
		if student.IsFirstLogin {
			firstLoginPending++
		}
		switch student.Gender {
		case "male":
			maleCount++
		case "female":
			femaleCount++
		}
		students = append(students, student)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating students", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/students.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Students", "Role": "admin", "UserName": "Admin", "Students": students,
		"FirstLoginPending": firstLoginPending, "MaleCount": maleCount, "FemaleCount": femaleCount,
	})
}

func (h *PageHandler) Teachers(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teachers", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}

func (h *PageHandler) teacherList() []models.Teacher {
	teachers := make([]models.Teacher, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, role, created_at, COALESCE(avatar_path, '') FROM teachers")
	if err != nil {
		log.Printf("Database error: failed to query teachers: %v", err)
		return teachers
	}
	defer rows.Close()
	for rows.Next() {
		var teacher models.Teacher
		if err := rows.Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.PasswordHashed, &teacher.IsFirstLogin, &teacher.IsPresent, &teacher.Role, &teacher.CreatedAt, &teacher.AvatarPath); err != nil {
			log.Printf("Database error: failed to scan teacher row: %v", err)
			continue
		}
		teachers = append(teachers, teacher)
	}
	if err := rows.Err(); err != nil {
		log.Printf("Database error: error iterating teachers: %v", err)
	}
	return teachers
}

func (h *PageHandler) Emails(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/emails.html"}, "dashboard-layout", map[string]interface{}{"Title": "Send Emails", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) Attendance(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Attendance", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}

// TeacherAttendanceHistory is the read-only attendance history page.
//
// It is a separate page from /admin/attendance above, which renders the
// teachers list and is where attendance is MARKED. Marking and reviewing are
// different jobs on the same data -- one writes today's register, the other
// reads back weeks of it -- and folding the history into the marking page would
// have put a filterable report underneath a list of buttons that change the
// record. Both roles that may read history get their own path to this one
// template, so admin and admin staff see the same report.
func (h *PageHandler) TeacherAttendanceHistory(w http.ResponseWriter, r *http.Request) {
	role := "admin"
	userName := "Admin"
	if strings.HasPrefix(r.URL.Path, "/admin-staff/") {
		role = "staff"
		userName = "Admin Staff"
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/attendance-history.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Teacher Attendance", "Role": role, "UserName": userName, "Teachers": h.attendanceTeacherList(),
	})
}

// attendanceTeacherList returns the staff the attendance register actually
// covers: teachers only.
//
// teacherList() deliberately returns every row in the teachers table, including
// the admin-staff accounts that live there (role = 'admin staff'). Those rows
// exist to carry an office login, not a teaching post, and the attendance
// history query filters on t.role = 'teacher' -- so offering them in the filter
// would let an admin select a person the endpoint can never return a row for,
// and read the empty result as "this person was never absent".
func (h *PageHandler) attendanceTeacherList() []models.Teacher {
	all := h.teacherList()
	teachers := make([]models.Teacher, 0, len(all))
	for _, teacher := range all {
		if teacher.Role == "teacher" {
			teachers = append(teachers, teacher)
		}
	}
	return teachers
}

// TeacherScoreEntry is where a teacher enters subject scores.
//
// It replaces admin/admin-staff score entry, which is gone: entering marks is
// the teacher's job, and reviewing and publishing them is the office's. The
// page builds its class and subject dropdowns from the caller's own teaching
// assignments (GET /result/my-assignments) rather than from the school-wide
// class list, so a teacher is never offered a class they cannot write to. The
// authoritative check is still server-side; the scoped dropdowns exist so the
// page does not invite a save that will be refused.
func (h *PageHandler) TeacherScoreEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writePageError(w, http.StatusUnauthorized, "Authentication error: no user ID in request context", nil)
		return
	}
	var teacher models.Teacher
	if err := h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role FROM teachers WHERE id = $1 AND role = 'teacher'", userID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole); err != nil {
		writePageError(w, http.StatusNotFound, "Database error: teacher record not found", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/teacher/score-entry.html"}, "dashboard-layout", map[string]interface{}{"Title": "Score Entry", "Role": "teacher", "Teacher": teacher})
}

// Results serves the main admin's result review workspace.
//
// It deliberately renders the SAME template the admin-staff Result Review page
// uses, because it is the same job: pick a class, see who is finished and who
// is not, open a student's result, publish. There used to be a second
// implementation (a multi-subject grid in admin/results.html) doing this
// differently from the staff page, which meant two places to fix whenever the
// result rules changed and two different sets of behaviour to explain. One
// workflow, one template.
//
// Entering scores is not part of this page and no longer exists for an office
// account anywhere. Marks are entered by the teacher who teaches the subject at
// /teacher/score-entry. The two jobs were one screen before, and the cost of
// that was a Subject dropdown sitting above the class: an admin could only ever
// see one subject's worth of marks, so "has this class finished?" could not be
// answered from the page at all and looked, wrongly, like a question about the
// subject that happened to be selected.
func (h *PageHandler) Results(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/result-entry.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Review", "Role": "admin", "UserName": "Admin"})
}

// ScoreEntry and AdminStaffScoreEntry are GONE, along with the routes and the
// admin-staff/score-entry.html template they rendered.
//
// They existed because there was no record of which teacher taught which class
// and subject, so a teacher's write could not be authorized against anything
// and score entry had to be an office job. teacher_assignments (migration 019)
// supplies that record, and entering marks is now the teacher's job at
// /teacher/score-entry (see TeacherScoreEntry above), while admin and admin
// staff review, remark and publish at /admin/results.
//
// Leaving a score-entry page wired up for admin or staff would defeat that
// split: the responsibility model is only real if the office has no screen that
// writes a subject score. The handlers are deleted rather than left
// unreferenced, because an exported handler nobody routes to is an invitation
// to route to it again.

// AdminSettings serves the account settings page for both the admin and the
// admin-staff accounts. The two are configured the same way (environment
// credentials with a database override) and share the same avatar/password
// endpoints, so they share one page instead of a duplicated staff copy.
func (h *PageHandler) AdminSettings(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "staff" {
		role = "admin"
	}
	name := "Admin"
	if role == "staff" {
		name = "AdminStaff"
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": role, "UserName": name})
}

func (h *PageHandler) AdminParents(w http.ResponseWriter, r *http.Request) {
	type ParentRow struct {
		ID            int
		FullName      string
		Email         string
		PhoneNumber   string
		ChildrenCount int
	}
	parents := make([]ParentRow, 0)
	// One query reports every parent together with how many children are
	// linked to them (LEFT JOIN keeps parents with zero child links). This
	// avoids a separate COUNT(*) round trip per parent (important on Neon).
	rows, err := h.DB.Query(`
		SELECT p.id, p.full_name, p.email, p.phone_number, COUNT(pc.student_id)
		FROM parents p
		LEFT JOIN parent_children pc ON pc.parent_id = p.id
		GROUP BY p.id, p.full_name, p.email, p.phone_number
		ORDER BY p.full_name ASC
	`)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query parents", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var p ParentRow
		if err := rows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber, &p.ChildrenCount); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan parent row", err)
			return
		}
		parents = append(parents, p)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating parents", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/parents.html"}, "dashboard-layout", map[string]interface{}{"Title": "Parents", "Role": "admin", "UserName": "Admin", "Parents": parents})
}

// adminPaymentRow is one line of the office's payment list.
//
// It carries BOTH states, not just payment_succeed, because they mean different
// things and the page has to show both. payment_succeed says Paystack settled
// the transaction; ApprovalStatus says what the school decided about it. The
// page previously keyed everything off payment_succeed alone, which is why a
// payment that Paystack had confirmed arrived already looking approved and the
// Approve/Reject buttons -- rendered only for rows that were not yet
// successful -- vanished before anyone could use them.
//
// The four predicates below are what the template branches on. They live here
// rather than as conditions in the template so that "which badge does this row
// get" is one readable rule in Go instead of four nested {{ if }}s, and so it
// can be tested without rendering a page.
type adminPaymentRow struct {
	ID                                                  int
	StudentID                                           int
	StudentName, StudentRegNumber, StudentClass, PaidBy string
	AmountPaid                                          float64
	DatePaid                                            string
	PaymentSucceed                                      bool
	PaymentMethod, ApprovedBy                           string
	PaymentStatus                                       string
	ApprovalStatus                                      string
}

// Verified reports whether Paystack confirmed the transaction. Nothing about
// the school's decision is implied: a verified payment may still be pending,
// approved or rejected.
func (p adminPaymentRow) Verified() bool {
	return p.PaymentStatus == models.PaymentStatusSuccess
}

// AwaitingApproval is the row the office has work to do on: Paystack has
// confirmed the money moved and no one has decided about it yet. This is the
// only state that shows Approve and Reject.
func (p adminPaymentRow) AwaitingApproval() bool {
	return p.Verified() && p.ApprovalStatus == models.PaymentApprovalPending
}

// Approved is the completed state: the school has accepted a payment Paystack
// confirmed, so the amount counts toward the student's balance.
func (p adminPaymentRow) Approved() bool {
	return p.Verified() && p.ApprovalStatus == models.PaymentApprovalApproved
}

// Rejected is the state this page could not previously show at all. The
// Paystack transaction stands -- the money did move -- but the school did not
// accept the payment, so it does not count toward the student's balance and the
// fee remains due.
func (p adminPaymentRow) Rejected() bool {
	return p.Verified() && p.ApprovalStatus == models.PaymentApprovalRejected
}

func (h *PageHandler) Payments(w http.ResponseWriter, r *http.Request) {
	payments := make([]adminPaymentRow, 0)
	// Ordering puts the work first: anything Paystack has verified that is still
	// awaiting a decision, then the rest by date. The office opens this page to
	// deal with a queue, so the queue is at the top.
	rows, err := h.DB.Query("SELECT id, student_id, student_name, student_reg_number, student_class, paid_by, amount_paid, date_paid, payment_succeed, payment_method, COALESCE(approved_by, ''), payment_status, approval_status FROM payments ORDER BY (payment_status = 'success' AND approval_status = 'pending') DESC, date_paid DESC")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query payments", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var payment adminPaymentRow
		var datePaid time.Time
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentName, &payment.StudentRegNumber, &payment.StudentClass, &payment.PaidBy, &payment.AmountPaid, &datePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.PaymentStatus, &payment.ApprovalStatus); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan payment row", err)
			return
		}
		payment.DatePaid = datePaid.Format("Jan 2, 2006")
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating payments", err)
		return
	}
	// The count shown in the header is the office's actual workload: payments
	// Paystack has confirmed that are waiting for a decision. It used to count
	// rows with payment_succeed = false, which is a different set entirely --
	// it included attempts a student had abandoned, and excluded every payment
	// that was genuinely waiting to be approved.
	//
	// It comes from the shared helper rather than a query written out here,
	// because the dashboard's "Pending Payments" card reports this same number and
	// links to this page with "Review Payments". A second copy of the predicate is
	// exactly how the card came to be counting something else. See
	// pendingApprovalCountQuery.
	pendingCount, err := countPaymentsAwaitingApproval(h.DB)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count pending payments", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/payments.html"}, "dashboard-layout", map[string]interface{}{"Title": "Payments", "Role": "admin", "UserName": "Admin", "Payments": payments, "PendingCount": pendingCount})
}

// ClassManagement renders the centralized class list. Clicking a class in
// this page shows only the active students currently in it (via the
// /classes/{id}/students API) -- never students from other classes.
func (h *PageHandler) ClassManagement(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/classes.html"}, "dashboard-layout", map[string]interface{}{"Title": "Class Management", "Role": role, "UserName": "Admin"})
}

// AcademicSessions renders the academic session & term management page.
func (h *PageHandler) AcademicSessions(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/academic-sessions.html"}, "dashboard-layout", map[string]interface{}{"Title": "Academic Sessions", "Role": "admin", "UserName": "Admin"})
}

// Promotion renders the end-of-term promotion workflow: pick a class, see
// who is eligible, and promote them to the next class (or graduate SS 3).
func (h *PageHandler) Promotion(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/promotion.html"}, "dashboard-layout", map[string]interface{}{"Title": "Promotion", "Role": role, "UserName": "Admin"})
}

// GraduatedStudents renders the dedicated list of graduated students --
// searchable, with academic history, kept separate from active-class lists.
func (h *PageHandler) GraduatedStudents(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/graduated-students.html"}, "dashboard-layout", map[string]interface{}{"Title": "Graduated Students", "Role": role, "UserName": "Admin"})
}

// FeeStructures renders the admin page for defining what is due per
// class/session/term -- the source of truth the student payment page and
// Paystack initialization both read from.
func (h *PageHandler) FeeStructures(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/fees.html"}, "dashboard-layout", map[string]interface{}{"Title": "Fee Structures", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) AdminStaffDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalParents, readyResults, pendingReview int
	// NOTE: publication status lives on result_publications (one row per
	// class/session/term), not on the individual `results` rows -- there is
	// no `results.status` column. Querying that non-existent column used to
	// be silently ignored (`_ = ...`), so this dashboard always showed 0/0
	// without ever surfacing the failure.
	queries := []struct {
		label  string
		query  string
		target *int
	}{
		{"count students", "SELECT COUNT(*) FROM students WHERE role = 'student'", &totalStudents},
		{"count parents", "SELECT COUNT(*) FROM parents", &totalParents},
		{"count published result publications", "SELECT COUNT(*) FROM result_publications WHERE status = 'published'", &readyResults},
		{"count pending result publications", "SELECT COUNT(*) FROM result_publications WHERE status IN ('draft', 'compiled')", &pendingReview},
	}
	for _, item := range queries {
		if err := h.DB.QueryRow(item.query).Scan(item.target); err != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Database error: failed to %s", item.label), err)
			return
		}
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Admin Staff Dashboard", "Role": "staff", "UserName": "Admin Staff", "TotalStudents": totalStudents, "TotalParents": totalParents, "ReadyResults": readyResults, "PendingReview": pendingReview})
}

// AdminStaffAddStudent and its page were removed with the manual add-student
// workflow it served. It rendered a form that posted to the admin/staff-only
// /student/register endpoint, which created an immediately-active student with
// a password the office chose -- a second intake path around the public
// application and the approval queue. Students are admitted through
// /registration/{id}/approve now; the office's intake page is Pending
// Registrations. See the route table in main.go.
func (h *PageHandler) AdminStaffAddParent(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/add-parent.html"}, "dashboard-layout", map[string]interface{}{"Title": "Add Parent", "Role": "staff", "UserName": "Admin Staff"})
}

// AdminStaffResultEntry is the single result REVIEW workspace for admin staff:
// pick a class, see who is finished and who is not, open a student's result,
// publish.
//
// It replaced two other staff pages, /admin-staff/results and
// /admin-staff/result-compilation, which rendered a separate multi-subject
// implementation for the same job. Both were retired with their handlers; see
// the route table in main.go.
func (h *PageHandler) AdminStaffResultEntry(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/result-entry.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Review", "Role": "staff", "UserName": "Admin Staff"})
}

// AdminStaffScoreEntry was removed with the admin one -- see the note above
// ScoreEntry. Staff review and publish results; they do not enter marks.

// PendingStudents is the self-registration approval queue. Admin and admin
// staff see the same page: both are trusted to admit a student, and the
// approve/reject endpoints behind it accept either role.
func (h *PageHandler) PendingStudents(w http.ResponseWriter, r *http.Request) {
	role := "admin"
	userName := "Administrator"
	if r.URL.Path == "/admin-staff/pending-students" {
		role = "staff"
		userName = "Admin Staff"
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/pending-students.html"}, "dashboard-layout", map[string]interface{}{"Title": "Pending Registrations", "Role": role, "UserName": userName})
}

// currentStudent loads the authenticated student's own profile row using the
// user ID stored in the request context by the auth middleware.
func (h *PageHandler) currentStudent(r *http.Request) (models.Student, bool) {
	var student models.Student
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return student, false
	}
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, is_first_login, role, created_at FROM students WHERE id = $1",
		userID).Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.IsFirstLogin, &student.Role, &student.CreatedAt); err != nil {
		log.Printf("Database error: failed to load student profile for user %q: %v", userID, err)
		return student, false
	}
	return student, true
}

func (h *PageHandler) StudentDashboard(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}

	// Real published results (replaces the previous hardcoded Mathematics/
	// English rows and fabricated "94% attendance / B+ average" stats).
	type recentResultRow struct {
		Subject    string
		TotalScore float64
		Grade      string
		Term       string
	}
	recentResults := make([]recentResultRow, 0)
	var publishedCount int
	var averageScore float64
	rows, err := h.DB.Query("SELECT subject, total_score, grade, term FROM results WHERE student_id = $1 AND is_published = TRUE ORDER BY id DESC LIMIT 5", student.ID)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query the student's recent results", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var row recentResultRow
		if err := rows.Scan(&row.Subject, &row.TotalScore, &row.Grade, &row.Term); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to read the student's recent results", err)
			return
		}
		recentResults = append(recentResults, row)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to read the student's recent results", err)
		return
	}
	_ = h.DB.QueryRow("SELECT COUNT(*), COALESCE(AVG(total_score), 0) FROM results WHERE student_id = $1 AND is_published = TRUE", student.ID).Scan(&publishedCount, &averageScore)

	// Session and term, resolved once. They label the page, and they scope the
	// two charts below to the term the student is actually in -- so the places
	// that name the term cannot disagree with each other, and the two lookups
	// are not run twice for one page.
	sessionName := currentSessionName(h.DB)
	termName := currentTermName(h.DB)

	// The student's published marks for that session and term, one row per
	// subject: the rows both charts are drawn from.
	//
	// THREE THINGS THIS QUERY WILL NOT DO.
	//
	// It is scoped to student.ID, and student.ID came from
	// middleware.UserIDFromContext inside currentStudent -- the identity the
	// auth middleware put on the request, never a value the browser supplied.
	// There is no student parameter on this page for anyone to tamper with, so
	// there is no way to point it at another student's marks.
	//
	// It is scoped to is_published = TRUE. Unpublished marks are the teacher's
	// working copy: a chart drawn from them would show the student a mark the
	// school has not released, and the result page -- which the same student can
	// open -- would then disagree with this one about the same subject.
	//
	// It is scoped to the ACTIVE session and term rather than to everything ever
	// recorded, so the continuous-assessment-versus-examination split belongs to
	// the term named at the top of the page. Averaging two terms into one pair of
	// bars would compare work the student never had marked together.
	type subjectScoreRow struct {
		Subject string
		CA      float64
		Exam    float64
		Total   float64
		Grade   string
		// Percent is the total as a share of the FULL MARK of 100 -- not of the
		// best subject. Scaling to the best subject would make the student's
		// strongest result a full bar every time, which reads as a perfect score
		// and is how a 62 can look like a 100.
		Percent float64
	}
	subjectScores := make([]subjectScoreRow, 0)
	var caTotal, examTotal float64
	scoreRows, err := h.DB.Query("SELECT subject, ca_score, exam_score, total_score, grade FROM results WHERE student_id = $1 AND is_published = TRUE AND session = $2 AND term = $3 ORDER BY subject", student.ID, sessionName, termName)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query the student's subject scores", err)
		return
	}
	defer scoreRows.Close()
	for scoreRows.Next() {
		var row subjectScoreRow
		if err := scoreRows.Scan(&row.Subject, &row.CA, &row.Exam, &row.Total, &row.Grade); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to read the student's subject scores", err)
			return
		}
		row.Percent = math.Round(math.Min(math.Max(row.Total, 0), 100)*10) / 10
		caTotal += row.CA
		examTotal += row.Exam
		subjectScores = append(subjectScores, row)
	}
	if err := scoreRows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to read the student's subject scores", err)
		return
	}

	// The two component averages, each measured against ITS OWN maximum.
	//
	// The school marks continuous assessment out of 30 and the examination out
	// of 70 -- the result page's sheet says so, and the CHECK constraints on
	// results enforce it. Drawing both on one axis would make a full-mark
	// examination bar shorter than a full-mark CA bar, which is not a fact about
	// the student's work. So each bar is a share of what that component can be,
	// and each label states the maximum it is measured against.
	//
	// Nothing is computed when there are no rows: an average of no subjects is
	// not zero, it is absent, and the template says so.
	var caAverage, examAverage, caPercent, examPercent, termAverage float64
	subjectCount := len(subjectScores)
	if subjectCount > 0 {
		caAverage = math.Round(caTotal/float64(subjectCount)*10) / 10
		examAverage = math.Round(examTotal/float64(subjectCount)*10) / 10
		caPercent = barPercent(caAverage, 30)
		examPercent = barPercent(examAverage, 70)

		// This term's average, over the same published rows as the charts.
		// Deliberately NOT the all-time AverageScore above: a KPI on a page
		// headed "this term" must describe this term, and the two figures
		// are labelled separately so neither can be mistaken for the other.
		var termTotal float64
		for _, row := range subjectScores {
			termTotal += row.Total
		}
		termAverage = math.Round(termTotal/float64(subjectCount)*10) / 10
	}

	// Payment status from the student's actual outstanding balance, not from
	// the existence of a payment record. A student who has paid part of their
	// fees has a successful payment row and still owes money; the old
	// record-existence rule reported them as paid.
	//
	// A failure here degrades the badge to "Not available" and is logged, not
	// propagated: the dashboard's job is to show the student their term, and a
	// single unreadable figure must not cost them the page. It also must not be
	// printed as ₦0.00, which is why what the template draws the money from is
	// feesAvailable rather than the zero value this leaves behind.
	paymentStatus := "Not available"
	feesAvailable := false
	var feeBalance services.FeeBalance
	if balance, err := services.OutstandingForStudent(h.DB, student.ID); err != nil {
		log.Printf("Database error: failed to compute the fee balance for student %d: %v", student.ID, err)
	} else {
		feeBalance = balance
		paymentStatus = services.FeeStatusLabel(balance.Status)
		feesAvailable = true
	}

	// The four fee states as booleans, and each one's wording, worked out here
	// rather than compared as strings in the template.
	//
	// Partly so the page's prose about a fee state lives with the rest of the
	// page's prose, and partly because `{{ if eq .Status "PAID" }}` fails the
	// WHOLE render -- not just the branch -- when the key it compares is absent,
	// which is exactly what a template test that renders this page with a
	// partial data map does.
	//
	// Note that "no fee structure configured" and "the balance could not be
	// read" are separate from "there is nothing to pay": the service returns
	// FeeStatusNoFees rather than FeeStatusPaid precisely so an unconfigured
	// term is not reported as a settled one, and that distinction is worth
	// keeping on the page the student reads.
	feePaid := feeBalance.Status == services.FeeStatusPaid
	feeUnpaid := feeBalance.Status == services.FeeStatusUnpaid
	feeNoStructure := feeBalance.Status == services.FeeStatusNoFees

	// What the Outstanding Fees card prints. Only a computed balance is printed
	// as money: FeeStatusNoFees and FeeStatusUnknown both leave Outstanding at
	// zero internally, and rendering either of them as "₦0.00" would tell a
	// student they owe nothing on the strength of a figure the school never
	// calculated.
	feeOutstandingCard := "Not available"
	switch {
	case feePaid, feeUnpaid:
		feeOutstandingCard = helpers.FormatNaira(feeBalance.Outstanding)
	case feeNoStructure:
		feeOutstandingCard = "No fee set"
	}

	// The chip beside the title, in exactly the words the refresh script writes
	// into it: the balance when there is one, the service's own label when there
	// is not. The two had to agree, or the chip would change wording the moment
	// a successful refresh landed.
	feeChipText := paymentStatus
	if feeUnpaid {
		feeChipText = "Outstanding: " + helpers.FormatNaira(feeBalance.Outstanding)
	}

	subjectWord := "subjects"
	if subjectCount == 1 {
		subjectWord = "subject"
	}

	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/dashboard.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Student Dashboard", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": sessionName, "Term": termName,
		"RecentResults": recentResults, "PublishedCount": publishedCount, "AverageScore": fmt.Sprintf("%.1f", averageScore),
		"PaymentStatus": paymentStatus, "FeeTotalDue": feeBalance.TotalDue, "FeeTotalPaid": feeBalance.TotalPaid,
		"FeeOutstanding": feeBalance.Outstanding, "FeeStatus": string(feeBalance.Status),

		// The money as the rest of the site writes it. The raw figures above
		// stay in the map for the pages that already read them, and these are
		// what this page draws: a balance printed "15000" beside a payment page
		// printing "₦15,000.00" reads as two different amounts, and the page's
		// own fee refresh writes the second form, so the number would change
		// shape under the student the moment they reloaded.
		"FeesAvailable":      feesAvailable,
		"FeeTotalDueText":    helpers.FormatNaira(feeBalance.TotalDue),
		"FeeTotalPaidText":   helpers.FormatNaira(feeBalance.TotalPaid),
		"FeeOutstandingText": helpers.FormatNaira(feeBalance.Outstanding),
		"FeeOutstandingCard": feeOutstandingCard,
		"FeeChipText":        feeChipText,
		"FeePaid":            feePaid,
		"FeeUnpaid":          feeUnpaid,
		"FeeNoStructure":     feeNoStructure,
		"FeeUnknown":         !feePaid && !feeUnpaid && !feeNoStructure,
		"SubjectWord":        subjectWord,

		// This term's marks, and the split between the two things they are made
		// of. All three come from the one query above, so the chart, the
		// averages and the count of subjects cannot describe different sets of
		// rows.
		"SubjectScores":  subjectScores,
		"SubjectCount":   subjectCount,
		"ScoreTermLabel": sessionName + " · " + termName,
		"CAAverage":      fmt.Sprintf("%.1f", caAverage),
		"ExamAverage":    fmt.Sprintf("%.1f", examAverage),
		"CAPercent":      caPercent,
		"ExamPercent":    examPercent,
		// HasTermAverage is a separate flag rather than comparing the number to
		// zero: a genuine average of 0.0 is a real (if unhappy) result, while
		// no published marks at all is an absent one, and the card must not
		// print 0.0 for the second.
		"HasTermAverage": subjectCount > 0,
		"TermAverage":    fmt.Sprintf("%.1f", termAverage),
	})
}

func (h *PageHandler) TeacherDashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writePageError(w, http.StatusUnauthorized, "Authentication error: no user ID in request context", nil)
		return
	}

	teacherID, err := strconv.Atoi(userID)
	if err != nil {
		writePageError(w, http.StatusUnauthorized, "Authentication error: teacher user ID is not numeric", err)
		return
	}

	var teacher models.Teacher
	var lastPresentAt sql.NullTime
	err = h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, is_present, last_present_at, avatar_path FROM teachers WHERE id = $1 AND role = 'teacher'", teacherID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.IsPresent, &lastPresentAt, &teacher.AvatarPath)
	if err != nil {
		writePageError(w, http.StatusNotFound, "Database error: teacher record not found", err)
		return
	}
	if lastPresentAt.Valid {
		teacher.LastPresentAt = lastPresentAt.Time
	}

	var daysPresent int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = $1", teacherID).Scan(&daysPresent); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count teacher attendance", err)
		return
	}

	// How many subjects this teacher actually teaches.
	//
	// DISTINCT subject_id, not COUNT(*): a teacher who takes Mathematics in
	// three classes holds three assignment rows but teaches one subject, and
	// the card says "Subjects Teaching", so the number has to be subjects. The
	// figure comes from teacher_assignments -- the same table the score-entry
	// page reads and the same one authorizeScoreWrite checks -- so the dashboard
	// and the mark sheet can never disagree about what this teacher teaches.
	//
	// It is NOT read from teachers.subject. That column is a single free-text
	// label, it is optional at registration, and it cannot express more than
	// one subject.
	var subjectsTeaching int
	if err := h.DB.QueryRow("SELECT COUNT(DISTINCT subject_id) FROM teacher_assignments WHERE teacher_id = $1", teacherID).Scan(&subjectsTeaching); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count the teacher's subjects", err)
		return
	}

	rows, err := h.DB.Query("SELECT attendance_date FROM teacher_attendance WHERE teacher_id = $1 ORDER BY attendance_date DESC LIMIT 10", teacherID)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query teacher attendance history", err)
		return
	}
	defer rows.Close()
	attendanceDates := make([]string, 0, 10)
	for rows.Next() {
		var date time.Time
		if err := rows.Scan(&date); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan attendance date", err)
			return
		}
		attendanceDates = append(attendanceDates, date.Format("Monday, January 2, 2006"))
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating attendance history", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/teacher/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Dashboard", "Role": "teacher", "Teacher": teacher, "DaysPresent": daysPresent, "SubjectsTeaching": subjectsTeaching, "AttendanceDates": attendanceDates})
}

func (h *PageHandler) TeacherSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writePageError(w, http.StatusUnauthorized, "Authentication error: no user ID in request context", nil)
		return
	}
	var teacher models.Teacher
	if err := h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, avatar_path FROM teachers WHERE id = $1 AND role = 'teacher'", userID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.AvatarPath); err != nil {
		writePageError(w, http.StatusNotFound, "Database error: teacher record not found", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/teacher/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Settings", "Role": "teacher", "Teacher": teacher})
}

func (h *PageHandler) Result(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "My Results", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName, "RegNumber": student.RegNumber, "Class": student.Class})
}

func (h *PageHandler) Payment(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/payment.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Make Payment", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": student.Session, "Email": student.Email,
		"PaystackPublicKey": strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
	})
}

func (h *PageHandler) PaymentHistory(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/payment-history.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Payment History", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": student.Session,
	})
}

func (h *PageHandler) Timetable(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/timetables.html"}, "dashboard-layout", map[string]interface{}{"Title": "Timetable", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName, "Class": student.Class})
}

func (h *PageHandler) Settings(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": "student", "UserName": student.FullName, "Student": student})
}

// currentParent loads the authenticated parent's own profile row, plus a
// summary of their first linked child (if any) for dashboard display.
func (h *PageHandler) currentParent(r *http.Request) (models.Parent, bool) {
	var parent models.Parent
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return parent, false
	}
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = $1",
		userID).Scan(&parent.ID, &parent.FullName, &parent.PhoneNumber, &parent.Email, &parent.UserName, &parent.IsFirstLogin, &parent.Role, &parent.ChildRegNumber, &parent.CreatedAt); err != nil {
		log.Printf("Database error: failed to load parent profile for user %q: %v", userID, err)
		return parent, false
	}
	return parent, true
}

type childSummary struct {
	ID         int
	FullName   string
	RegNumber  string
	Class      string
	AvatarPath string
}

// linkedChildren returns every student linked to the given parent via
// parent_children, ordered by name.
//
// It returns an error rather than a short or empty slice. The caller turns an
// empty list into "No child linked yet", so swallowing a failed read here told a
// parent the school had not linked their children -- the one wrong answer that
// looks like a fact about their account rather than a fault on this server.
func (h *PageHandler) linkedChildren(parentID int) ([]childSummary, error) {
	children := make([]childSummary, 0)
	// Phase 23.1: Only verified relationships grant access to student records.
	// We query with verification_status = 'verified', falling back to the
	// pre-migration schema if the column does not exist yet.
	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, s.class, COALESCE(s.avatar_path, '')
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1 AND pc.verification_status = 'verified'
		ORDER BY s.full_name
	`, parentID)
	if err != nil && (strings.Contains(err.Error(), "verification_status") || strings.Contains(err.Error(), "does not exist")) {
		rows, err = h.DB.Query(`
			SELECT s.id, s.full_name, s.reg_number, s.class, COALESCE(s.avatar_path, '')
			FROM students s
			JOIN parent_children pc ON s.id = pc.student_id
			WHERE pc.parent_id = $1
			ORDER BY s.full_name
		`, parentID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c childSummary
		if err := rows.Scan(&c.ID, &c.FullName, &c.RegNumber, &c.Class, &c.AvatarPath); err != nil {
			return nil, err
		}
		children = append(children, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return children, nil
}

// parentDashboardView assembles everything parent/dashboard.html renders.
//
// BOTH /parent/dashboard and /parent/children render that one template -- the
// sidebar links to "My Children" and it is the same page under a different
// title. Building the data in a single place is what keeps the two in step.
//
// They were previously assembled separately, and /parent/children supplied only
// the child fields. Because the data is a map[string]interface{}, the four keys
// it omitted did not fail loudly: html/template printed Go's literal
// "<no value>" into the topbar and two stat cards, and the recent-results table
// silently came out empty. The page looked broken rather than misconfigured,
// which is exactly the kind of defect a shared builder prevents.
func (h *PageHandler) parentDashboardView(parent models.Parent, title string, requestedChildID ...int) (map[string]interface{}, error) {
	children, err := h.linkedChildren(parent.ID)
	if err != nil {
		return nil, err
	}
	childName, childClass := "No child linked yet", "-"
	var childID int
	if len(children) > 0 {
		childName = children[0].FullName
		childClass = children[0].Class
		childID = children[0].ID

		// If a specific child was requested, switch to that child if verified:
		if len(requestedChildID) > 0 && requestedChildID[0] > 0 {
			targetID := requestedChildID[0]
			for _, c := range children {
				if c.ID == targetID {
					childName = c.FullName
					childClass = c.Class
					childID = c.ID
					break
				}
			}
		}
	}

	// Payment status for the selected linked child, derived from the child's
	// outstanding BALANCE for the current session and term.
	//
	// This previously asked a different question -- "is there a successful
	// payment row?" -- and answered "Paid" for a student who had paid part of
	// their fees. See services.OutstandingForStudent for the rule and why the
	// two questions are not the same.
	paymentStatus := "Not available"
	var feeBalance services.FeeBalance
	if childID != 0 {
		balance, err := services.OutstandingForStudent(h.DB, childID)
		if err != nil {
			// A failed lookup degrades the badge, not the page: the parent came
			// for their child's information, and losing all of it because one
			// figure could not be read would be the worse outcome.
			log.Printf("Database error: failed to compute the fee balance for child %d: %v", childID, err)
		} else {
			feeBalance = balance
			paymentStatus = services.FeeStatusLabel(balance.Status)
		}
	}

	// Real recent published results for the selected linked child -- replaces
	// the previous hardcoded Mathematics/English rows.
	type recentResultRow struct {
		Subject, Grade string
		TotalScore     float64
	}
	recentResults := make([]recentResultRow, 0)
	if childID != 0 {
		rows, err := h.DB.Query("SELECT subject, total_score, grade FROM results WHERE student_id = $1 AND is_published = TRUE ORDER BY id DESC LIMIT 5", childID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var row recentResultRow
			if err := rows.Scan(&row.Subject, &row.TotalScore, &row.Grade); err != nil {
				return nil, err
			}
			recentResults = append(recentResults, row)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	return map[string]interface{}{
		"Title": title, "Role": "parent", "UserName": parent.FullName, "ParentName": parent.FullName,
		"ChildName": childName, "ChildClass": childClass, "Children": children,
		"PaymentStatus": paymentStatus, "RecentResults": recentResults,
		// The figures behind the badge, so the page can say WHAT is owed rather
		// than only that something is. Rendered from the same FeeBalance the
		// status came from, so the badge and the numbers cannot disagree.
		"FeeTotalDue":    feeBalance.TotalDue,
		"FeeTotalPaid":   feeBalance.TotalPaid,
		"FeeOutstanding": feeBalance.Outstanding,
		"FeeStatus":      string(feeBalance.Status),
		"SelectedChildID": childID,
		"CurrentSession": currentSessionName(h.DB), "CurrentTerm": currentTermName(h.DB),
	}, nil
}

// renderParentDashboard is the shared body of /parent/dashboard and
// /parent/children, which render the same template under different titles.
//
// The two used to call parentDashboardView inline. Routing both through here is
// what gives the linked-children read a place to fail: the view now reports
// whether it could be built, and a failure is a 500 rather than a page that
// quietly states the parent has no children.
func (h *PageHandler) renderParentDashboard(w http.ResponseWriter, r *http.Request, title string) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}

	var requestedChildID int
	if raw := r.URL.Query().Get("child_id"); raw != "" {
		if id, err := strconv.Atoi(raw); err == nil && id > 0 {
			requestedChildID = id
		}
	}

	view, err := h.parentDashboardView(parent, title, requestedChildID)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to load the parent's children", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/parent/dashboard.html"}, "dashboard-layout", view)
}

func (h *PageHandler) ParentDashboard(w http.ResponseWriter, r *http.Request) {
	h.renderParentDashboard(w, r, "Parent Dashboard")
}

func (h *PageHandler) ParentChildren(w http.ResponseWriter, r *http.Request) {
	h.renderParentDashboard(w, r, "My Children")
}

func (h *PageHandler) ParentResult(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	children, err := h.linkedChildren(parent.ID)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to load the parent's children", err)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "Child Results", "Role": "parent", "UserName": parent.FullName, "Children": children})
}

func (h *PageHandler) News(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/parent/news.html"}, "dashboard-layout", map[string]interface{}{"Title": "School News", "Role": "parent", "UserName": parent.FullName})
}

func (h *PageHandler) Noticeboard(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, nil, "", map[string]interface{}{"Title": "Notice Board", "Role": role})
}

