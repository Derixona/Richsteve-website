package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
)

// This file is the server side of the HTML5/CSS3/vanilla JS frontend. Pages are
// rendered with html/template from frontend/templates; behaviour lives in native ES
// modules under frontend/static/js. Nothing here is built ahead of time, so a deploy
// needs only `go build` and the frontend directory beside the binary.
//
// Security properties, which frontend_test.go pins:
//   - Templates and the JSON data island see ONLY the allowlisted fields below, never a
//     handler's whole data map, so a new handler field cannot silently reach a browser.
//   - The island is emitted by html/template in a JSON context, which escapes "<".
//   - A portal page renders only for the role the route belongs to; the role comes from
//     the authenticated request context, never from anything the browser sends.

// publicPageFields and portalPageFields are the allowlists of what a page may show.
var publicPageFields = []string{"Title", "Classes", "ActiveSession", "RegistrationOpen", "RegistrationUnavailable", "ClosedMessage", "TotalStudents", "TotalTeachers", "TotalParents", "StatisticsAvailable", "Categories", "FormStarted", "NoticeMessage", "NoticeKind", "Submitted", "FormVisible"}

var portalPageFields = []string{"Title", "ProfileName", "ProfileRoleLabel", "ProfileAvatar", "NeedsSetup", "NeedsPassword", "NeedsPhoto", "PassportExists", "SetupScenario", "NewFeedbackCount", "UserName", "Class", "Children", "StudentName", "RegNumber", "CurrentSession", "CurrentTerm", "Session", "Term", "TotalStudents", "TotalTeachers", "TotalParents", "TeachersPresent", "NewRegistrations", "PendingPayments", "TotalAmountPaid", "RecentStudents", "Teachers", "PendingApplications", "TeachersNotMarked", "CollectionThisMonth", "AwaitingApprovalAmt", "ReceiptsAvailable", "FeeCollectionMonths", "FeeCollectionPeak", "FeeCollectionPeakMonth", "CollectedLast12", "ClassPopulation", "ReadyResults", "PendingReview", "DaysPresent", "SubjectsTeaching", "AttendanceDates", "RecentResults", "PublishedCount", "AverageScore", "PaymentStatus", "FeeTotalDue", "FeeTotalPaid", "FeeOutstanding", "FeeStatus", "FeesAvailable", "FeeOutstandingCard", "SubjectScores", "SubjectCount", "ScoreTermLabel", "CAAverage", "ExamAverage", "HasTermAverage", "TermAverage", "ChildName", "ChildClass", "SelectedChildID", "View"}

// pageMeta is what a page puts in <head>.
type pageMeta struct {
	Title, Description, Canonical string
}

// portalMenuItem is one sidebar link.
type portalMenuItem struct {
	Label, Href string
	Current     bool
	Badge       interface{}
}

type portalShell struct {
	Prefix string
	Avatar string
	Menu   []portalMenuItem
}

// frontendView is the whole of what a template can read.
type frontendView struct {
	Page          map[string]interface{}
	Meta          pageMeta
	PageID        string
	Module        string
	Entry         string
	Year          int
	ContactMailto template.URL
	Portal        portalShell
}

const canonicalBaseURL = "https://richsteveschool.com.ng"

// publicPages maps each public path to its template. An entry's title and description
// fill <title> and the search description; pages with neither use the handler's Title.
var publicPages = map[string]struct{ File, Title, Description string }{
	"/":                           {"home", "Welcome", "Richsteve Academy Nursery, Primary and Comprehensive College in Utonkon, Benue State. A caring community where curiosity grows and character matters."},
	"/about":                      {"about", "About Us", "Learn about Richsteve Academy in Utonkon, Benue State. Discover our history, educational philosophy, mottos, and dedicated leadership."},
	"/quality-education":          {"quality-education", "Quality Education", "Discover the academic standards, curriculum, and learner-centered teaching approach at Richsteve Academy."},
	"/experienced-teachers":       {"experienced-teachers", "Experienced Teachers", "Learn about our supportive and dedicated educators at Richsteve Academy who guide and mentor every learner."},
	"/safe-environment":           {"safe-environment", "Safe Environment", "Student welfare, campus discipline, and a caring community at Richsteve Academy."},
	"/holistic-development":       {"holistic-development", "Holistic Development", "Character development, creativity, and extracurricular activities at Richsteve Academy."},
	"/academics":                  {"academics", "Academic Programmes", "Explore the academic stages at Richsteve Academy from Early Years Nursery to Senior Secondary College."},
	"/academics/early-years":      {"academics-early-years", "Early Years (Nursery)", "Early childhood nursery education at Richsteve Academy: language, numbers, and discovery."},
	"/academics/primary":          {"academics-primary", "Primary Education (Primary 1–6)", "Primary school curriculum, subjects, and learning approach at Richsteve Academy."},
	"/academics/junior-secondary": {"academics-junior-secondary", "Junior Secondary (JSS 1–3)", "Junior Secondary School education, subjects, and academic foundation at Richsteve Academy."},
	"/academics/senior-secondary": {"academics-senior-secondary", "Senior Secondary (SS 1–3)", "Senior Secondary School education, academic tracks, and WAEC/NECO preparation at Richsteve Academy."},
	"/admissions":                 {"admissions", "Admissions", "Official admissions requirements, application guidelines, and available classes at Richsteve Academy."},
	"/apply":                      {"apply", "Apply to Richsteve Academy", "Official online student application form for Richsteve Academy Nursery, Primary, and Comprehensive College."},
	"/register":                   {"apply", "Apply to Richsteve Academy", "Official online student application form for Richsteve Academy Nursery, Primary, and Comprehensive College."},
	"/contact":                    {"contact", "Contact Us", "Get in touch with Richsteve Academy in Utonkon, Benue State. School address, telephone numbers, and email."},
	"/gallery":                    {"gallery", "Life at Richsteve Academy", "Moments that define our learning journey at Richsteve Academy in Utonkon, Benue State."},
	"/login":                      {"login", "", ""},
	"/forgot-password":            {"forgot-password", "", ""},
	"/reset-password":             {"reset-password", "", ""},
	"/activate":                   {"activate", "", ""},
	"/feedback":                   {"feedback", "", ""},
}

// portalRoutes names the role each portal page belongs to. Enumerated deliberately: an
// unknown path renders nothing, and every known route still passes its router guard.
var portalRoutes = map[string]string{
	"/admin/dashboard": "admin", "/admin/onboard": "admin", "/admin/registration": "admin", "/admin/students": "admin", "/admin/pending-students": "admin",
	"/admin/parents": "admin", "/admin/teachers": "admin", "/admin/attendance": "admin", "/admin/classes": "admin", "/admin/academic-sessions": "admin",
	"/admin/fees": "admin", "/admin/payments": "admin", "/admin/results": "admin", "/admin/attendance-history": "admin", "/admin/promotion": "admin",
	"/admin/graduated-students": "admin", "/admin/emails": "admin", "/admin/feedback": "admin", "/admin/royalty": "admin", "/admin/gallery": "admin",
	"/admin/notification-queue": "admin", "/admin/noticeboard": "admin", "/admin/settings": "admin",
	"/admin-staff/dashboard": "staff", "/admin-staff/pending-students": "staff", "/admin-staff/add-parent": "staff", "/admin-staff/result-entry": "staff",
	"/admin-staff/attendance-history": "staff", "/admin-staff/classes": "staff", "/admin-staff/promotion": "staff", "/admin-staff/graduated-students": "staff",
	"/admin-staff/royalty": "staff", "/admin-staff/gallery": "staff", "/admin-staff/noticeboard": "staff", "/admin-staff/settings": "staff",
	"/teacher/dashboard": "teacher", "/teacher/my-class": "teacher", "/teacher/attendance": "teacher", "/teacher/ca": "teacher", "/teacher/ca-review": "teacher",
	"/teacher/result-prep": "teacher", "/teacher/publish-results": "teacher", "/teacher/score-entry": "teacher", "/teacher/noticeboard": "teacher", "/teacher/settings": "teacher",
	"/student/dashboard": "student", "/student/attendance": "student", "/student/result": "student", "/student/payment": "student", "/student/payment-history": "student",
	"/student/timetable": "student", "/student/noticeboard": "student", "/student/settings": "student",
	"/parent/dashboard": "parent", "/parent/children": "parent", "/parent/result": "parent", "/parent/news": "parent", "/parent/noticeboard": "parent",
}

// portalMenus is the sidebar for each role.
var portalMenus = map[string][][2]string{
	"admin":   {{"Dashboard", "dashboard"}, {"Onboard", "onboard"}, {"Students", "students"}, {"Pending Registrations", "pending-students"}, {"Parents", "parents"}, {"Teachers", "teachers"}, {"Classes", "classes"}, {"Academic Sessions", "academic-sessions"}, {"Fee Structures", "fees"}, {"Payments", "payments"}, {"Attendance History", "attendance-history"}, {"Promotion", "promotion"}, {"Archived Students", "graduated-students"}, {"Emails", "emails"}, {"Visitor Feedback", "feedback"}, {"Royalty Showcase", "royalty"}, {"School Gallery", "gallery"}, {"Notification Queue", "notification-queue"}, {"Noticeboard", "noticeboard"}, {"Settings", "settings"}},
	"staff":   {{"Dashboard", "dashboard"}, {"Pending Registrations", "pending-students"}, {"Attendance History", "attendance-history"}, {"Classes", "classes"}, {"Promotion", "promotion"}, {"Archived Students", "graduated-students"}, {"Noticeboard", "noticeboard"}, {"Settings", "settings"}},
	"teacher": {{"Dashboard", "dashboard"}, {"My Class", "dashboard?view=my-class"}, {"Attendance", "dashboard?view=attendance"}, {"Class CA Review", "dashboard?view=ca-review"}, {"Publish Results", "dashboard?view=publish-results"}, {"Score Entry", "score-entry"}, {"Noticeboard", "noticeboard"}, {"Settings", "settings"}},
	"student": {{"Dashboard", "dashboard"}, {"My Attendance", "dashboard?view=attendance"}, {"My Results", "result"}, {"Make Payment", "payment"}, {"Payment History", "payment-history"}, {"Timetable", "timetable"}, {"Noticeboard", "noticeboard"}, {"Settings", "settings"}},
	"parent":  {{"Dashboard", "dashboard"}, {"My Children", "children"}, {"Child Results", "result"}, {"Noticeboard", "noticeboard"}},
}

// portalPageFor decides what a portal request shows: a server-rendered template, or the
// workspace template plus the ES module that drives it. `view` is the ?view= or ?tab=
// parameter the sidebar uses for pages that share /dashboard.
func portalPageFor(path, view, role string) (file, module string) {
	onDashboard := strings.HasSuffix(path, "/dashboard")
	onSettings := strings.HasSuffix(path, "/settings")
	switch {
	case path == "/student/attendance", role == "student" && onDashboard && view == "attendance":
		return "workspace", "student-attendance"
	case path == "/teacher/my-class", role == "teacher" && onDashboard && view == "my-class":
		return "workspace", "teacher-my-class"
	case path == "/teacher/attendance", role == "teacher" && onDashboard && view == "attendance":
		return "workspace", "teacher-attendance"
	case path == "/teacher/ca", role == "teacher" && onDashboard && view == "ca":
		return "workspace", "teacher-ca"
	case path == "/teacher/ca-review", role == "teacher" && onDashboard && view == "ca-review":
		return "workspace", "teacher-ca-review"
	case path == "/teacher/result-prep", role == "teacher" && onDashboard && view == "result-prep":
		return "workspace", "teacher-result-prep"
	case path == "/teacher/publish-results", role == "teacher" && onDashboard && view == "publish-results":
		return "workspace", "teacher-publish-results"
	case strings.HasSuffix(path, "/noticeboard"), path == "/parent/news", (onDashboard || onSettings) && view == "noticeboard":
		return "workspace", "noticeboard"
	case onDashboard, path == "/parent/children":
		return "dashboard-" + role, "dashboard"
	case path == "/admin/emails":
		return "workspace", "emails"
	case path == "/admin/feedback":
		return "workspace", "visitor-feedback"
	case path == "/admin/royalty", path == "/admin-staff/royalty":
		return "workspace", "royalty-manager"
	case path == "/admin/gallery", path == "/admin-staff/gallery":
		return "workspace", "gallery-manager"
	case path == "/admin/notification-queue":
		return "workspace", "notification-queue"
	case strings.HasSuffix(path, "/promotion"):
		return "workspace", "promotion"
	case strings.HasSuffix(path, "/graduated-students"):
		return "workspace", "archive"
	case path == "/student/payment":
		return "workspace", "make-payment"
	case path == "/student/payment-history", path == "/admin/payments":
		return "workspace", "payment-history"
	case path == "/admin/onboard", path == "/admin/registration":
		return "workspace", "account-registration"
	case path == "/admin/students":
		return "workspace", "directory-student"
	case path == "/admin/parents":
		return "workspace", "directory-parent"
	case path == "/admin/teachers", path == "/admin/attendance":
		return "workspace", "directory-teacher"
	case path == "/admin/results", path == "/admin-staff/result-entry":
		return "workspace", "result-review"
	case strings.HasSuffix(path, "/attendance-history"):
		return "workspace", "attendance-history"
	case strings.HasSuffix(path, "/classes"):
		return "workspace", "classes"
	case strings.HasSuffix(path, "/pending-students"):
		return "workspace", "pending-registrations"
	case path == "/admin/fees":
		return "workspace", "fees"
	case path == "/admin/academic-sessions":
		return "workspace", "academic-sessions"
	case strings.HasSuffix(path, "/result"):
		return "workspace", "results"
	case onSettings:
		return "workspace", "settings"
	case path == "/teacher/score-entry":
		return "workspace", "score-entry"
	case path == "/student/timetable":
		return "timetable", ""
	}
	return "workspace", "news"
}

// buildPortalMenu resolves the sidebar links and which of them is current.
func buildPortalMenu(role, prefix, path, view, userID string, badge interface{}) []portalMenuItem {
	entries := portalMenus[role]
	if role == "staff" {
		// Admin-staff accounts also manage the public media pages. Both kinds
		// (the env office account and Admin Staff employees) carry role
		// "staff"; teachers never do, so the role alone decides.
		entries = make([][2]string, 0, len(portalMenus[role])+2)
		for _, entry := range portalMenus[role] {
			if entry[1] == "noticeboard" {
				entries = append(entries, [2]string{"Royalty Showcase", "royalty"}, [2]string{"School Gallery", "gallery"})
			}
			entries = append(entries, entry)
		}
	}
	items := make([]portalMenuItem, 0, len(entries))
	for _, entry := range entries {
		label, target := entry[0], entry[1]
		item := portalMenuItem{Label: label, Href: "/" + prefix + "/" + target}
		if base, query, hasQuery := strings.Cut(target, "?"); hasQuery {
			values, _ := url.ParseQuery(query)
			item.Current = strings.HasSuffix(path, "/"+base) && view == values.Get("view")
		} else {
			item.Current = path == "/"+prefix+"/"+target ||
				(path == "/admin/attendance" && target == "teachers") ||
				(path == "/admin/registration" && target == "onboard")
		}
		if target == "feedback" && badge != nil && fmt.Sprint(badge) != "0" {
			item.Badge = badge
		}
		items = append(items, item)
	}
	// Sort the final role-specific menu, including dynamically added entries.
	// Sort only this request's items, never the shared portalMenus definitions.
	// Labels (not URLs or badge counts) determine the visible A–Z order.
	sort.SliceStable(items, func(i, j int) bool {
		return strings.ToLower(items[i].Label) < strings.ToLower(items[j].Label)
	})
	return items
}

func cleanRoutePath(path string) string {
	clean := strings.TrimRight(path, "/")
	if clean == "" {
		return "/"
	}
	return clean
}

// templateFuncs are the helpers pages may call. None of them produce unescaped HTML.
var templateFuncs = template.FuncMap{
	"naira": formatNaira,
	"unavailable": func(v interface{}) interface{} {
		if v == nil {
			return "Unavailable"
		}
		return v
	},
	"dash": func(v interface{}) interface{} {
		if v == nil {
			return "—"
		}
		return v
	},
	"percent":             clampPercent,
	"parentSelectedChild": parentSelectedChild,
}

// formatNaira matches Intl.NumberFormat('en-NG', {style:'currency', currency:'NGN'}).
func formatNaira(value interface{}) string {
	var amount float64
	switch v := value.(type) {
	case nil:
		return "Unavailable"
	case float64:
		amount = v
	case float32:
		amount = float64(v)
	case int:
		amount = float64(v)
	case int64:
		amount = float64(v)
	default:
		parsed, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil {
			return "Unavailable"
		}
		amount = parsed
	}
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}
	whole, fraction, _ := strings.Cut(strconv.FormatFloat(amount, 'f', 2, 64), ".")
	var grouped strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return sign + "₦" + grouped.String() + "." + fraction
}

// parentSelectedChild is the child a parent's dashboard is showing: the one the handler
// chose, or the first linked child.
func parentSelectedChild(page map[string]interface{}) int {
	if id, ok := page["SelectedChildID"].(int); ok && id != 0 {
		return id
	}
	children := reflect.ValueOf(page["Children"])
	if children.Kind() == reflect.Slice && children.Len() > 0 {
		if field := children.Index(0).FieldByName("ID"); field.IsValid() && field.CanInt() {
			return int(field.Int())
		}
	}
	return 0
}

func clampPercent(value interface{}) string {
	parsed, err := strconv.ParseFloat(fmt.Sprint(value), 64)
	if err != nil || parsed < 0 {
		return "0"
	}
	if parsed > 100 {
		parsed = 100
	}
	return strconv.FormatFloat(parsed, 'f', -1, 64)
}

// templateRoot finds frontend/templates. TEMPLATE_DIR wins, then the sibling of
// STATIC_DIR (which the deployment already sets), then the usual run locations.
func templateRoot() (string, error) {
	var candidates []string
	if dir := os.Getenv("TEMPLATE_DIR"); dir != "" {
		candidates = append(candidates, dir)
	}
	if dir := os.Getenv("STATIC_DIR"); dir != "" {
		candidates = append(candidates, filepath.Join(dir, "..", "templates"))
	}
	candidates = append(candidates, "../frontend/templates", "../../frontend/templates", "frontend/templates")
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "..", "frontend", "templates"))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "layouts", "base.html")); err == nil && !info.IsDir() {
			return dir, nil
		}
	}
	return "", fmt.Errorf("frontend templates not found (searched %v)", candidates)
}

var (
	pageTemplatesMu    sync.Mutex
	pageTemplatesCache map[string]*template.Template
	pageTemplatesRoot  string
)

// loadPageTemplates parses every page once, each in its own clone of the shared layout,
// so that every page can define "content" without colliding with another.
func loadPageTemplates() (map[string]*template.Template, error) {
	root, err := templateRoot()
	if err != nil {
		return nil, err
	}
	pageTemplatesMu.Lock()
	defer pageTemplatesMu.Unlock()
	if pageTemplatesCache != nil && pageTemplatesRoot == root && !debugEnabled() {
		return pageTemplatesCache, nil
	}
	components, err := filepath.Glob(filepath.Join(root, "components", "*.html"))
	if err != nil {
		return nil, err
	}
	shared := append([]string{filepath.Join(root, "layouts", "base.html")}, components...)
	base, err := template.New("").Funcs(templateFuncs).ParseFiles(shared...)
	if err != nil {
		return nil, fmt.Errorf("parse shared templates: %w", err)
	}
	pages := map[string]*template.Template{}
	for _, area := range []string{"public", "portal"} {
		files, err := filepath.Glob(filepath.Join(root, "pages", area, "*.html"))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			clone, err := base.Clone()
			if err != nil {
				return nil, err
			}
			parsed, err := clone.ParseFiles(filepath.Join(root, "layouts", area+".html"), file)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", file, err)
			}
			pages[area+"/"+strings.TrimSuffix(filepath.Base(file), ".html")] = parsed
		}
	}
	pageTemplatesCache, pageTemplatesRoot = pages, root
	return pages, nil
}

// ValidateFrontend fails if a page cannot be served, so a broken deploy stops at
// startup and the platform keeps the previous instance, instead of serving 500s.
func ValidateFrontend() error {
	pages, err := loadPageTemplates()
	if err != nil {
		return err
	}
	var missing []string
	for _, page := range publicPages {
		if pages["public/"+page.File] == nil {
			missing = append(missing, "public/"+page.File)
		}
	}
	for path, role := range portalRoutes {
		file, _ := portalPageFor(path, "", role)
		if pages["portal/"+file] == nil {
			missing = append(missing, "portal/"+file)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("frontend templates missing: %s", strings.Join(missing, ", "))
	}
	return nil
}

func allowlisted(data map[string]interface{}, fields []string, into map[string]interface{}) map[string]interface{} {
	for _, key := range fields {
		if value, ok := data[key]; ok {
			into[key] = value
		}
	}
	return into
}

// writePage executes a page into a buffer first, so a template failure produces a clean
// error response rather than half a page.
func writePage(w http.ResponseWriter, key string, view frontendView) {
	writePageWithStatus(w, http.StatusOK, key, view)
}

func writePageWithStatus(w http.ResponseWriter, status int, key string, view frontendView) {
	pages, err := loadPageTemplates()
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Frontend templates unavailable", err)
		return
	}
	page := pages[key]
	if page == nil {
		writePageError(w, http.StatusInternalServerError, "Frontend template missing", errors.New(key))
		return
	}
	view.Year = time.Now().Year()
	if view.ContactMailto == "" {
		view.ContactMailto = template.URL("mailto:" + url.PathEscape(helpers.PublicContactEmail()))
	}
	var output bytes.Buffer
	if err := page.ExecuteTemplate(&output, "base", view); err != nil {
		writePageError(w, http.StatusInternalServerError, "Frontend template failed: "+key, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	_, _ = w.Write(output.Bytes())
}

// NotFound renders a branded HTML 404 page for browser requests and JSON/plain 404
// for API or missing static asset paths.
func (h *PageHandler) NotFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/static/") {
		http.NotFound(w, r)
		return
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
		writeJSONError(w, http.StatusNotFound, "Not found")
		return
	}
	page := map[string]interface{}{"Path": r.URL.Path, "Title": "Page Not Found", "ContactEmail": helpers.PublicContactEmail()}
	meta := pageMeta{Title: "Page Not Found", Description: "The requested page could not be found."}
	writePageWithStatus(w, http.StatusNotFound, "public/404", frontendView{Page: page, Meta: meta, PageID: "404", Entry: "public"})
}

// renderPublicPage serves a public page. The existing handler has already loaded the
// page's data; no new database query or authentication path is added.
func renderPublicPage(w http.ResponseWriter, r *http.Request, data map[string]interface{}) bool {
	clean := cleanRoutePath(r.URL.Path)
	entry, ok := publicPages[clean]
	if !ok {
		return false
	}
	page := allowlisted(data, publicPageFields, map[string]interface{}{"Path": r.URL.Path, "ContactEmail": helpers.PublicContactEmail()})
	title := entry.Title
	if title == "" {
		title = fmt.Sprint(page["Title"])
	}
	meta := pageMeta{Title: title, Description: entry.Description}
	if entry.Description != "" {
		canonical := clean
		if clean == "/register" {
			canonical = "/apply"
		}
		meta.Canonical = canonicalBaseURL + canonical
	}
	writePage(w, "public/"+entry.File, frontendView{Page: page, Meta: meta, PageID: entry.File, Entry: "public"})
	return true
}

// renderPortalPage serves a signed-in page for the role its route belongs to.
func renderPortalPage(w http.ResponseWriter, r *http.Request, data map[string]interface{}) bool {
	clean := cleanRoutePath(r.URL.Path)
	expected, ok := portalRoutes[clean]
	if !ok {
		return false
	}
	role, authenticated := middleware.RoleFromContext(r)
	if !authenticated {
		if contextRole, ok := data["Role"].(string); ok && contextRole != "" {
			role, authenticated = contextRole, true
		}
	}
	normalized := helpers.NormalizeRole(role)
	if normalized == "" {
		normalized = strings.ToLower(strings.TrimSpace(role))
	}
	if !authenticated || normalized != expected {
		return false
	}
	page := allowlisted(data, portalPageFields, map[string]interface{}{"Path": r.URL.Path, "Role": role})
	if role == "admin" || role == "staff" {
		_, supported := currentAdminAccount(r)
		page["OfficeSettingsAvailable"] = supported
	}
	// Only the fields the account UI needs, not whole database models.
	if student, ok := data["Student"].(models.Student); ok {
		page["Student"] = map[string]interface{}{"id": student.ID, "full_name": student.FullName, "phone_number": student.PhoneNumber, "email": student.Email, "reg_number": student.RegNumber, "class": student.Class}
	}
	if teacher, ok := data["Teacher"].(models.Teacher); ok {
		page["Teacher"] = map[string]interface{}{"full_name": teacher.FullName, "employee_number": teacher.EmployeeNumber, "subject": teacher.Subject, "employee_role": teacher.EmployeeRole, "is_present": teacher.IsPresent}
	}
	query := r.URL.Query()
	view := query.Get("view")
	if view == "" {
		view = query.Get("tab")
	}
	prefix := expected
	if expected == "staff" {
		prefix = "admin-staff"
	}
	file, module := portalPageFor(clean, view, expected)
	avatar, _ := page["ProfileAvatar"].(string)
	menuUserID, _ := middleware.UserIDFromContext(r)
	writePage(w, "portal/"+file, frontendView{
		Page:   page,
		Meta:   pageMeta{Title: fmt.Sprint(page["Title"])},
		PageID: file,
		Module: module,
		Entry:  "portal",
		Portal: portalShell{Prefix: prefix, Avatar: avatar, Menu: buildPortalMenu(expected, prefix, clean, view, menuUserID, page["NewFeedbackCount"])},
	})
	return true
}
