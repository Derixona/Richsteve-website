package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"school-backend/helpers"
	"school-backend/middleware"
)

func TestRoleChangeRevokesEmployeeSessionsAtomically(t *testing.T) {
	for _, outcome := range []string{"success", "revocation failure", "commit failure"} {
		t.Run(outcome, func(t *testing.T) {
			db, mock := classAccessDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE teachers SET employee_role`).WithArgs("Subject Teacher", 5).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM class_teacher_assignments WHERE teacher_id`).WithArgs(5).WillReturnResult(sqlmock.NewResult(0, 1))
			revoke := mock.ExpectExec(`DELETE FROM sessions WHERE user_id = \$1 AND role IN \('teacher', 'staff'\)`).WithArgs("5")
			if outcome == "revocation failure" {
				revoke.WillReturnError(errors.New("synthetic failure"))
				mock.ExpectRollback()
			} else {
				revoke.WillReturnResult(sqlmock.NewResult(0, 2))
				commit := mock.ExpectCommit()
				if outcome == "commit failure" {
					commit.WillReturnError(errors.New("synthetic commit failure"))
				}
			}
			req := mux.SetURLVars(httptest.NewRequest("PUT", "/teacher/5/role", strings.NewReader(`{"employee_role":"Subject Teacher"}`)), map[string]string{"id": "5"})
			req = middleware.WithIdentity(req, "admin", "admin")
			w := httptest.NewRecorder()
			(&TeacherHandler{DB: db}).UpdateTeacherRole(w, req)
			want := 500
			if outcome == "success" {
				want = 200
			}
			if w.Code != want {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			if want == 200 && !strings.Contains(w.Body.String(), "sign in again") {
				t.Fatal("employee re-login not explained")
			}
		})
	}
}

func TestLoginRefusesStorageEvenOnBadRequests(t *testing.T) {
	w := httptest.NewRecorder()
	(&AuthHandler{}).Login(w, httptest.NewRequest("POST", "/login", strings.NewReader(`{}`)))
	if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Header())
	}
}

type privateNotificationError struct{ code string }

func (e privateNotificationError) Error() string {
	return "postgres://private-user:private-password@private-host/db private pupil"
}
func (e privateNotificationError) SQLState() string { return e.code }

func TestNotificationDiagnosticDoesNotLeakRawErrors(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("wrapped: %w", privateNotificationError{"42P01"}), "sqlstate=42P01"},
		{privateNotificationError{"bad\nINJECT"}, "sqlstate=unknown"},
		{context.DeadlineExceeded, "kind=timeout"},
		{context.Canceled, "kind=canceled"},
	} {
		output.Reset()
		w := httptest.NewRecorder()
		notificationFailure(w, "count", "Notifications are temporarily unavailable", tc.err)
		if w.Code != 503 || !strings.Contains(output.String(), "stage=count") || !strings.Contains(output.String(), tc.want) {
			t.Fatal(w.Code, output.String())
		}
		for _, s := range []string{"private-password", "private-host", "private pupil", "INJECT", "postgres://"} {
			if strings.Contains(output.String()+w.Body.String(), s) {
				t.Fatalf("private diagnostic escaped: %s", s)
			}
		}
	}
}

func TestNotificationListFailureStages(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	for _, stage := range []string{"begin", "count", "list", "scan", "rows", "commit"} {
		t.Run(stage, func(t *testing.T) {
			output.Reset()
			db, mock := classAccessDB(t)
			failure := privateNotificationError{"42P01"}
			begin := mock.ExpectBegin()
			if stage == "begin" {
				begin.WillReturnError(failure)
			} else {
				count := mock.ExpectQuery(`SELECT COUNT\(\*\) FILTER`).WithArgs("admin", "admin")
				if stage == "count" {
					count.WillReturnError(failure)
				} else {
					count.WillReturnRows(sqlmock.NewRows([]string{"unread", "latest"}).AddRow(0, 0))
					list := mock.ExpectQuery(`SELECT n.id,n.event_type`).WithArgs("admin", "admin")
					if stage == "list" {
						list.WillReturnError(failure)
					} else {
						rows := sqlmock.NewRows([]string{"id", "event", "class_name", "session_name", "term_name", "pupil_name", "created", "class", "session", "term", "student", "unread"})
						if stage == "scan" {
							rows.AddRow("not-an-id", "publish", "JSS 1", "2026/2027", "First Term", "Sample Child", nil, 1, 1, 1, nil, true)
						}
						if stage == "rows" {
							rows.AddRow(1, "publish", "JSS 1", "2026/2027", "First Term", "Sample Child", nil, 1, 1, 1, nil, true)
							rows.RowError(0, failure)
						}
						list.WillReturnRows(rows)
					}
				}
				if stage == "commit" {
					mock.ExpectCommit().WillReturnError(failure)
				} else {
					mock.ExpectRollback()
				}
			}
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/api/notifications", nil), "admin", "admin")
			w := httptest.NewRecorder()
			(&PortalNotificationHandler{DB: db}).List(w, req)
			if w.Code != 503 || !strings.Contains(output.String(), "stage="+stage+" ") {
				t.Fatal(w.Code, output.String(), w.Body.String())
			}
			if strings.Contains(output.String(), "private-password") {
				t.Fatal("raw DB error logged")
			}
		})
	}
}

func TestDBRoleDemotionInvalidatesExistingOfficeToken(t *testing.T) {
	db := migratedDB(t)
	t.Setenv("JWT_SECRET", "role-demotion-integration-signing-secret")
	helpers.SetSessionDB(db)
	defer helpers.SetSessionDB(nil)
	employee := insertActivationTeacher(t, db, "demoted@example.invalid")
	if _, err := db.Exec(`UPDATE teachers SET employee_role='Admin Staff' WHERE id=$1`, employee); err != nil {
		t.Fatal(err)
	}
	token, err := helpers.GenerateToken(fmt.Sprint(employee), "staff")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := helpers.ValidateToken(token); !ok {
		t.Fatal("test session was not initially valid")
	}
	// A parent identity may have the same numeric primary key; do not sign it out.
	parentToken, err := helpers.GenerateToken(fmt.Sprint(employee), "parent")
	if err != nil {
		t.Fatal(err)
	}
	r := mux.SetURLVars(httptest.NewRequest("PUT", "/teacher/role", strings.NewReader(`{"employee_role":"Subject Teacher"}`)), map[string]string{"id": fmt.Sprint(employee)})
	w := httptest.NewRecorder()
	(&TeacherHandler{DB: db}).UpdateTeacherRole(w, middleware.WithIdentity(r, "admin", "admin"))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, _, ok := helpers.ValidateToken(token); ok {
		t.Fatal("demoted employee retained office token")
	}
	if _, _, ok := helpers.ValidateToken(parentToken); !ok {
		t.Fatal("unrelated parent session revoked")
	}
	// The real auth guard must reject the captured old token, not just hide controls.
	old := httptest.NewRequest("GET", "/admin-staff/dashboard", nil)
	old.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	denied := httptest.NewRecorder()
	middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("demoted token reached office handler") }))).ServeHTTP(denied, old)
	if denied.Code != 401 {
		t.Fatal(denied.Code)
	}
	// Model a concurrent login that read the old role before demotion and persisted
	// a new session afterward. A live role check must reject this late stale token.
	lateToken, err := helpers.GenerateToken(fmt.Sprint(employee), "staff")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := helpers.ValidateToken(lateToken); ok {
		t.Fatal("late stale office session survived current-role check")
	}
	validTeacher, err := helpers.GenerateToken(fmt.Sprint(employee), "teacher")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := helpers.ValidateToken(validTeacher); !ok {
		t.Fatal("current teacher role refused")
	}
	officeToken, err := helpers.GenerateToken("admin_staff", "staff")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := helpers.ValidateToken(officeToken); !ok {
		t.Fatal("configured office identity confused with employee row")
	}
	if _, err := db.Exec(`UPDATE teachers SET employee_role='Admin Staff' WHERE id=$1`, employee); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := helpers.ValidateToken(validTeacher); ok {
		t.Fatal("old teacher session valid after promotion to office")
	}
}
