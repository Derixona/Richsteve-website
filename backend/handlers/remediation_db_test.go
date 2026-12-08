package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/mux"
	_ "github.com/jackc/pgx/v5/stdlib"

	"school-backend/database"
	"school-backend/helpers"
	"school-backend/internal/testdb"
	"school-backend/middleware"
)

// These run the remediation's SQL for real: every migration, then the flows, on a
// throwaway schema. They are skipped unless pointed at a disposable database
// (docs/testing/SAFE_DATABASE_TESTING.md). Mail is always a local stub.
const remediationDSNVar = "RCCU_AUDIT_TEST_DATABASE_URL"

func migratedDB(t *testing.T) *sql.DB { return migratedDBThrough(t, "") }

func migratedDBThrough(t *testing.T, target string) *sql.DB {
	t.Helper()
	dsn := testdb.Destructive(t, remediationDSNVar)
	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close() })
	schema := fmt.Sprintf("rem_%d", time.Now().UnixNano())
	if _, err := control.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = control.Exec("DROP SCHEMA " + schema + " CASCADE") })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.RunMigrationsUpTo(db, target); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	return db
}

func insertPendingStudent(t *testing.T, db *sql.DB, email string) int {
	t.Helper()
	var id int
	err := db.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, session, user_name, password_hashed, status, role,
		                      guardian_name, guardian_email, guardian_phone, guardian_relationship)
		VALUES ('Ada Okoro', $1::varchar, 'REG-' || $1::varchar, 'Primary 1', '2026/2027', $1::varchar, 'sealed', 'pending', 'student',
		        'G', 'g@example.com', '0803', 'Parent/Guardian') RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("seed student: %v", err)
	}
	return id
}

func TestDBRoyaltySurvivesARestartAndKeepsHistory(t *testing.T) {
	db := migratedDB(t)
	first := NewRoyaltyHandler(db)
	for _, name := range []string{"Earlier Winner", "Current Winner"} {
		body := strings.ReplaceAll(publishBody(), "Ada", name)
		if rec := publishAs(t, first, "admin", body); rec.Code != http.StatusCreated {
			t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
		}
	}
	// A draft saved afterwards must not displace what is live.
	if rec := publishAs(t, first, "admin", `{"academic_session":"2027/2028","mr_name":"Draft Name"}`); rec.Code != http.StatusCreated {
		t.Fatalf("draft: %d %s", rec.Code, rec.Body.String())
	}

	// A new handler holds nothing from the old one: this is a server restart.
	restarted := NewRoyaltyHandler(db)
	rec := httptest.NewRecorder()
	restarted.GetCurrentRoyalty(rec, httptest.NewRequest(http.MethodGet, "/api/royalty/current", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "Current Winner") || !strings.Contains(body, `"coronation_date":"2026-12-01"`) {
		t.Fatalf("after restart: %s", body)
	}
	if strings.Contains(body, "Draft Name") {
		t.Fatalf("a draft reached the public: %s", body)
	}
	var rows int
	if err := db.QueryRow(`SELECT count(*) FROM school_royalty WHERE updated_by = 'admin'`).Scan(&rows); err != nil || rows != 3 {
		t.Fatalf("history rows = %d (%v), want 3 with the publisher recorded", rows, err)
	}
	// Publishing the second showcase withdrew the first: exactly one record
	// stays published, while every row remains as history.
	var published int
	if err := db.QueryRow(`SELECT count(*) FROM school_royalty WHERE is_published = TRUE`).Scan(&published); err != nil || published != 1 {
		t.Fatalf("published rows = %d (%v), want exactly 1", published, err)
	}
}

func TestDBPublishFailsLoudlyWhenTheTableIsMissing(t *testing.T) {
	db := migratedDB(t)
	if _, err := db.Exec(`DROP TABLE school_royalty`); err != nil {
		t.Fatal(err)
	}
	h := NewRoyaltyHandler(db)
	if rec := publishAs(t, h, "admin", publishBody()); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	rec := httptest.NewRecorder()
	h.GetCurrentRoyalty(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Ada") {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}

func approveAs(h *StudentRegistrationHandler, id int) *httptest.ResponseRecorder {
	s := fmt.Sprint(id)
	req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/registration/"+s+"/approve", nil), map[string]string{"id": s})
	rec := httptest.NewRecorder()
	h.ApproveStudent(rec, middleware.WithIdentity(req, "admin", "admin"))
	return rec
}

func TestDBRecordAdmissionDoesNotIssueStudentCredentials(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "ada@example.com")
	sent := sealTestMail(t)
	rec := approveAs(NewStudentRegistrationHandler(db), id)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No student login") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var status, hash string
	var first bool
	var tokens int
	if err := db.QueryRow(`SELECT status,password_hashed,is_first_login FROM students WHERE id=$1`, id).Scan(&status, &hash, &first); err != nil {
		t.Fatal(err)
	}
	if status != "active" || hash != "sealed" || first || len(*sent) != 0 {
		t.Fatal("record admission created a student login")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM account_activation_tokens WHERE role='student'`).Scan(&tokens); err != nil || tokens != 0 {
		t.Fatal("student activation issued", err)
	}
	if again := approveAs(NewStudentRegistrationHandler(db), id); again.Code != 404 {
		t.Fatal("record admitted twice")
	}
}

func TestDBConcurrentDeliveriesSendOnce(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "race@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_first_login = TRUE WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO admission_notifications (student_id) VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
	var sends atomic.Int32
	previous := sendAccountEmail
	sendAccountEmail = func(_, _, _ string) error {
		sends.Add(1)
		time.Sleep(100 * time.Millisecond)
		return nil
	}
	t.Cleanup(func() { sendAccountEmail = previous })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = deliverAdmissionCredentials(context.Background(), db, id)
		}()
	}
	wg.Wait()
	if got := sends.Load(); got != 1 {
		t.Fatalf("%d messages sent, want exactly 1", got)
	}
}

func TestDBWorkerRetriesDueRowsAndDrainsTheOutbox(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "due@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_first_login = TRUE WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO admission_notifications (student_id, status, attempts) VALUES ($1, 'failed', 1)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parent_email_outbox (dedupe_key, student_id, event_type, recipient_email, subject, body)
		VALUES ('k', $1, 'guardian_approval_notify', 'g@example.com', 's', 'b')`, id); err != nil {
		t.Fatal(err)
	}
	sent := sealTestMail(t)
	var guardian []string
	previous := sendGuardianEmail
	sendGuardianEmail = func(to, _, _ string) error { guardian = append(guardian, to); return nil }
	t.Cleanup(func() { sendGuardianEmail = previous })

	runNotificationPass(context.Background(), db)
	runNotificationPass(context.Background(), db)

	if len(*sent) != 0 || len(guardian) != 1 {
		t.Fatalf("two passes sent %d credentials and %d guardian messages; want zero student credentials and one guardian message", len(*sent), len(guardian))
	}
}

func TestDBPasswordResetEndToEnd(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	db := migratedDB(t)
	id := insertActivationTeacher(t, db, "reset@example.com")
	if _, err := db.Exec(`UPDATE teachers SET is_first_login = FALSE WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	userID := fmt.Sprint(id)
	if _, err := db.Exec(`INSERT INTO sessions (token, user_id, role, expires_at) VALUES ('other-device', $1, 'teacher', NOW() + INTERVAL '1 hour')`, userID); err != nil {
		t.Fatal(err)
	}
	mail := captureResetMail(t)
	h := newInlineResetHandler(db)

	if rec := httptest.NewRecorder(); func() bool {
		h.RequestReset(rec, forgotRequest(`{"email":"RESET@example.com"}`))
		return rec.Code != http.StatusOK
	}() {
		t.Fatal("request failed")
	}
	if len(*mail) != 1 {
		t.Fatalf("messages = %d", len(*mail))
	}
	_, after, _ := strings.Cut((*mail)[0].Body, "token=")
	token := strings.Fields(after)[0]

	var storedRaw int
	if err := db.QueryRow(`SELECT count(*) FROM password_reset_tokens WHERE token_hash = $1`, token).Scan(&storedRaw); err != nil || storedRaw != 0 {
		t.Fatalf("the raw token is in the database (%d, %v)", storedRaw, err)
	}

	complete := func(tok, pw string) int {
		rec := httptest.NewRecorder()
		h.CompleteReset(rec, completeRequest(fmt.Sprintf(`{"token":%q,"new_password":%q}`, tok, pw)))
		return rec.Code
	}
	if got := complete(token, "first-new-password"); got != http.StatusOK {
		t.Fatalf("first use: %d", got)
	}
	var hash string
	var sessions int
	if err := db.QueryRow(`SELECT password_hashed FROM teachers WHERE id = $1`, id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !helpers.CheckPasswordMatch(hash, "first-new-password") {
		t.Fatal("password not changed")
	}
	if err := db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id = $1`, userID).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions left: %d (%v)", sessions, err)
	}

	// Single use.
	if got := complete(token, "second-new-password"); got != http.StatusBadRequest {
		t.Fatalf("second use: %d", got)
	}
	// Expired.
	h.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"reset@example.com"}`))
	_, after, _ = strings.Cut((*mail)[1].Body, "token=")
	expiring := strings.Fields(after)[0]
	if _, err := db.Exec(`UPDATE password_reset_tokens SET expires_at = NOW() - INTERVAL '1 minute' WHERE token_hash = $1`, hashResetToken(expiring)); err != nil {
		t.Fatal(err)
	}
	if got := complete(expiring, "third-new-password"); got != http.StatusBadRequest {
		t.Fatalf("expired: %d", got)
	}
	// Superseded: an earlier link stops working when a newer one is issued.
	h.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"reset@example.com"}`))
	_, after, _ = strings.Cut((*mail)[2].Body, "token=")
	older := strings.Fields(after)[0]
	// Hourly limit: three issued, so a fourth sends nothing.
	h.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"reset@example.com"}`))
	if len(*mail) != 3 {
		t.Fatalf("hourly limit: %d messages", len(*mail))
	}
	if got := complete(older, "fourth-new-password"); got != http.StatusOK {
		t.Fatalf("latest link: %d", got)
	}
	// A pending applicant cannot use recovery to get around approval.
	insertPendingStudent(t, db, "pending@example.com")
	before := len(*mail)
	h.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"pending@example.com"}`))
	if len(*mail) != before {
		t.Fatal("a pending applicant was sent a reset link")
	}
}

func insertPayment(t *testing.T, db *sql.DB, studentID int, reference string) int {
	t.Helper()
	var id int
	err := db.QueryRow(`
		INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, fee_amount, payment_status, payment_reference, approval_status)
		VALUES ($1, 'R', 'Primary 1', 'Ada', 'Ada', 100, 100, 'success', $2, 'pending') RETURNING id`, studentID, reference).Scan(&id)
	if err != nil {
		t.Fatalf("seed payment: %v", err)
	}
	return id
}

// The history statement, on a real server, is the only proof its parameter types
// resolve: a mock accepts anything.
func TestDBPaymentDecisionsLeaveAnAppendOnlyHistory(t *testing.T) {
	db := migratedDB(t)
	sealTestMail(t)
	studentID := insertPendingStudent(t, db, "pay@example.com")
	paymentID := insertPayment(t, db, studentID, "REF-1")
	h := &PaymentHandler{DB: db}
	decide := func(body string) int {
		rec := httptest.NewRecorder()
		h.UpdatePaymentStatus(rec, approvalRequest(t, fmt.Sprint(paymentID), "admin", "admin", body))
		return rec.Code
	}
	if got := decide(`{"approval_status":"approved"}`); got != http.StatusOK {
		t.Fatalf("approve: %d", got)
	}
	if got := decide(`{"approval_status":"approved"}`); got != http.StatusOK {
		t.Fatalf("repeat: %d", got)
	}
	if got := decide(`{"approval_status":"rejected"}`); got != http.StatusConflict {
		t.Fatalf("overturn with no reason: %d", got)
	}
	if got := decide(`{"approval_status":"rejected","reason":"duplicate bank transfer"}`); got != http.StatusOK {
		t.Fatalf("overturn with reason: %d", got)
	}
	rows, err := db.Query(`SELECT previous_status, new_status, decided_by, reason FROM payment_approval_events WHERE payment_id = $1 ORDER BY id`, paymentID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var history []string
	for rows.Next() {
		var a, b, c, d string
		if err := rows.Scan(&a, &b, &c, &d); err != nil {
			t.Fatal(err)
		}
		history = append(history, a+">"+b+":"+c+":"+d)
	}
	want := []string{"pending>approved:admin:", "approved>rejected:admin:duplicate bank transfer"}
	if strings.Join(history, "|") != strings.Join(want, "|") {
		t.Fatalf("history = %v, want %v", history, want)
	}
	if _, err := db.Exec(`UPDATE payment_approval_events SET reason = 'x'`); err == nil {
		t.Fatal("the history could be edited")
	}
	if _, err := db.Exec(`DELETE FROM payment_approval_events`); err == nil {
		t.Fatal("the history could be deleted")
	}
}

func TestDBDeletingAStudentCannotDestroyTheLedger(t *testing.T) {
	db := migratedDB(t)
	withPayment := insertPendingStudent(t, db, "ledger@example.com")
	insertPayment(t, db, withPayment, "REF-2")
	if _, err := db.Exec(`DELETE FROM students WHERE id = $1`, withPayment); err == nil {
		t.Fatal("a student with payments was deleted")
	}
	var payments int
	if err := db.QueryRow(`SELECT count(*) FROM payments WHERE student_id = $1`, withPayment).Scan(&payments); err != nil || payments != 1 {
		t.Fatalf("payments = %d (%v)", payments, err)
	}
	// Rejecting an application must still work: it has no such records.
	plain := insertPendingStudent(t, db, "plain@example.com")
	h := NewStudentRegistrationHandler(db)
	s := fmt.Sprint(plain)
	req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/registration/"+s+"/reject", nil), map[string]string{"id": s})
	rec := httptest.NewRecorder()
	h.RejectStudent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reject: %d %s", rec.Code, rec.Body.String())
	}
	var fk string
	if err := db.QueryRow(`SELECT confdeltype::text FROM pg_constraint WHERE conrelid = 'results'::regclass AND confrelid = 'students'::regclass AND contype = 'f'`).Scan(&fk); err != nil || fk != "r" {
		t.Fatalf("results FK = %q (%v), want RESTRICT", fk, err)
	}
	if err := db.QueryRow(`SELECT confdeltype::text FROM pg_constraint WHERE conrelid = 'parent_children'::regclass AND confrelid = 'students'::regclass AND contype = 'f'`).Scan(&fk); err != nil || fk != "c" {
		t.Fatalf("parent link FK = %q (%v), want CASCADE kept", fk, err)
	}
}

func TestDBLegacyDocumentsAreRetainedWithoutReenablingStudentUploads(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db := migratedDB(t)
	if err := os.MkdirAll(filepath.Join(root, "documents"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "documents", "legacy-result.pdf")
	if err := os.WriteFile(path, testPDF, 0600); err != nil {
		t.Fatal(err)
	}
	id := insertPendingStudent(t, db, "legacy-file@example.com")
	if _, err := db.Exec(`UPDATE students SET academic_result_path='/static/uploads/documents/legacy-result.pdf' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"admin", "staff", "teacher", "parent", "student"} {
		// Upload tombstones neither parse the bytes nor alter legacy stored files.
		w := httptest.NewRecorder()
		r := middleware.WithIdentity(httptest.NewRequest("POST", "/student/avatar", strings.NewReader("replacement")), "u", role)
		(&AdminSettingsHandler{DB: db}).UpdateStudentAvatar(w, r)
		if w.Code != 410 {
			t.Fatalf("%s upload: %d", role, w.Code)
		}
		doc := httptest.NewRecorder()
		req := mux.SetURLVars(httptest.NewRequest("GET", fmt.Sprintf("/registration/%d/document", id), nil), map[string]string{"id": fmt.Sprint(id)})
		(&AdmissionDocumentHandler{DB: db, UploadDir: root}).ServeDocument(doc, middleware.WithIdentity(req, "u", role))
		want := 403
		if role == "admin" || role == "staff" {
			want = 200
		}
		if doc.Code != want {
			t.Fatalf("legacy document %s: %d", role, doc.Code)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(testPDF) {
		t.Fatal("existing file changed", err)
	}
	var stored string
	if err := db.QueryRow(`SELECT academic_result_path FROM students WHERE id=$1`, id).Scan(&stored); err != nil || stored != "/static/uploads/documents/legacy-result.pdf" {
		t.Fatal("existing file reference changed", err)
	}
}

func TestDBGalleryRoundTrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db := migratedDB(t)
	h := NewGalleryHandler(db)
	rec := httptest.NewRecorder()
	h.CreateGalleryItem(rec, galleryUpload(t, "admin", "Sports Day", testPNG, "p.png"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var stored string
	if err := db.QueryRow(`SELECT photo_path FROM gallery_items`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	file := stored[strings.LastIndex(stored, "/")+1:]
	serve := func(name string) int {
		r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/gallery/photo/"+name, nil), map[string]string{"file": name})
		w := httptest.NewRecorder()
		h.ServeGalleryPhoto(w, r)
		return w.Code
	}
	if got := serve(file); got != http.StatusOK {
		t.Fatalf("serve: %d", got)
	}
	if got := serve("gallery_unknown.png"); got != http.StatusNotFound {
		t.Fatalf("unknown: %d", got)
	}
}

// ---- Phase 31.34 -------------------------------------------------------------

func TestDBLinkedParentReceivesNoStudentCredential(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "kid@example.com")
	sent := sealTestMail(t)
	var parent int
	if err := db.QueryRow(`INSERT INTO parents(full_name,email,user_name,password_hashed,is_first_login,role,status,is_active) VALUES('P','parent@example.com','parent@example.com','parents-own-hash',FALSE,'parent','active',TRUE) RETURNING id`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parent_children(parent_id,student_id,verification_status) VALUES($1,$2,'verified')`, parent, id); err != nil {
		t.Fatal(err)
	}
	if rec := approveAs(NewStudentRegistrationHandler(db), id); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if len(*sent) != 0 {
		t.Fatal("student credentials were emailed")
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hashed FROM parents WHERE id=$1`, parent).Scan(&hash); err != nil || hash != "parents-own-hash" {
		t.Fatal("parent credentials changed", err)
	}
	var tokens int
	if err := db.QueryRow(`SELECT COUNT(*) FROM account_activation_tokens WHERE role='student'`).Scan(&tokens); err != nil || tokens != 0 {
		t.Fatal("student token issued", err)
	}
}

func activate(h *AccountActivationHandler, token, password string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.CompleteActivation(rec, activateRequest(fmt.Sprintf(`{"token":%q,"new_password":%q}`, token, password)))
	return rec
}

func TestDBRetiredStudentActivationCannotIssueLogin(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "journey@example.com")
	if _, err := db.Exec(`UPDATE students SET status='active' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	link, err := issueActivationLink(context.Background(), tx, helpers.RoleStudent, fmt.Sprint(id), "legacy-test")
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	token := activationTokenFrom(t, link)
	if rec := activate(NewAccountActivationHandler(db), token, "chosen-password-1"); rec.Code != 410 {
		t.Fatalf("legacy student activation: %d %s", rec.Code, rec.Body.String())
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id=$1`, id).Scan(&hash); err != nil || hash != "sealed" {
		t.Fatal("retired student account changed", err)
	}
}

func TestDBExpiredSupersededAndConcurrentLinks(t *testing.T) {
	db := migratedDB(t)
	id := insertActivationTeacher(t, db, "links@example.com")
	if _, err := db.Exec(`UPDATE teachers SET is_first_login = TRUE WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	mint := func() string {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		link, err := issueActivationLink(context.Background(), tx, helpers.RoleTeacher, fmt.Sprint(id), "test")
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return activationTokenFrom(t, link)
	}
	h := NewAccountActivationHandler(db)

	expired := mint()
	if _, err := db.Exec(`UPDATE account_activation_tokens SET expires_at = NOW() - INTERVAL '1 minute' WHERE token_hash = $1`, hashResetToken(expired)); err != nil {
		t.Fatal(err)
	}
	if rec := activate(h, expired, "chosen-password-1"); rec.Code != http.StatusBadRequest {
		t.Fatalf("expired: %d", rec.Code)
	}
	older := mint()
	newer := mint()
	if rec := activate(h, older, "chosen-password-1"); rec.Code != http.StatusBadRequest {
		t.Fatalf("superseded: %d", rec.Code)
	}

	// Eight simultaneous uses of one link: exactly one wins.
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if rec := activate(h, newer, fmt.Sprintf("chosen-password-%d", i)); rec.Code == http.StatusOK {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("%d simultaneous activations succeeded, want 1", got)
	}
}

// Existing hashes/files are retained; student login is still disabled at the router.
func TestDBLegacyCredentialsRemainStoredAndParentsCanRecover(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "existing@example.com")
	existing, err := helpers.HashPassword("emailed-otp-from-before")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_first_login = TRUE, password_hashed = $1 WHERE id = $2`, existing, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role, is_first_login, status)
		VALUES ('P', '0803', 'oldparent@example.com', 'oldparent@example.com', $1, 'parent', TRUE, 'pending_activation')`, existing); err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id = $1`, id).Scan(&hash); err != nil || !helpers.CheckPasswordMatch(hash, "emailed-otp-from-before") {
		t.Fatalf("the migrations changed an existing credential: %v", err)
	}
	// An older parent whose status never became active can still recover by email.
	mail := captureResetMail(t)
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	reset := newInlineResetHandler(db)
	reset.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"oldparent@example.com"}`))
	if len(*mail) != 1 {
		t.Fatalf("recovery mails: %d", len(*mail))
	}
}

func TestDBParentChoosesPasswordWithoutStudentLink(t *testing.T) {
	db := migratedDB(t)
	child := insertPendingStudent(t, db, "child@example.com")
	sent := sealTestMail(t)
	body := `{"full_name":"Pat Parent","phone_number":"08031234567","password":"Parents!2026Aa","confirm_password":"Parents!2026Aa"}`
	w := httptest.NewRecorder()
	(&ParentHandler{DB: db}).SelfRegister(w, httptest.NewRequest("POST", "/register", strings.NewReader(body)))
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var hash, status string
	var parent int
	var active bool
	if err := db.QueryRow(`SELECT id,password_hashed,status,is_active FROM parents WHERE phone_login='+2348031234567'`).Scan(&parent, &hash, &status, &active); err != nil {
		t.Fatal(err)
	}
	if !active || status != "active" || !helpers.CheckPasswordMatch(hash, "Parents!2026Aa") || len(*sent) != 0 {
		t.Fatal("parent signup did not use chosen password without student credentials")
	}
	var links int
	if err := db.QueryRow(`SELECT COUNT(*) FROM parent_children WHERE parent_id=$1`, parent).Scan(&links); err != nil || links != 0 {
		t.Fatal("signup guessed a child link", err)
	}
	var childHash string
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id=$1`, child).Scan(&childHash); err != nil || childHash != "sealed" {
		t.Fatal("parent signup touched the child", err)
	}
}

func queueOutbox(t *testing.T, db *sql.DB, key string, age string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO parent_email_outbox (dedupe_key, event_type, recipient_email, subject, body, created_at)
		VALUES ($1, 'guardian_approval_notify', $1 || '@example.com', 's', 'b', NOW() - $2::interval)`, key, age); err != nil {
		t.Fatal(err)
	}
}

func guardianCapture(t *testing.T) *[]string {
	t.Helper()
	var mu sync.Mutex
	got := &[]string{}
	previous := sendGuardianEmail
	sendGuardianEmail = func(to, _, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		*got = append(*got, to)
		return nil
	}
	t.Cleanup(func() { sendGuardianEmail = previous })
	return got
}

// The release safety issue: rows that existed when 036 runs are held, however new.
func TestDBBacklogIsHeldByTheMigrationAndNeverSentUnreviewed(t *testing.T) {
	dsn := testdb.Destructive(t, remediationDSNVar)
	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	schema := fmt.Sprintf("rem_%d", time.Now().UnixNano())
	if _, err := control.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer control.Exec("DROP SCHEMA " + schema + " CASCADE") //nolint:errcheck
	u, _ := url.Parse(dsn)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.RunMigrationsUpTo(db, "035"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"old-a", "old-b", "old-c"} {
		if _, err := db.Exec(`INSERT INTO parent_email_outbox (dedupe_key, event_type, recipient_email, subject, body)
			VALUES ($1, 'guardian_approval_notify', $1 || '@example.com', 's', 'b')`, key); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	queueOutbox(t, db, "new-a", "0 seconds")

	got := guardianCapture(t)
	runNotificationPass(context.Background(), db)
	runNotificationPass(context.Background(), db) // a restart changes nothing: the state is in the row
	if strings.Join(*got, ",") != "new-a@example.com" {
		t.Fatalf("sent %v; only the new message should go", *got)
	}
	count := func(where string) int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM parent_email_outbox WHERE ` + where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(`release_state = 'held'`) != 3 {
		t.Fatal("the backlog is not held")
	}

	// The admin decides. Nothing is deleted either way.
	h := NewNotificationOutboxHandler(db)
	list := httptest.NewRecorder()
	h.ListForReview(list, middleware.WithIdentity(httptest.NewRequest(http.MethodGet, "/", nil), "admin", "admin"))
	if !strings.Contains(list.Body.String(), "old-a@example.com") {
		t.Fatalf("queue: %s", list.Body.String())
	}
	var ids = map[string]int64{}
	for _, key := range []string{"old-a", "old-b"} {
		var id int64
		if err := db.QueryRow(`SELECT id FROM parent_email_outbox WHERE dedupe_key = $1`, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[key] = id
	}
	decide := func(key, action string) int {
		req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/", nil), map[string]string{"id": fmt.Sprint(ids[key]), "action": action})
		rec := httptest.NewRecorder()
		h.Decide(rec, middleware.WithIdentity(req, "admin", "admin"))
		return rec.Code
	}
	if decide("old-a", "suppress") != http.StatusOK || decide("old-b", "release") != http.StatusOK {
		t.Fatal("decisions refused")
	}
	if decide("old-a", "release") != http.StatusNotFound {
		t.Fatal("a suppressed message was released")
	}
	runNotificationPass(context.Background(), db)
	if strings.Join(*got, ",") != "new-a@example.com,old-b@example.com" {
		t.Fatalf("sent %v", *got)
	}
	if count(`TRUE`) != 4 {
		t.Fatal("a record was deleted")
	}
	var by string
	if err := db.QueryRow(`SELECT reviewed_by FROM parent_email_outbox WHERE dedupe_key = 'old-a'`).Scan(&by); err != nil || by != "admin" {
		t.Fatalf("reviewed_by = %q (%v)", by, err)
	}
	// Bulk suppress handles what remains, and a sent message cannot be un-sent.
	all := httptest.NewRecorder()
	h.DecideAllHeld(all, mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/", nil), "admin", "admin"), map[string]string{"action": "suppress"}))
	if !strings.Contains(all.Body.String(), `"count":1`) {
		t.Fatalf("bulk: %s", all.Body.String())
	}
	if decide("old-b", "suppress") != http.StatusNotFound {
		t.Fatal("a sent message accepted a decision")
	}
}

func TestDBStaleMessagesAreHeldNotSent(t *testing.T) {
	db := migratedDB(t)
	queueOutbox(t, db, "stale", "15 days")
	queueOutbox(t, db, "fresh", "1 day")
	got := guardianCapture(t)
	runNotificationPass(context.Background(), db)
	if strings.Join(*got, ",") != "fresh@example.com" {
		t.Fatalf("sent %v", *got)
	}
	var state, reason string
	if err := db.QueryRow(`SELECT release_state, hold_reason FROM parent_email_outbox WHERE dedupe_key = 'stale'`).Scan(&state, &reason); err != nil || state != "held" || reason == "" {
		t.Fatalf("stale: %s %q %v", state, reason, err)
	}
	// Once the admin releases it, age no longer holds it back.
	if _, err := db.Exec(`UPDATE parent_email_outbox SET release_state = 'released', reviewed_by = 'admin', reviewed_at = NOW() WHERE dedupe_key = 'stale'`); err != nil {
		t.Fatal(err)
	}
	runNotificationPass(context.Background(), db)
	if len(*got) != 2 {
		t.Fatalf("a reviewed message was held again: %v", *got)
	}
}

func TestDBConcurrentWorkersSendEachMessageOnce(t *testing.T) {
	db := migratedDB(t)
	for i := 0; i < 12; i++ {
		queueOutbox(t, db, fmt.Sprintf("m%d", i), "0 seconds")
	}
	var mu sync.Mutex
	counts := map[string]int{}
	previous := sendGuardianEmail
	sendGuardianEmail = func(to, _, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		counts[to]++
		return nil
	}
	t.Cleanup(func() { sendGuardianEmail = previous })
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runNotificationPass(context.Background(), db)
		}()
	}
	wg.Wait()
	runNotificationPass(context.Background(), db)
	if len(counts) != 12 {
		t.Fatalf("%d of 12 delivered", len(counts))
	}
	for to, n := range counts {
		if n != 1 {
			t.Errorf("%s received %d copies", to, n)
		}
	}
}

func TestDBProviderFailureBacksOffThenStopsAndCanBeRetried(t *testing.T) {
	db := migratedDB(t)
	queueOutbox(t, db, "unlucky", "0 seconds")
	calls := 0
	previous := sendGuardianEmail
	sendGuardianEmail = func(_, _, _ string) error { calls++; return fmt.Errorf("provider down") }
	t.Cleanup(func() { sendGuardianEmail = previous })

	runNotificationPass(context.Background(), db)
	runNotificationPass(context.Background(), db) // backing off: no second attempt yet
	if calls != 1 {
		t.Fatalf("%d attempts during back-off", calls)
	}
	// Run out the attempts.
	for i := 0; i < notificationMaxAttempts; i++ {
		if _, err := db.Exec(`UPDATE parent_email_outbox SET next_attempt_at = NOW() WHERE dedupe_key = 'unlucky'`); err != nil {
			t.Fatal(err)
		}
		runNotificationPass(context.Background(), db)
	}
	if calls != notificationMaxAttempts {
		t.Fatalf("%d attempts, want the limit of %d", calls, notificationMaxAttempts)
	}
	var status, lastError string
	if err := db.QueryRow(`SELECT status, last_error FROM parent_email_outbox WHERE dedupe_key = 'unlucky'`).Scan(&status, &lastError); err != nil || status != "failed" || lastError == "" {
		t.Fatalf("status=%s error=%q %v", status, lastError, err)
	}
	// It stays visible, and the admin can try again.
	list := httptest.NewRecorder()
	h := NewNotificationOutboxHandler(db)
	h.ListForReview(list, middleware.WithIdentity(httptest.NewRequest(http.MethodGet, "/", nil), "admin", "admin"))
	if !strings.Contains(list.Body.String(), "unlucky@example.com") {
		t.Fatalf("queue: %s", list.Body.String())
	}
	var id int64
	if err := db.QueryRow(`SELECT id FROM parent_email_outbox WHERE dedupe_key = 'unlucky'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/", nil), map[string]string{"id": fmt.Sprint(id), "action": "release"})
	rec := httptest.NewRecorder()
	h.Decide(rec, middleware.WithIdentity(req, "admin", "admin"))
	if rec.Code != http.StatusOK {
		t.Fatalf("retry: %d", rec.Code)
	}
	sendGuardianEmail = func(_, _, _ string) error { return nil }
	runNotificationPass(context.Background(), db)
	if err := db.QueryRow(`SELECT status FROM parent_email_outbox WHERE dedupe_key = 'unlucky'`).Scan(&status); err != nil || status != "sent" {
		t.Fatalf("after retry: %s %v", status, err)
	}
}

func TestDBAMailFailureDoesNotReverseAdmission(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "stays@example.com")
	failTestMail(t)
	approveAs(NewStudentRegistrationHandler(db), id)
	previous := sendGuardianEmail
	sendGuardianEmail = func(_, _, _ string) error { return fmt.Errorf("provider down") }
	t.Cleanup(func() { sendGuardianEmail = previous })
	runNotificationPass(context.Background(), db)
	var status string
	if err := db.QueryRow(`SELECT status FROM students WHERE id = $1`, id).Scan(&status); err != nil || status != "active" {
		t.Fatalf("status = %q (%v)", status, err)
	}
}

func TestDBUnpublishHidesTheRecordAndItsPhotographs(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	if err := os.MkdirAll(filepath.Join(root, "royalty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "royalty", "c.png"), testPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	db := migratedDB(t)
	h := NewRoyaltyHandler(db)
	saved := publishAs(t, h, "admin", publishBody())
	if saved.Code != http.StatusCreated {
		t.Fatalf("publish: %d", saved.Code)
	}
	var by string
	var at sql.NullTime
	var id int
	if err := db.QueryRow(`SELECT id, consent_confirmed_by, consent_confirmed_at FROM school_royalty`).Scan(&id, &by, &at); err != nil || by != "admin" || !at.Valid {
		t.Fatalf("consent record: %q %v %v", by, at, err)
	}
	photo := func() int {
		r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"file": "c.png"})
		w := httptest.NewRecorder()
		h.ServeRoyaltyPhoto(w, r)
		return w.Code
	}
	if photo() != http.StatusOK {
		t.Fatal("a published photograph is not served")
	}
	req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/", nil), map[string]string{"id": fmt.Sprint(id)})
	rec := httptest.NewRecorder()
	h.UnpublishRoyalty(rec, middleware.WithIdentity(req, "admin", "admin"))
	if rec.Code != http.StatusOK {
		t.Fatalf("unpublish: %d", rec.Code)
	}
	if photo() != http.StatusNotFound {
		t.Fatal("a withdrawn photograph is still public")
	}
	read := httptest.NewRecorder()
	h.GetCurrentRoyalty(read, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(read.Body.String(), "Ada") {
		t.Fatalf("a withdrawn winner is still public: %s", read.Body.String())
	}
	var rows int
	if err := db.QueryRow(`SELECT count(*) FROM school_royalty`).Scan(&rows); err != nil || rows != 1 {
		t.Fatal("the historical record was removed")
	}
	// Other roles cannot do any of this.
	denied := httptest.NewRecorder()
	h.UnpublishRoyalty(denied, middleware.WithIdentity(req, "x", "teacher"))
	listDenied := httptest.NewRecorder()
	h.ListRoyaltyRecords(listDenied, middleware.WithIdentity(req, "x", "teacher"))
	if denied.Code != http.StatusForbidden || listDenied.Code != http.StatusForbidden {
		t.Fatalf("teacher: %d %d", denied.Code, listDenied.Code)
	}
}

// RSA-041 and RSA-042: nothing ever set a link to verified, while most paths ignored the
// status. Now one rule holds everywhere: an unverified link grants nothing.
func TestDBAnUnverifiedLinkGrantsNothingAndTheOfficeCanVerifyIt(t *testing.T) {
	db := migratedDB(t)
	studentID := insertPendingStudent(t, db, "kid2@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_active = TRUE WHERE id = $1`, studentID); err != nil {
		t.Fatal(err)
	}
	var parentID int
	if err := db.QueryRow(`INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role)
		VALUES ('P', '0803', 'p2@example.com', 'p2@example.com', 'h', 'parent') RETURNING id`).Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parent_children (parent_id, student_id) VALUES ($1, $2)`, parentID, studentID); err != nil {
		t.Fatal(err)
	}
	pid, sid := fmt.Sprint(parentID), fmt.Sprint(studentID)
	asParent := func(r *http.Request) *http.Request { return middleware.WithIdentity(r, pid, "parent") }
	check := func(want bool) {
		t.Helper()
		if got := canAccessStudent(db, asParent(httptest.NewRequest(http.MethodGet, "/", nil)), sid); got != want {
			t.Errorf("canAccessStudent = %v, want %v", got, want)
		}
		avatar := &AvatarHandler{DB: db}
		if got, err := avatar.parentLinkedToStudent(pid, sid); err != nil || got != want {
			t.Errorf("parentLinkedToStudent = %v (%v), want %v", got, err, want)
		}
		children, err := (&PageHandler{DB: db}).linkedChildren(parentID)
		if err != nil || (len(children) == 1) != want {
			t.Errorf("dashboard children = %d (%v), want visible=%v", len(children), err, want)
		}
		req := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"id": pid})
		rec := httptest.NewRecorder()
		(&ParentHandler{DB: db}).GetParentChildren(rec, asParent(req))
		if strings.Contains(rec.Body.String(), "REG-") != want {
			t.Errorf("parent's child list: %s", rec.Body.String())
		}
	}
	check(false)

	// The office sees the pending link, and can confirm it.
	office := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"id": pid})
	rec := httptest.NewRecorder()
	(&ParentHandler{DB: db}).GetParentChildren(rec, middleware.WithIdentity(office, "admin", "admin"))
	if !strings.Contains(rec.Body.String(), "pending_verification") {
		t.Fatalf("office view: %s", rec.Body.String())
	}
	body := fmt.Sprintf(`{"parent_id":%d,"student_id":%d}`, parentID, studentID)
	denied := httptest.NewRecorder()
	(&ParentHandler{DB: db}).VerifyParentLink(denied, asParent(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))))
	if denied.Code != http.StatusForbidden {
		t.Fatalf("a parent verified their own link: %d", denied.Code)
	}
	verify := httptest.NewRecorder()
	(&ParentHandler{DB: db}).VerifyParentLink(verify, middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), "admin_staff", "staff"))
	if verify.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", verify.Code, verify.Body.String())
	}
	check(true)
	var by string
	var at sql.NullTime
	if err := db.QueryRow(`SELECT verified_by, verified_at FROM parent_children WHERE parent_id = $1`, parentID).Scan(&by, &at); err != nil || by != "admin_staff" || !at.Valid {
		t.Fatalf("audit: %q %v %v", by, at, err)
	}
}

func insertActivationTeacher(t *testing.T, db *sql.DB, email string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`INSERT INTO teachers(full_name,email,user_name,employee_number,password_hashed,is_first_login,role) VALUES('Test Teacher',$1,$1,$1,'sealed',TRUE,'teacher') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
