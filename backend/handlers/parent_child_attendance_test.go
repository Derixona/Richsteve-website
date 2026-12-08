package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestParentChildAttendanceRequiresVerifiedOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, role, query string
		dbFailure         bool
		status            int
	}{
		{"student cannot use parent endpoint", "student", "?child_id=42", false, 403},
		{"teacher cannot use parent endpoint", "teacher", "?child_id=42", false, 403},
		{"no session", "", "?child_id=42", false, 403},
		{"missing child", "parent", "", false, 400},
		{"invalid child", "parent", "?child_id=abc", false, 400},
		{"negative child", "parent", "?child_id=-2", false, 400},
		{"unlinked or unverified child", "parent", "?child_id=42", false, 403},
		{"relationship read failure", "parent", "?child_id=42", true, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := classAccessDB(t)
			if tc.role == "parent" && tc.query == "?child_id=42" {
				q := mock.ExpectQuery(`SELECT EXISTS.*FROM parent_children WHERE parent_id = \$1 AND student_id = \$2 AND verification_status = 'verified'`).WithArgs("7", 42)
				if tc.dbFailure {
					q.WillReturnError(errors.New("private connection details"))
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
				}
			}
			req := httptest.NewRequest("GET", "/parent/child-attendance"+tc.query, nil)
			if tc.role != "" {
				req = middleware.WithIdentity(req, "7", tc.role)
			}
			rec := httptest.NewRecorder()
			NewStudentAttendanceHandler(db).GetParentChildAttendance(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("got %d want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "private connection details") {
				t.Fatal("database details leaked")
			}
			// No attendance read or write is expected on any refused request.
		})
	}
}

func TestParentAndStudentAttendanceResponsesMatch(t *testing.T) {
	var responses []map[string]interface{}
	for _, role := range []string{"parent", "student"} {
		db, mock := classAccessDB(t)
		if role == "parent" {
			mock.ExpectQuery(`SELECT EXISTS.*verification_status = 'verified'`).WithArgs("7", 42).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
		}
		mock.ExpectQuery(`(?s)SELECT attendance_date, period, status.*WHERE student_id = \$1`).WithArgs(42).WillReturnRows(sqlmock.NewRows([]string{"attendance_date", "period", "status"}).
			AddRow(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), "morning", "present").AddRow(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), "closing", "absent"))
		mock.ExpectQuery(`(?s)SELECT DISTINCT attendance_date.*WHERE student_id = \$1`).WithArgs(42).WillReturnRows(sqlmock.NewRows([]string{"attendance_date"}).AddRow(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)))
		req := httptest.NewRequest("GET", "/attendance?child_id=42&month=2026-12", nil)
		id := "7"
		if role == "student" {
			id = "42"
		}
		req = middleware.WithIdentity(req, id, role)
		rec := httptest.NewRecorder()
		h := NewStudentAttendanceHandler(db)
		if role == "parent" {
			h.GetParentChildAttendance(rec, req)
		} else {
			h.GetStudentMyAttendance(rec, req)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", role, rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		responses = append(responses, body)
	}
	a, _ := json.Marshal(responses[0])
	b, _ := json.Marshal(responses[1])
	if string(a) != string(b) {
		t.Fatalf("parent and child views diverge:\n%s\n%s", a, b)
	}
	if responses[0]["student_id"] != float64(42) || responses[0]["month_param"] != "2026-12" {
		t.Fatal(responses[0])
	}
}

func TestParentDashboardIncludesCompactAttendanceOnlyForLinkedChildren(t *testing.T) {
	for _, hasChild := range []bool{false, true} {
		view := map[string]interface{}{"Title": "Parent Dashboard"}
		if hasChild {
			view["Children"] = []childSummary{{ID: 42, FullName: "Ada", Class: "Primary 1"}}
			view["SelectedChildID"] = 42
			view["ChildName"] = "Ada"
		}
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", "/parent/dashboard", nil), "7", "parent")
		renderPortalPage(rec, req, view)
		if rec.Code != 200 {
			t.Fatalf("%d: %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "data-child-attendance") != hasChild {
			t.Fatalf("attendance mount present=%v for hasChild=%v", strings.Contains(rec.Body.String(), "data-child-attendance"), hasChild)
		}
		if hasChild && !strings.Contains(rec.Body.String(), "/parent/dashboard?child_id=42#child-attendance") {
			t.Fatal("per-child attendance action missing")
		}
	}
}
