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
	"regexp"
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
	form := url.Values{"full_name": {"Audit Student"}, "email": {"student@example.invalid"}, "class": {"Primary 1"}, "gender": {"male"}, "date_of_birth": {"2012-04-01"}, "guardian_name": {"Audit Guardian"}, "guardian_email": {"guardian@example.invalid"}, "guardian_phone": {"08031234567"}, "role": {"admin"}, "status": {"active"}}
	request("POST", "/register", form.Encode(), "", "application/x-www-form-urlencoded", 201)
	var studentID int
	var role, status string
	if err := db.QueryRow("SELECT id,role,status FROM students WHERE email='student@example.invalid'").Scan(&studentID, &role, &status); err != nil {
		t.Fatal(err)
	}
	if role != "student" || status != "pending" {
		t.Fatal("public registration escalated privileges")
	}
	approvalCodes := make(chan int, 2)
	mailBefore := len(mail.messages)
	for i := 0; i < 2; i++ {
		go func() {
			r := httptest.NewRequest("POST", fmt.Sprintf("/registration/%d/approve", studentID), nil)
			r.Header.Set("Authorization", "Bearer "+admin)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			approvalCodes <- w.Code
		}()
	}
	approvalA, approvalB := <-approvalCodes, <-approvalCodes
	if !((approvalA == 200 && approvalB == 404) || (approvalA == 404 && approvalB == 200)) {
		t.Fatalf("concurrent approval statuses: %d/%d", approvalA, approvalB)
	}
	if len(mail.messages) != mailBefore+1 {
		t.Fatal("concurrent approvals emailed conflicting passwords")
	}

	activationToken := ""
	re := regexp.MustCompile(`/activate\?token=([a-f0-9]+)`)
	for _, m := range mail.messages {
		if match := re.FindStringSubmatch(m); len(match) > 1 {
			activationToken = match[1]
		}
	}
	if activationToken == "" {
		t.Fatal("approval did not produce an activation link in captured email")
	}
	request("POST", "/account/activate", fmt.Sprintf(`{"token":%q,"new_password":"journey-password"}`, activationToken), "", "application/json", 200)
	student := login("student@example.invalid", "journey-password")
	var teacherID, parentID int
	if err := db.QueryRow("INSERT INTO teachers(full_name,email,employee_number,user_name,password_hashed,is_first_login) VALUES('Audit Teacher','teacher@example.invalid','AUDIT-EMP','audit-teacher',$1,false) RETURNING id", hash).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("INSERT INTO parents(full_name,email,user_name,password_hashed,is_first_login) VALUES('Audit Parent','parent@example.invalid','audit-parent',$1,false) RETURNING id", hash).Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	teacher := login("teacher@example.invalid", "audit-password")
	parent := login("parent@example.invalid", "audit-password")
	for _, x := range []struct{ token, path string }{{admin, "/admin/dashboard"}, {staff, "/admin-staff/dashboard"}, {teacher, "/teacher/dashboard"}, {student, "/student/dashboard"}, {parent, "/parent/dashboard"}} {
		request("GET", x.path, "", x.token, "", 200)
	}
	request("GET", "/admin/dashboard", "", student, "", 403)
	request("GET", fmt.Sprintf("/student/%d", studentID+100), "", student, "", 403)
	request("GET", fmt.Sprintf("/result/child-results?child_id=%d", studentID), "", parent, "", 403)
	exec("INSERT INTO parent_children(parent_id,student_id) VALUES($1,$2)", parentID, studentID)
	// A link grants nothing until the office verifies it.
	request("GET", fmt.Sprintf("/result/child-results?child_id=%d", studentID), "", parent, "", 403)
	verifyBody, _ := json.Marshal(map[string]int{"parent_id": parentID, "student_id": studentID})
	request("POST", "/parent/verify-link", string(verifyBody), parent, "application/json", 403)
	request("POST", "/parent/verify-link", string(verifyBody), staff, "application/json", 200)
	empty := request("GET", "/result/my-results", "", student, "", 200)
	if strings.Contains(empty.Body.String(), `"grade"`) {
		t.Fatal("unpublished results visible")
	}
	rows, err := db.Query("SELECT subject_id FROM class_subjects WHERE class_id=$1 ORDER BY subject_id", classID)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		subjects = append(subjects, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(subjects) < 2 {
		t.Fatal("fixture requires multiple expected subjects")
	}
	payload := func(entries []map[string]any) string {
		b, _ := json.Marshal(map[string]any{"class_id": classID, "session_id": sessionID, "term_id": termID, "entries": entries})
		return string(b)
	}
	entries := []map[string]any{{"student_id": studentID, "subject_id": subjects[0], "ca_score": 25, "exam_score": 60}}
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 403)
	for _, id := range subjects {
		exec("INSERT INTO teacher_assignments(teacher_id,class_id,subject_id) VALUES($1,$2,$3)", teacherID, classID, id)
	}
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 200)
	pub := fmt.Sprintf(`{"class_id":%d,"session_id":%d,"term_id":%d}`, classID, sessionID, termID)
	// Publishing belongs to the assigned class teacher alone: not an administrator,
	// and not a subject teacher who has not been given the class.
	request("POST", "/result/publish", pub, teacher, "application/json", 403)
	request("POST", "/result/publish", pub, admin, "application/json", 403)
	exec("INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)", classID, teacherID)
	request("POST", "/result/publish", pub, teacher, "application/json", 400)
	entries = nil
	for _, id := range subjects {
		entries = append(entries, map[string]any{"student_id": studentID, "subject_id": id, "ca_score": 25, "exam_score": 60})
	}
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 200)
	entries[0]["exam_score"] = 61
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 200)
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM results WHERE student_id=$1", studentID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != len(subjects) {
		t.Fatal("score updates duplicated rows")
	}
	entries[0]["ca_score"] = -1
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 400)
	entries[0]["ca_score"] = 25
	request("POST", "/result/publish", pub, teacher, "application/json", 200)
	result := request("GET", "/result/my-results", "", student, "", 200)
	if !strings.Contains(result.Body.String(), `"total_score":86`) || !strings.Contains(result.Body.String(), `"grade":"A"`) {
		t.Fatal("published scores incorrect")
	}
	request("GET", fmt.Sprintf("/result/child-results?child_id=%d", studentID), "", parent, "", 200)
	request("POST", "/result/save-batch", payload(entries), teacher, "application/json", 409)
	// Payments sit behind first-login setup; this journey has finished it.
	exec("UPDATE students SET is_first_login=FALSE, avatar_path='/static/uploads/avatars/audit.png' WHERE id=$1", studentID)
	exec("INSERT INTO fee_structures(class_id,session_id,term_id,fee_type,amount) VALUES($1,$2,$3,'School Fees',20000)", classID, sessionID, termID)
	unpaid := request("GET", "/payment/outstanding", "", student, "", 200)
	var unpaidData struct {
		Outstanding *float64 `json:"outstanding"`
	}
	if err := json.Unmarshal(unpaid.Body.Bytes(), &unpaidData); err != nil {
		t.Fatal(err)
	}
	if unpaidData.Outstanding == nil || *unpaidData.Outstanding != 20000 {
		t.Fatal("unpaid fee balance missing or incorrect")
	}
	request("POST", "/payment/initialize", `{"fee_type":"School Fees","amount":1}`, student, "application/json", 200)
	if mail.amount != 2000000 {
		t.Fatalf("client amount overrode billed fee: %d", mail.amount)
	}
	mail.paymentStatus = "pending"
	request("GET", "/payment/verify?reference="+mail.reference, "", student, "", 200)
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
	balance := request("GET", "/payment/outstanding", "", student, "", 200)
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
		server := httptest.NewServer(router)
		fixture, _ := json.Marshal(map[string]any{"base": server.URL, "accounts": []map[string]any{
			{"id": "audit-admin", "password": "audit-password", "role": "admin", "dashboard": "/admin/dashboard", "pages": []string{"/admin/results", "/admin/fees"}},
			{"id": "audit-staff", "password": "audit-password", "role": "staff", "dashboard": "/admin-staff/dashboard", "pages": []string{"/admin-staff/result-entry"}},
			{"id": "teacher@example.invalid", "password": "audit-password", "role": "teacher", "dashboard": "/teacher/dashboard", "pages": []string{"/teacher/score-entry"}},
			{"id": "student@example.invalid", "password": "journey-password", "role": "student", "dashboard": "/student/dashboard", "pages": []string{"/student/result", "/student/payment", "/student/payment-history"}},
			{"id": "parent@example.invalid", "password": "audit-password", "role": "parent", "dashboard": "/parent/dashboard", "pages": []string{"/parent/result", "/parent/children"}},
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
	student = login("student@example.invalid", "journey-password")
	request("DELETE", fmt.Sprintf("/student/%d", studentID), "", admin, "", 200)
	request("GET", "/result/my-results", "", student, "", 401)
	b, _ := json.Marshal(map[string]string{"email": "student@example.invalid", "password": "journey-password"})
	request("POST", "/login", string(b), "", "application/json", 403)
	t.Log("real PostgreSQL: migrations/repeat, five-role login/dashboard, invalid login, registration/approval with captured mail, ownership, assignment enforcement, score save/update/validation, incomplete publication refusal, publication/read-only, student/parent viewing, logout and inactive-session denial passed")
}

func runAuditBrowser(fixture []byte) ([]byte, error) {
	cmd := exec.Command("node", "audit_browser.cjs")
	cmd.Env = append(os.Environ(), "RCCU_BROWSER_FIXTURE="+string(fixture))
	return cmd.CombinedOutput()
}
