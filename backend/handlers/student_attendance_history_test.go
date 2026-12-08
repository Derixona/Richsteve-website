package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestStudentAttendanceHistoryAccess(t *testing.T) {
	for _, tc := range []struct {
		name, role, path string
		allowed          bool
		status           int
	}{
		{"non teacher", "admin", "?month=2026-12", false, 403},
		{"wrong class", "teacher", "?class_id=99&month=2026-12", false, 403},
		{"invalid month", "teacher", "?month=2026-13", false, 400},
		{"invalid offset", "teacher", "?month=2026-12&offset=-1", false, 400},
		{"invalid class", "teacher", "?class_id=no&month=2026-12", false, 400},
		{"no leadership assignment", "teacher", "?month=2026-12", false, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := classAccessDB(t)
			if tc.role == "teacher" {
				mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			}
			if tc.name == "wrong class" {
				mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments`).WithArgs(5, 99).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
			}
			if tc.name == "no leadership assignment" {
				mock.ExpectQuery(`SELECT class_id FROM class_teacher_assignments`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"class_id"}))
			}
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/teacher/attendance/history"+tc.path, nil), "5", tc.role)
			NewStudentAttendanceHandler(db).GetClassAttendanceHistory(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("got %d want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}

func TestStudentAttendanceHistoryRowsAndPagination(t *testing.T) {
	for _, count := range []int{0, 1, 101} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			db, mock := classAccessDB(t)
			mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			mock.ExpectQuery(`SELECT class_id FROM class_teacher_assignments`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"class_id"}).AddRow(2))
			mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments`).WithArgs(5, 2).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			rows := sqlmock.NewRows([]string{"student_id", "full_name", "reg_number", "date", "period", "status", "marked_at"})
			for i := 0; i < count; i++ {
				rows.AddRow(101+i, "Ada Okoro", fmt.Sprintf("REG-%d", i), "2026-12-07", "morning", "present", time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
			}
			mock.ExpectQuery(`(?s)FROM student_attendance sa.*WHERE sa.class_id = \$1 AND sa.attendance_date >= \$2::date AND sa.attendance_date < \$3::date.*LIMIT \$4 OFFSET \$5`).WithArgs(2, "2026-12-01", "2027-01-01", 101, 100).WillReturnRows(rows)
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/teacher/attendance/history?month=2026-12&offset=100", nil), "5", "teacher")
			NewStudentAttendanceHandler(db).GetClassAttendanceHistory(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), fmt.Sprintf(`"has_more":%v`, count > 100)) {
				t.Fatal(rec.Body.String())
			}
			expected := count
			if expected > 100 {
				expected = 100
			}
			if got := strings.Count(rec.Body.String(), `"student_id"`); got != expected {
				t.Fatalf("got %d rows want %d", got, expected)
			}
		})
	}
}

func TestStudentAttendanceHistoryDatabaseFailure(t *testing.T) {
	db, mock := classAccessDB(t)
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments`).WithArgs(5, 2).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`(?s)FROM student_attendance sa`).WillReturnError(errors.New("private database detail"))
	rec := httptest.NewRecorder()
	req := middleware.WithIdentity(httptest.NewRequest("GET", "/teacher/attendance/history?class_id=2&month=2026-12", nil), "5", "teacher")
	NewStudentAttendanceHandler(db).GetClassAttendanceHistory(rec, req)
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "private database detail") {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}
