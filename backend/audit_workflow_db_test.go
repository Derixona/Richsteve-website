package main

import (
	"crypto/hmac"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"school-backend/internal/testdb"
	"strings"
	"testing"
	"time"

	"school-backend/database"
	"school-backend/helpers"
)

type auditMailTransport struct {
	messages      []string
	reference     string
	amount        int64
	paymentStatus string
	verifies      int
}

func (m *auditMailTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "api.paystack.co" {
		var payload any
		if r.URL.Path == "/transaction/initialize" {
			var body struct {
				Reference string `json:"reference"`
				Amount    int64  `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				return nil, err
			}
			m.reference, m.amount = body.Reference, body.Amount
			payload = map[string]any{"status": true, "data": map[string]any{"authorization_url": "https://checkout.paystack.com/audit-only", "access_code": "audit-only", "reference": body.Reference}}
		} else if r.URL.Path == "/transaction/verify/"+m.reference {
			m.verifies++
			payload = map[string]any{"status": true, "data": map[string]any{"status": m.paymentStatus, "amount": m.amount, "currency": "NGN"}}
		} else {
			return nil, fmt.Errorf("unexpected audit payment path")
		}
		b, _ := json.Marshal(payload)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(b))), Request: r}, nil
	}
	if r.URL.Host != "api.brevo.com" {
		return nil, fmt.Errorf("audit blocked external request")
	}
	var body struct {
		Text string `json:"textContent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	m.messages = append(m.messages, body.Text)
	return &http.Response{StatusCode: 201, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"messageId":"audit-local"}`)), Request: r}, nil
}

// Opt-in: creates and drops its own schema, never uses DATABASE_URL or .env.
// Mail is captured in memory; no provider requests or real messages are sent.
func TestAuditDatabaseUserJourneys(t *testing.T) {
	dsn := testdb.Destructive(t, "RCCU_AUDIT_TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	schema := fmt.Sprintf("audit_%d", time.Now().UnixNano())
	if _, err = control.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer control.Exec("DROP SCHEMA " + schema + " CASCADE")
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if err = database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	helpers.SetSessionDB(db)
	defer helpers.SetSessionDB(nil)
	for k, v := range map[string]string{"JWT_SECRET": "audit-only-long-signing-secret", "APP_DEBUG": "true", "MAIL_PROVIDER": "brevo", "BREVO_API_KEY": "audit-only", "MAIL_FROM": "school@example.invalid", "SMS_ENABLED": "false", "PAYSTACK_SECRET_KEY": "audit-only-secret", "PAYSTACK_PUBLIC_KEY": "audit-only-public", "APP_BASE_URL": "https://school.example.invalid", "ADMIN_ID": "audit-admin", "ADMIN_STAFF_ID": "audit-staff", "ADMIN_PASSWORD_HASH_B64": "", "ADMIN_STAFF_PASSWORD_HASH_B64": ""} {
		t.Setenv(k, v)
	}
	hash, err := helpers.HashPassword("audit-password")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_PASSWORD_HASH", hash)
	t.Setenv("ADMIN_STAFF_PASSWORD_HASH", hash)
	mail := &auditMailTransport{}
	previous := http.DefaultTransport
	http.DefaultTransport = mail
	defer func() { http.DefaultTransport = previous }()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE academic_sessions SET registration_open = TRUE")
	router := newRouter(db)
	request := func(method, path, body, token, content string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", content)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	login := func(id, password string) string {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"email": id, "password": password})
		w := request("POST", "/login", string(b), "", "application/json", 200)
		var result struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Token == "" {
			t.Fatal("missing token")
		}
		return result.Token
	}
	request("POST", "/login", `{"email":"audit-admin","password":"wrong"}`, "", "application/json", 401)
	admin := login("audit-admin", "audit-password")
	staff := login("audit-staff", "audit-password")
	var classID, sessionID, termID int
	if err := db.QueryRow("SELECT id FROM classes WHERE name='Primary 1'").Scan(&classID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM academic_sessions WHERE status='active'").Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM terms WHERE session_id=$1 AND status='active'", sessionID).Scan(&termID); err != nil {
		t.Fatal(err)
	}
	// Current model: office imports records, parents choose their own password.
	var sessionName string
	if err := db.QueryRow("SELECT name FROM academic_sessions WHERE id=$1", sessionID).Scan(&sessionName); err != nil {
		t.Fatal(err)
	}
	jsonRequest := func(method, path string, data any, token string, want int) *httptest.ResponseRecorder {
		body, _ := json.Marshal(data)
		return request(method, path, string(body), token, "application/json", want)
	}
	jsonRequest("POST", "/register", map[string]string{"full_name": "Audit Parent", "phone_number": "08031234567", "password": "AuditParent!2026Aa", "confirm_password": "AuditParent!2026Aa"}, "", 201)
	parent := login("08031234567", "AuditParent!2026Aa")
	var parentID, studentID, teacherID int
	if err := db.QueryRow("SELECT id FROM parents WHERE phone_login='+2348031234567'").Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	csv := "full_name,reg_number,class,session\nAudit Student,AUDIT-STUDENT,Primary 1," + sessionName
	jsonRequest("POST", "/student/import", map[string]any{"csv": csv, "confirm": false}, staff, 200)
	jsonRequest("POST", "/student/import", map[string]any{"csv": csv, "confirm": true}, staff, 200)
	if err := db.QueryRow("SELECT id FROM students WHERE reg_number='AUDIT-STUDENT'").Scan(&studentID); err != nil {
		t.Fatal(err)
	}
	jsonRequest("POST", "/register", map[string]string{"email": "student@example.invalid", "class": "Primary 1"}, "", 400)
	request("POST", fmt.Sprintf("/registration/%d/approve", studentID), "", admin, "", 410)
	student, _, err := helpers.GenerateJWT(fmt.Sprint(studentID), "student")
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO sessions(token,user_id,role,expires_at) VALUES($1,$2,'student',NOW()+INTERVAL '1 hour')", student, fmt.Sprint(studentID))
	request("GET", "/student/dashboard", "", student, "", 403)
	request("POST", "/student/avatar", "", admin, "", 410)
	if err := db.QueryRow("INSERT INTO teachers(full_name,email,employee_number,user_name,password_hashed,is_first_login) VALUES('Audit Teacher','teacher@example.invalid','AUDIT-EMP','audit-teacher',$1,false) RETURNING id", hash).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}
	teacher := login("teacher@example.invalid", "audit-password")
	for _, x := range []struct{ token, path string }{{admin, "/admin/dashboard"}, {staff, "/admin-staff/dashboard"}, {teacher, "/teacher/dashboard"}, {parent, "/parent/dashboard"}} {
		request("GET", x.path, "", x.token, "", 200)
	}
	childResults := fmt.Sprintf("/result/child-results?child_id=%d", studentID)
	request("GET", childResults, "", parent, "", 403)
	link := map[string]int{"parent_id": parentID, "student_id": studentID}
	jsonRequest("POST", "/parent/link-child", link, parent, 403)
	jsonRequest("POST", "/parent/link-child", link, staff, 200)
	result := request("GET", childResults, "", parent, "", 200)
	if strings.Contains(result.Body.String(), `"grade"`) {
		t.Fatal("draft marks leaked")
	}
	query := fmt.Sprintf("?class_id=%d&session_id=%d&term_id=%d", classID, sessionID, termID)
	request("GET", "/result/workflow/roster"+query, "", teacher, "", 403)
	exec("INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)", classID, teacherID)
	version := func() int {
		r := request("GET", "/result/workflow/roster"+query, "", staff, "", 200)
		var d struct {
			State struct {
				Version int `json:"version"`
			} `json:"state"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d.State.Version
	}
	rows, err := db.Query("SELECT sub.name FROM subjects sub JOIN class_subjects cs ON cs.subject_id=sub.id WHERE cs.class_id=$1 ORDER BY sub.name", classID)
	if err != nil {
		t.Fatal(err)
	}
	marks := []map[string]any{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		marks = append(marks, map[string]any{"subject": name, "ca_score": 25, "exam_score": 60})
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(marks) < 2 {
		t.Fatal("subject fixture", err)
	}
	save := func(want int) {
		jsonRequest("POST", "/result/workflow/student", map[string]any{"class_id": classID, "session_id": sessionID, "term_id": termID, "student_id": studentID, "version": version(), "teacher_remark": "An individual teacher comment.", "marks": marks}, teacher, want)
	}
	transition := func(action, token string, want int) {
		jsonRequest("POST", "/result/workflow/transition", map[string]any{"class_id": classID, "session_id": sessionID, "term_id": termID, "version": version(), "action": action, "note": "Review the individual comment."}, token, want)
	}
	principal := func(token string, want int) {
		jsonRequest("POST", "/result/workflow/principal-remark", map[string]any{"class_id": classID, "session_id": sessionID, "term_id": termID, "student_id": studentID, "version": version(), "remark": "Reviewed by the Principal."}, token, want)
	}
	save(200)
	marks[0]["ca_score"] = 31
	save(400)
	marks[0]["ca_score"] = 25

	// A bell write is atomic with submission: failed notification persistence
	// must not leave a submitted/locked class without the office notification.
	exec(`CREATE FUNCTION reject_portal_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic inbox outage'; END $$`)
	exec(`CREATE TRIGGER reject_portal_event BEFORE INSERT ON portal_notifications FOR EACH ROW EXECUTE FUNCTION reject_portal_event()`)
	transition("submit", teacher, 409)
	if version() != 1 {
		t.Fatal("failed notification changed the class review version")
	}
	exec(`DROP TRIGGER reject_portal_event ON portal_notifications`)
	transition("submit", teacher, 200)
	save(409)
	transition("publish", teacher, 403)
	transition("publish", staff, 409)
	principal(teacher, 403)
	principal(admin, 200)
	transition("publish", staff, 200)
	result = request("GET", childResults, "", parent, "", 200)
	if !strings.Contains(result.Body.String(), `"total_score":85`) || !strings.Contains(result.Body.String(), "Reviewed by the Principal.") {
		t.Fatal("published result missing", result.Body.String())
	}
	principal(staff, 409)
	transition("unpublish", staff, 200)
	result = request("GET", childResults, "", parent, "", 200)
	if strings.Contains(result.Body.String(), `"grade"`) {
		t.Fatal("withdrawn marks leaked")
	}
	save(409)
	transition("return", admin, 200)
	save(200)
	transition("submit", teacher, 200)
	transition("publish", staff, 409)
	principal(staff, 200)
	transition("publish", admin, 200)
	var resultID int
	if err := db.QueryRow("SELECT id FROM results WHERE student_id=$1 LIMIT 1", studentID).Scan(&resultID); err != nil {
		t.Fatal(err)
	}
	request("DELETE", fmt.Sprintf("/result/%d", resultID), "", admin, "", 410)
	// Payments sit behind first-login setup; this journey has finished it.
	exec("UPDATE students SET is_first_login=FALSE, avatar_path='/static/uploads/avatars/audit.png' WHERE id=$1", studentID)
	exec("INSERT INTO fee_structures(class_id,session_id,term_id,fee_type,amount) VALUES($1,$2,$3,'School Fees',20000)", classID, sessionID, termID)
	unpaid := request("GET", fmt.Sprintf("/payment/outstanding?child_id=%d", studentID), "", parent, "", 200)
	var unpaidData struct {
		Outstanding *float64 `json:"outstanding"`
	}
	if err := json.Unmarshal(unpaid.Body.Bytes(), &unpaidData); err != nil {
		t.Fatal(err)
	}
	if unpaidData.Outstanding == nil || *unpaidData.Outstanding != 20000 {
		t.Fatal("unpaid fee balance missing or incorrect")
	}
	jsonRequest("POST", "/payment/initialize", map[string]any{"child_id": studentID, "fee_type": "School Fees", "amount": 1, "billing_email": "receipt@example.invalid"}, parent, 200)
	if mail.amount != 2000000 {
		t.Fatalf("client amount overrode billed fee: %d", mail.amount)
	}
	mail.paymentStatus = "pending"
	request("GET", "/payment/verify?reference="+mail.reference, "", parent, "", 200)
	mail.paymentStatus = "success"
	body := fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, mail.reference)
	mac := hmac.New(sha512.New, []byte("audit-only-secret"))
	mac.Write([]byte(body))
	signature := hex.EncodeToString(mac.Sum(nil))
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/payment/webhook", strings.NewReader(body))
		r.Header.Set("x-paystack-signature", signature)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("webhook: %d %s", w.Code, w.Body.String())
		}
	}
	if mail.verifies != 2 {
		t.Fatal("duplicate webhook reverified settled payment")
	}
	var paymentID int
	var paymentStatus, approval string
	if err := db.QueryRow("SELECT id,payment_status,approval_status FROM payments WHERE payment_reference=$1", mail.reference).Scan(&paymentID, &paymentStatus, &approval); err != nil {
		t.Fatal(err)
	}
	if paymentStatus != "success" || approval != "pending" {
		t.Fatal("provider confirmation bypassed office approval")
	}
	request("PUT", fmt.Sprintf("/payment/%d/update", paymentID), `{"approval_status":"approved"}`, staff, "application/json", 403)
	request("PUT", fmt.Sprintf("/payment/%d/update", paymentID), `{"approval_status":"approved"}`, admin, "application/json", 200)
	balance := request("GET", fmt.Sprintf("/payment/outstanding?child_id=%d", studentID), "", parent, "", 200)
	var balanceData struct {
		Outstanding *float64 `json:"outstanding"`
	}
	if err := json.Unmarshal(balance.Body.Bytes(), &balanceData); err != nil {
		t.Fatal(err)
	}
	if balanceData.Outstanding == nil || *balanceData.Outstanding != 0 {
		t.Fatalf("approved fee remains outstanding: %v", balanceData.Outstanding)
	}
	t.Log("real database/payment HTTP client with simulated provider: initialization amount, pending-to-success webhook, duplicate delivery, admin-only approval and balance passed")
	if os.Getenv("RCCU_AUDIT_BROWSER") == "true" || os.Getenv("RCCU_REACT_BROWSER") == "true" {
		exec("UPDATE students SET is_first_login = FALSE WHERE id=$1", studentID)
		exec("INSERT INTO fee_structures(class_id,session_id,term_id,fee_type,amount) VALUES($1,$2,$3,$4,10000)", classID, sessionID, termID, `<img data-audit-xss src=x onerror=alert(1)>`)
		// Scheduling fixtures are local to this disposable audit schema.
		var scheduleSubject int
		if err := db.QueryRow("SELECT subject_id FROM class_subjects WHERE class_id=$1 ORDER BY subject_id LIMIT 1", classID).Scan(&scheduleSubject); err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO teacher_assignments(class_id,subject_id,teacher_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", classID, scheduleSubject, teacherID)
		var subjectOnlyTeacher int
		if err := db.QueryRow("INSERT INTO teachers(full_name,email,employee_number,user_name,password_hashed,is_first_login) VALUES('Subject Only Teacher','subjectteacher@example.invalid','AUDIT-SUBJECT','audit-subject',$1,false) RETURNING id", hash).Scan(&subjectOnlyTeacher); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(router)
		var promotionSessionID int
		if err := db.QueryRow("INSERT INTO academic_sessions(name,status) VALUES('2027/2028 browser','inactive') RETURNING id").Scan(&promotionSessionID); err != nil {
			t.Fatal(err)
		}
		fixture, _ := json.Marshal(map[string]any{"base": server.URL, "scope": map[string]int{"class_id": classID, "session_id": sessionID, "term_id": termID, "student_id": studentID, "destination_session_id": promotionSessionID}, "accounts": []map[string]any{
			{"id": "audit-admin", "password": "audit-password", "role": "admin", "dashboard": "/admin/dashboard", "pages": []string{"/admin/results", "/admin/fees", "/admin/notification-queue", "/admin/students", "/admin/parents", "/admin/teachers", "/admin/payments"}},
			{"id": "audit-staff", "password": "audit-password", "role": "staff", "dashboard": "/admin-staff/dashboard", "pages": []string{"/admin-staff/result-entry", "/admin-staff/students", "/admin-staff/parents"}},
			{"id": "teacher@example.invalid", "password": "audit-password", "role": "teacher", "dashboard": "/teacher/dashboard", "pages": []string{"/teacher/score-entry"}},
			{"id": "subjectteacher@example.invalid", "password": "audit-password", "role": "subject-teacher", "dashboard": "/teacher/dashboard", "pages": []string{"/teacher/score-entry"}},
			{"id": "08031234567", "password": "AuditParent!2026Aa", "role": "parent", "dashboard": "/parent/dashboard", "pages": []string{"/parent/result", "/parent/children"}},
		}})
		output, err := runAuditBrowser(fixture)
		server.Close()
		t.Log(string(output))
		if err != nil {
			t.Fatalf("browser audit: %v", err)
		}
	}
	request("DELETE", fmt.Sprintf("/parent/%03d", parentID), "", admin, "", 200)
	request("GET", "/result/sessions", "", parent, "", 401)
	request("DELETE", fmt.Sprintf("/teacher/%03d", teacherID), "", admin, "", 200)
	request("GET", "/result/sessions", "", teacher, "", 401)
	request("POST", "/logout", "", student, "", 200)
	request("GET", "/result/my-results", "", student, "", 401)
	request("DELETE", fmt.Sprintf("/student/%d", studentID), "", admin, "", 200)
	request("POST", "/login", `{"email":"student@example.invalid","password":"journey-password"}`, "", "application/json", 401)
	t.Log("Current parent-led database journey, role guards, class-teacher submission, Principal review, visibility revocation, corrections and simulated payment lifecycle passed")
}

func runAuditBrowser(fixture []byte) ([]byte, error) {
	cmd := exec.Command("node", "audit_browser.cjs")
	cmd.Env = append(os.Environ(), "RCCU_BROWSER_FIXTURE="+string(fixture))
	return cmd.CombinedOutput()
}
