package middleware

import (
	"github.com/DATA-DOG/go-sqlmock"
	"net/http"
	"net/http/httptest"
	"school-backend/helpers"
	"testing"
	"time"
)

func TestPrivateResponsesRefuseStorageBeforeAuthentication(t *testing.T) {
	for _, accept := range []string{"application/json", "text/html"} {
		r := httptest.NewRequest("GET", "/admin/results", nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		AuthMiddleWare(nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unauthenticated request reached handler") })).ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Pragma") != "no-cache" || w.Header().Get("Expires") != "0" {
			t.Fatalf("missing private response policy: %v", w.Header())
		}
	}
}

func TestPrivateResponsePolicyCoversSuccessAndRoleDenial(t *testing.T) {
	t.Setenv("JWT_SECRET", "private-response-test-signing-secret")
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	helpers.SetSessionDB(db)
	defer helpers.SetSessionDB(nil)
	token, _, err := helpers.GenerateJWT("7", "teacher")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{200, 403} {
		mock.ExpectQuery(`FROM sessions WHERE token = \$1`).WithArgs(token).WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))
		next := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200); w.Write([]byte("private record")) }))
		if status == 403 {
			next = RequireRole("admin")(next)
		}
		r := httptest.NewRequest("GET", "/private", nil)
		r.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
		w := httptest.NewRecorder()
		AuthMiddleWare(db)(next).ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d headers %v", w.Code, w.Header())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
