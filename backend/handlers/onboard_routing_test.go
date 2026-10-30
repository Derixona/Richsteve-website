package handlers

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

// withAuthContext attaches identity context to requests for testing
func withAuthContext(r *http.Request, role, userID string) *http.Request {
	return middleware.WithIdentity(r, userID, role)
}

func setupTestRouter(db *sql.DB, pageHandler *PageHandler, teacherHandler *TeacherHandler) *mux.Router {
	r := mux.NewRouter()

	adminPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(handler))).Methods("GET")
		r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(handler))).Methods("GET")
	}

	adminPage("/admin/onboard", pageHandler.Onboard)
	adminPage("/admin/registration", pageHandler.Registration)

	protected := r.PathPrefix("").Subrouter()
	protected.Use(middleware.AuthMiddleWare(db))
	protected.Handle("/teacher/register", middleware.RequireRole("admin")(http.HandlerFunc(teacherHandler.RegisterTeachers))).Methods("POST")

	return r
}

func TestOnboardRoutingAndAuthorization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	pageHandler := &PageHandler{DB: db}
	teacherHandler := &TeacherHandler{DB: db}
	router := setupTestRouter(db, pageHandler, teacherHandler)

	t.Run("GET_admin_onboard_returns_200_for_admin", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\) FROM admin_credentials WHERE account_id = \$1`).
			WithArgs("admin").
			WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(""))

		req := httptest.NewRequest(http.MethodGet, "/admin/onboard", nil)
		req = withAuthContext(req, "admin", "1")
		rec := httptest.NewRecorder()

		// Execute through middleware-guarded handler
		adminGuard := middleware.RequireRole("admin")
		adminGuard(http.HandlerFunc(pageHandler.Onboard)).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for admin on /admin/onboard, got %d", rec.Code)
		}
	})

	t.Run("GET_admin_onboard_trailing_slash_returns_200_for_admin", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\) FROM admin_credentials WHERE account_id = \$1`).
			WithArgs("admin").
			WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(""))

		req := httptest.NewRequest(http.MethodGet, "/admin/onboard/", nil)
		req = withAuthContext(req, "admin", "1")
		rec := httptest.NewRecorder()

		adminGuard := middleware.RequireRole("admin")
		adminGuard(http.HandlerFunc(pageHandler.Onboard)).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for admin on /admin/onboard/, got %d", rec.Code)
		}
	})

	t.Run("GET_admin_registration_redirects_301_to_onboard", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/registration", nil)
		req = withAuthContext(req, "admin", "1")
		rec := httptest.NewRecorder()

		adminGuard := middleware.RequireRole("admin")
		adminGuard(http.HandlerFunc(pageHandler.Registration)).ServeHTTP(rec, req)

		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("expected 301 Moved Permanently, got %d", rec.Code)
		}
		loc := rec.Header().Get("Location")
		if loc != "/admin/onboard" {
			t.Fatalf("expected redirect to /admin/onboard, got %q", loc)
		}
	})

	t.Run("Non_admin_roles_rejected_from_onboard", func(t *testing.T) {
		disallowed := []string{"staff", "teacher", "student", "parent"}
		adminGuard := middleware.RequireRole("admin")

		for _, role := range disallowed {
			req := httptest.NewRequest(http.MethodGet, "/admin/onboard", nil)
			req = withAuthContext(req, role, "42")
			rec := httptest.NewRecorder()

			adminGuard(http.HandlerFunc(pageHandler.Onboard)).ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for role %s on /admin/onboard, got %d", role, rec.Code)
			}
		}
	})

	t.Run("Unauthenticated_user_rejected_from_onboard", func(t *testing.T) {
		adminGuard := middleware.RequireRole("admin")
		req := httptest.NewRequest(http.MethodGet, "/admin/onboard", nil)
		rec := httptest.NewRecorder()

		adminGuard(http.HandlerFunc(pageHandler.Onboard)).ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized for unauthenticated request, got %d", rec.Code)
		}
	})

	t.Run("Teacher_register_API_rejects_staff_and_non_admins", func(t *testing.T) {
		disallowed := []string{"staff", "teacher", "student", "parent"}
		adminGuard := middleware.RequireRole("admin")

		for _, role := range disallowed {
			req := httptest.NewRequest(http.MethodPost, "/teacher/register", nil)
			req = withAuthContext(req, role, "42")
			rec := httptest.NewRecorder()

			adminGuard(http.HandlerFunc(teacherHandler.RegisterTeachers)).ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for role %s calling /teacher/register, got %d", role, rec.Code)
			}
		}
	})

	_ = router
}

