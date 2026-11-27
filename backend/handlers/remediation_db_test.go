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

func migratedDB(t *testing.T) *sql.DB {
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
	if err := database.RunMigrations(db); err != nil {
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

func TestDBApprovalSurvivesMailFailureAndRetryDelivers(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "ada@example.com")
	h := NewStudentRegistrationHandler(db)

	failTestMail(t)
	if rec := approveAs(h, id); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"failed"`) {
		t.Fatalf("approve during an outage: %d %s", rec.Code, rec.Body.String())
	}
	var status, hash, noteStatus, lastError string
	var attempts int
	mustRead := func() {
		t.Helper()
		if err := db.QueryRow(`SELECT s.status, s.password_hashed, n.status, n.attempts, n.last_error
			FROM students s JOIN admission_notifications n ON n.student_id = s.id WHERE s.id = $1`, id).
			Scan(&status, &hash, &noteStatus, &attempts, &lastError); err != nil {
			t.Fatal(err)
		}
	}
	mustRead()
	if status != "active" || noteStatus != "failed" || attempts != 1 || lastError == "" {
		t.Fatalf("after outage: status=%s note=%s attempts=%d err=%q", status, noteStatus, attempts, lastError)
	}
	if hash != "sealed" {
		t.Fatal("a failed delivery changed the account")
	}

	// A second approval finds nothing pending.
	if rec := approveAs(h, id); rec.Code != http.StatusNotFound {
		t.Fatalf("second approval: %d", rec.Code)
	}

	// The office can see it.
	list := httptest.NewRecorder()
	h.ListUndeliveredNotifications(list, httptest.NewRequest(http.MethodGet, "/registration/undelivered", nil))
	if !strings.Contains(list.Body.String(), "ada@example.com") {
		t.Fatalf("undelivered list: %s", list.Body.String())
	}

	sent := sealTestMail(t)
	if _, err := deliverAdmissionCredentials(context.Background(), db, id); err != nil {
		t.Fatalf("retry: %v", err)
	}
	mustRead()
	if noteStatus != "sent" || len(*sent) != 1 {
		t.Fatalf("after retry: note=%s messages=%d", noteStatus, len(*sent))
	}
	if hash != "sealed" {
		t.Fatal("delivery touched the account's password")
	}

	// And no more mail, whoever asks.
	if outcome, _ := deliverAdmissionCredentials(context.Background(), db, id); outcome != deliveryNotOwed {
		t.Fatalf("a delivered row was delivered again: %v", outcome)
	}
	if len(*sent) != 1 {
		t.Fatal("duplicate message")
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

	if len(*sent) != 1 || len(guardian) != 1 {
		t.Fatalf("two passes sent %d credentials and %d guardian messages; want one of each", len(*sent), len(guardian))
	}
}

func TestDBPasswordResetEndToEnd(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "reset@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	userID := fmt.Sprint(id)
	if _, err := db.Exec(`INSERT INTO sessions (token, user_id, role, expires_at) VALUES ('other-device', $1, 'student', NOW() + INTERVAL '1 hour')`, userID); err != nil {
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
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id = $1`, id).Scan(&hash); err != nil {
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
		INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, payment_status, payment_reference, approval_status)
		VALUES ($1, 'R', 'Primary 1', 'Ada', 'Ada', 100, 'success', $2, 'pending') RETURNING id`, studentID, reference).Scan(&id)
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

func TestDBRegistrationStoresDocumentAndTheOfficeCanOpenIt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	sealTestMail(t)
	db := migratedDB(t)
	if _, err := db.Exec(`INSERT INTO academic_sessions (name, status, registration_open) VALUES ('2099/2100', 'active', TRUE)`); err != nil {
		if _, err2 := db.Exec(`UPDATE academic_sessions SET status='active', registration_open = TRUE`); err2 != nil {
			t.Fatalf("session: %v / %v", err, err2)
		}
	}
	var className string
	if err := db.QueryRow(`SELECT name FROM classes ORDER BY id LIMIT 1`).Scan(&className); err != nil {
		t.Fatal(err)
	}
	req := multipartApplicationForClass(t, className, testPNG, testPDF, "result.pdf")

	h := NewStudentRegistrationHandler(db)
	rec := httptest.NewRecorder()
	h.PublicRegisterStudent(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	var id int
	var doc, school string
	if err := db.QueryRow(`SELECT id, academic_result_path, previous_school FROM students WHERE email = 'ada@example.com'`).Scan(&id, &doc, &school); err != nil {
		t.Fatal(err)
	}
	if doc == "" || school != "Old School" {
		t.Fatalf("doc=%q school=%q", doc, school)
	}

	s := fmt.Sprint(id)
	open := func(role string) *httptest.ResponseRecorder {
		r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/registration/"+s+"/document", nil), map[string]string{"id": s})
		w := httptest.NewRecorder()
		(&AdmissionDocumentHandler{DB: db, UploadDir: root}).ServeDocument(w, middleware.WithIdentity(r, "u", role))
		return w
	}
	if got := open("admin"); got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("admin: %d %s", got.Code, got.Header().Get("Content-Type"))
	}
	if got := open("student"); got.Code != http.StatusForbidden {
		t.Fatalf("student: %d", got.Code)
	}

	// Rejection removes the row and the files.
	r := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/registration/"+s+"/reject", nil), map[string]string{"id": s})
	w := httptest.NewRecorder()
	h.RejectStudent(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("reject: %d", w.Code)
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("files remain after rejection: %v", files)
	}
}

func TestDBGalleryRoundTrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db := migratedDB(t)
	h := NewGalleryHandler(db)
	rec := httptest.NewRecorder()
	h.CreateGalleryItem(rec, galleryUpload(t, "admin", "Sports Day", testPNG, "p.png"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create: expected 403, got %d %s", rec.Code, rec.Body.String())
	}
	// Verify legacy photo serving from database record
	if err := os.MkdirAll(filepath.Join(root, "gallery"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "gallery", "p.png"), testPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gallery_items (title, photo_path, consent_confirmed_by, consent_confirmed_at) VALUES ('Sports Day', '/static/uploads/gallery/p.png', 'admin', NOW())`); err != nil {
		t.Fatal(err)
	}
	serve := func(name string) int {
		r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/gallery/photo/"+name, nil), map[string]string{"file": name})
		w := httptest.NewRecorder()
		h.ServeGalleryPhoto(w, r)
		return w.Code
	}
	if got := serve("p.png"); got != http.StatusOK {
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
	var regNumber string
	if err := db.QueryRow(`SELECT reg_number FROM students WHERE id = $1`, id).Scan(&regNumber); err != nil {
		t.Fatal(err)
	}
	// A parent linked exactly the way NotifyStudentAndParent looks one up.
	if _, err := db.Exec(`INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role, child_reg_number)
		VALUES ('P', '0803', 'parent@example.com', 'parent@example.com', 'parents-own-hash', 'parent', $1)`, regNumber); err != nil {
		t.Fatal(err)
	}
	sent := sealTestMail(t)
	if rec := approveAs(NewStudentRegistrationHandler(db), id); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	if len(*sent) != 1 || (*sent)[0].To != "kid@example.com" {
		t.Fatalf("messages: %+v", *sent)
	}
	token := activationTokenFrom(t, (*sent)[0].Body)
	var outboxBody string
	if err := db.QueryRow(`SELECT body FROM parent_email_outbox WHERE student_id = $1`, id).Scan(&outboxBody); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(outboxBody, token) || strings.Contains(strings.ToLower(outboxBody), "activate?") {
		t.Fatal("the guardian's message carries the student's link")
	}
	var parentHash string
	if err := db.QueryRow(`SELECT password_hashed FROM parents WHERE email = 'parent@example.com'`).Scan(&parentHash); err != nil || parentHash != "parents-own-hash" {
		t.Fatalf("the parent's own credential changed: %q %v", parentHash, err)
	}
}

func activate(h *AccountActivationHandler, token, password string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.CompleteActivation(rec, activateRequest(fmt.Sprintf(`{"token":%q,"new_password":%q}`, token, password)))
	return rec
}

func TestDBStudentActivationJourney(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "journey@example.com")
	sent := sealTestMail(t)
	if rec := approveAs(NewStudentRegistrationHandler(db), id); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d", rec.Code)
	}
	token := activationTokenFrom(t, (*sent)[0].Body)
	h := NewAccountActivationHandler(db)

	var raw int
	if err := db.QueryRow(`SELECT count(*) FROM account_activation_tokens WHERE token_hash = $1`, token).Scan(&raw); err != nil || raw != 0 {
		t.Fatalf("the raw token is stored (%d, %v)", raw, err)
	}
	if rec := activate(h, "not-a-real-token", "chosen-password-1"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid token: %d", rec.Code)
	}
	if rec := activate(h, token, "chosen-password-1"); rec.Code != http.StatusOK {
		t.Fatalf("activate: %d %s", rec.Code, rec.Body.String())
	}
	var hash string
	var first bool
	if err := db.QueryRow(`SELECT password_hashed, is_first_login FROM students WHERE id = $1`, id).Scan(&hash, &first); err != nil {
		t.Fatal(err)
	}
	if first || !helpers.CheckPasswordMatch(hash, "chosen-password-1") {
		t.Fatal("activation did not set the password")
	}
	// Replay: the same link, again, changes nothing.
	if rec := activate(h, token, "attacker-password"); rec.Code != http.StatusBadRequest {
		t.Fatalf("replay: %d", rec.Code)
	}
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id = $1`, id).Scan(&hash); err != nil || !helpers.CheckPasswordMatch(hash, "chosen-password-1") {
		t.Fatal("a replayed link changed the password")
	}
}

func TestDBExpiredSupersededAndConcurrentLinks(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "links@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_first_login = TRUE WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	mint := func() string {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		link, err := issueActivationLink(context.Background(), tx, helpers.RoleStudent, fmt.Sprint(id), "test")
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

// Someone mid-way through the old flow keeps working: nothing is reset.
func TestDBExistingAccountsAreNotLockedOut(t *testing.T) {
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

func TestDBParentAndTeacherRegistrationUseActivationNotPasswords(t *testing.T) {
	db := migratedDB(t)
	child := insertPendingStudent(t, db, "child@example.com")
	var reg string
	if err := db.QueryRow(`SELECT reg_number FROM students WHERE id = $1`, child).Scan(&reg); err != nil {
		t.Fatal(err)
	}
	sent := sealTestMail(t)
	body := fmt.Sprintf(`{"full_name":"Pat","email":"pat@example.com","phone_number":"0803","child_reg_number":%q,"password":"office-chosen-secret"}`, reg)
	req := httptest.NewRequest(http.MethodPost, "/parent/register", strings.NewReader(body))
	rec := httptest.NewRecorder()
	(&ParentHandler{DB: db}).RegisterParent(rec, middleware.WithIdentity(req, "admin", "admin"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("parent: %d %s", rec.Code, rec.Body.String())
	}
	if len(*sent) != 1 || (*sent)[0].To != "pat@example.com" {
		t.Fatalf("messages: %+v", *sent)
	}
	if strings.Contains((*sent)[0].Body, "office-chosen-secret") {
		t.Fatal("a password went out by email")
	}
	var hash, status string
	var parentID int
	if err := db.QueryRow(`SELECT id, password_hashed, status FROM parents WHERE email = 'pat@example.com'`).Scan(&parentID, &hash, &status); err != nil {
		t.Fatal(err)
	}
	if helpers.CheckPasswordMatch(hash, "office-chosen-secret") {
		t.Fatal("the office's typed password was applied")
	}
	if status != "pending_activation" {
		t.Fatalf("status = %q", status)
	}
	h := NewAccountActivationHandler(db)
	if rec := activate(h, activationTokenFrom(t, (*sent)[0].Body), "parents-own-password"); rec.Code != http.StatusOK {
		t.Fatalf("activate: %d %s", rec.Code, rec.Body.String())
	}
	if err := db.QueryRow(`SELECT password_hashed, status FROM parents WHERE id = $1`, parentID).Scan(&hash, &status); err != nil {
		t.Fatal(err)
	}
	if status != "active" || !helpers.CheckPasswordMatch(hash, "parents-own-password") {
		t.Fatalf("after activation: status=%s", status)
	}
	// The link to the child survives, and the parent's link only opens the parent.
	var links int
	if err := db.QueryRow(`SELECT count(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2`, parentID, child).Scan(&links); err != nil || links != 1 {
		t.Fatalf("links = %d (%v)", links, err)
	}
	var childHash string
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id = $1`, child).Scan(&childHash); err != nil || childHash != "sealed" {
		t.Fatal("the parent's activation touched the student")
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
	h.UnpublishRoyalty(denied, middleware.WithIdentity(req, "x", "staff"))
	listDenied := httptest.NewRecorder()
	h.ListRoyaltyRecords(listDenied, middleware.WithIdentity(req, "x", "staff"))
	if denied.Code != http.StatusForbidden || listDenied.Code != http.StatusForbidden {
		t.Fatalf("staff: %d %d", denied.Code, listDenied.Code)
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

func resetTokenFrom(t *testing.T, body string) string {
	t.Helper()
	const marker = "/reset-password?token="
	idx := strings.Index(body, marker)
	if idx < 0 {
		t.Fatalf("no reset link in email body: %q", body)
	}
	raw := body[idx+len(marker):]
	if end := strings.IndexAny(raw, " \r\n\"'<&"); end >= 0 {
		raw = raw[:end]
	}
	tok, err := url.QueryUnescape(raw)
	if err != nil || tok == "" {
		t.Fatalf("invalid reset token %q: %v", raw, err)
	}
	return tok
}

// TestDBPasswordResetConcurrentSameTokenRace verifies BUG-009: eight
// simultaneous POST /password/reset submissions using the same valid token
// result in exactly one 200 OK commit and seven 400 rejections.
func TestDBPasswordResetConcurrentSameTokenRace(t *testing.T) {
	db := migratedDB(t)
	id := insertPendingStudent(t, db, "resetrace@example.com")
	initialHash, err := helpers.HashPassword("initial-password-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE students SET status = 'active', password_hashed = $1 WHERE id = $2`, initialHash, id); err != nil {
		t.Fatal(err)
	}
	mail := captureResetMail(t)
	t.Setenv("APP_BASE_URL", "http://127.0.0.1:18082")
	reset := newInlineResetHandler(db)
	reqRec := httptest.NewRecorder()
	reset.RequestReset(reqRec, forgotRequest(`{"email":"resetrace@example.com"}`))
	if reqRec.Code != http.StatusOK || len(*mail) != 1 {
		t.Fatalf("request reset failed: code=%d mail=%d", reqRec.Code, len(*mail))
	}
	tok := resetTokenFrom(t, (*mail)[0].Body)

	const workers = 8
	var wg sync.WaitGroup
	var wins atomic.Int32
	var failures atomic.Int32
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			reset.CompleteReset(rec, completeRequest(fmt.Sprintf(`{"token":%q,"new_password":%q}`, tok, fmt.Sprintf("winner-pass-%d-long", i))))
			if rec.Code == http.StatusOK {
				wins.Add(1)
			} else if rec.Code == http.StatusBadRequest {
				failures.Add(1)
			} else {
				t.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 || failures.Load() != workers-1 {
		t.Fatalf("concurrent reset outcomes: wins=%d bad=%d, want 1 win / %d bad", wins.Load(), failures.Load(), workers-1)
	}
	var usedAt sql.NullTime
	if err := db.QueryRow(`SELECT used_at FROM password_reset_tokens WHERE token_hash = $1`, hashResetToken(tok)).Scan(&usedAt); err != nil || !usedAt.Valid {
		t.Fatalf("token was not marked used: valid=%v err=%v", usedAt.Valid, err)
	}
}

// TestDBResetAndActivationRollbackPreservesToken verifies BUG-009 transaction
// atomicity: when updating the target account row fails or matches zero rows
// inside CompleteReset or CompleteActivation, the enclosing transaction rolls back
// without leaving the one-time token half-consumed.
func TestDBResetAndActivationRollbackPreservesToken(t *testing.T) {
	db := migratedDB(t)

	// 1. Password reset rollback preserves used_at IS NULL when account row is missing.
	resetStudentID := insertPendingStudent(t, db, "resetrb@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active' WHERE id = $1`, resetStudentID); err != nil {
		t.Fatal(err)
	}
	mail := captureResetMail(t)
	t.Setenv("APP_BASE_URL", "http://127.0.0.1:18082")
	reset := newInlineResetHandler(db)
	reset.RequestReset(httptest.NewRecorder(), forgotRequest(`{"email":"resetrb@example.com"}`))
	if len(*mail) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(*mail))
	}
	resetTok := resetTokenFrom(t, (*mail)[0].Body)
	if _, err := db.Exec(`DELETE FROM students WHERE id = $1`, resetStudentID); err != nil {
		t.Fatal(err)
	}
	rbResetRec := httptest.NewRecorder()
	reset.CompleteReset(rbResetRec, completeRequest(fmt.Sprintf(`{"token":%q,"new_password":"valid-new-password-1"}`, resetTok)))
	if rbResetRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing target account, got %d %s", rbResetRec.Code, rbResetRec.Body.String())
	}
	var resetUsed sql.NullTime
	if err := db.QueryRow(`SELECT used_at FROM password_reset_tokens WHERE token_hash = $1`, hashResetToken(resetTok)).Scan(&resetUsed); err != nil || resetUsed.Valid {
		t.Fatalf("password reset token should remain unconsumed after tx rollback (valid=%v err=%v)", resetUsed.Valid, err)
	}

	// 2. Account activation rollback preserves used_at IS NULL when account is already active (is_first_login=FALSE).
	actStudentID := insertPendingStudent(t, db, "actrb@example.com")
	if _, err := db.Exec(`UPDATE students SET status = 'active', is_first_login = TRUE WHERE id = $1`, actStudentID); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	link, err := issueActivationLink(context.Background(), tx, helpers.RoleStudent, fmt.Sprint(actStudentID), "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	actTok := activationTokenFrom(t, link)
	if _, err := db.Exec(`UPDATE students SET is_first_login = FALSE WHERE id = $1`, actStudentID); err != nil {
		t.Fatal(err)
	}
	rbActRec := activate(NewAccountActivationHandler(db), actTok, "valid-new-password-2")
	if rbActRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on already-activated account, got %d %s", rbActRec.Code, rbActRec.Body.String())
	}
	var actUsed sql.NullTime
	if err := db.QueryRow(`SELECT used_at FROM account_activation_tokens WHERE token_hash = $1`, hashResetToken(actTok)).Scan(&actUsed); err != nil || actUsed.Valid {
		t.Fatalf("activation token should remain unconsumed after tx rollback (valid=%v err=%v)", actUsed.Valid, err)
	}
}
