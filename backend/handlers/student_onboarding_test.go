package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPhase28_StudentOnboardingStatusDetection(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	handler := &StudentHandler{DB: db}

	t.Run("Scenario A: Student with valid registration passport", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\), is_first_login, COALESCE\(uniform_exception_status, ''\) FROM students WHERE id = \$1`).
			WithArgs("42").
			WillReturnRows(sqlmock.NewRows([]string{"avatar_path", "is_first_login", "uniform_exception_status"}).
				AddRow("/static/uploads/avatars/student_42_1700000000.png", true, ""))

		req := httptest.NewRequest(http.MethodGet, "/student/onboarding-status", nil)
		req = middleware.WithIdentity(req, "42", "student")
		rec := httptest.NewRecorder()

		handler.GetOnboardingStatus(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to parse response JSON: %v", err)
		}

		if res["passport_exists"] != true {
			t.Errorf("expected passport_exists to be true, got %v", res["passport_exists"])
		}
		if res["passport_reference_valid"] != true {
			t.Errorf("expected passport_reference_valid to be true, got %v", res["passport_reference_valid"])
		}
		if res["password_change_required"] != true {
			t.Errorf("expected password_change_required to be true, got %v", res["password_change_required"])
		}
		if res["first_login_setup_complete"] != false {
			t.Errorf("expected first_login_setup_complete to be false (password not changed), got %v", res["first_login_setup_complete"])
		}
		if res["scenario"] != "A" {
			t.Errorf("expected scenario 'A', got %v", res["scenario"])
		}
	})

	t.Run("Scenario B: Student without passport photograph", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\), is_first_login, COALESCE\(uniform_exception_status, ''\) FROM students WHERE id = \$1`).
			WithArgs("43").
			WillReturnRows(sqlmock.NewRows([]string{"avatar_path", "is_first_login", "uniform_exception_status"}).
				AddRow("", true, ""))

		req := httptest.NewRequest(http.MethodGet, "/student/onboarding-status", nil)
		req = middleware.WithIdentity(req, "43", "student")
		rec := httptest.NewRecorder()

		handler.GetOnboardingStatus(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to parse response JSON: %v", err)
		}

		if res["passport_exists"] != false {
			t.Errorf("expected passport_exists to be false, got %v", res["passport_exists"])
		}
		if res["passport_reference_valid"] != false {
			t.Errorf("expected passport_reference_valid to be false, got %v", res["passport_reference_valid"])
		}
		if res["password_change_required"] != true {
			t.Errorf("expected password_change_required to be true, got %v", res["password_change_required"])
		}
		if res["first_login_setup_complete"] != false {
			t.Errorf("expected first_login_setup_complete to be false, got %v", res["first_login_setup_complete"])
		}
		if res["scenario"] != "B" {
			t.Errorf("expected scenario 'B', got %v", res["scenario"])
		}
	})

	t.Run("Completed Onboarding: Valid passport and password changed", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\), is_first_login, COALESCE\(uniform_exception_status, ''\) FROM students WHERE id = \$1`).
			WithArgs("44").
			WillReturnRows(sqlmock.NewRows([]string{"avatar_path", "is_first_login", "uniform_exception_status"}).
				AddRow("/static/uploads/avatars/student_44_1700000000.png", false, ""))

		req := httptest.NewRequest(http.MethodGet, "/student/onboarding-status", nil)
		req = middleware.WithIdentity(req, "44", "student")
		rec := httptest.NewRecorder()

		handler.GetOnboardingStatus(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to parse response JSON: %v", err)
		}

		if res["first_login_setup_complete"] != true {
			t.Errorf("expected first_login_setup_complete to be true, got %v", res["first_login_setup_complete"])
		}
	})
}

func TestPhase28_ServerSideOnboardingEnforcement(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success"}`))
	})

	guardedHandler := middleware.RequireStudentOnboardingComplete(db)(dummyHandler)

	t.Run("Blocks student with incomplete onboarding", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\), is_first_login, COALESCE\(uniform_exception_status, ''\) FROM students WHERE id = \$1`).
			WithArgs("101").
			WillReturnRows(sqlmock.NewRows([]string{"avatar_path", "is_first_login", "uniform_exception_status"}).
				AddRow("", true, ""))

		req := httptest.NewRequest(http.MethodPost, "/payment/initialize", nil)
		req = middleware.WithIdentity(req, "101", "student")
		rec := httptest.NewRecorder()

		guardedHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for incomplete onboarding, got %d", rec.Code)
		}
	})

	t.Run("Permits student with completed onboarding", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\), is_first_login, COALESCE\(uniform_exception_status, ''\) FROM students WHERE id = \$1`).
			WithArgs("102").
			WillReturnRows(sqlmock.NewRows([]string{"avatar_path", "is_first_login", "uniform_exception_status"}).
				AddRow("/static/uploads/avatars/student_102.png", false, ""))

		req := httptest.NewRequest(http.MethodPost, "/payment/initialize", nil)
		req = middleware.WithIdentity(req, "102", "student")
		rec := httptest.NewRecorder()

		guardedHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for complete onboarding, got %d", rec.Code)
		}
	})

	t.Run("Non-student role bypasses student onboarding guard", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/payment/initialize", nil)
		req = middleware.WithIdentity(req, "1", "admin")
		rec := httptest.NewRecorder()

		guardedHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for non-student, got %d", rec.Code)
		}
	})
}
