package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Drive the real route table, auth and signed-session checks; no file may reach
// a handler/database write. Global policy continues to reject student sessions.
func TestStudentUploadTombstoneRoutes(t *testing.T) {
	for _, path := range []string{"/student/avatar", "/student/avatar/"} {
		for _, method := range []string{"POST", "PUT", "GET"} {
			for _, role := range []string{"admin", "staff", "student", "teacher", "parent", ""} {
				t.Run(method+path+role, func(t *testing.T) {
					id := ""
					if role != "" {
						id = roleID(role)
					}
					f := newAvatarRouteFixture(t, avatarRouteCase{userID: id, role: role})
					req := httptest.NewRequest(method, path, strings.NewReader("not an image"))
					req.Header.Set("Content-Type", "multipart/form-data; boundary=not-parsed")
					if f.token != "" {
						req.AddCookie(&http.Cookie{Name: "auth_token", Value: f.token})
					}
					w := httptest.NewRecorder()
					newRouter(f.db).ServeHTTP(w, req)
					want := 410
					if role == "" {
						want = 401
					}
					if role == "student" {
						want = 403
					}
					if w.Code != want {
						t.Fatalf("want %d got %d: %s", want, w.Code, w.Body.String())
					}
					if want == 410 && !strings.Contains(w.Body.String(), "uploads are disabled") {
						t.Fatal(w.Body.String())
					}
				})
			}
		}
	}
}

func TestPublicRegistrationDoesNotAcceptStudentMultipartFiles(t *testing.T) {
	for _, path := range []string{"/apply", "/register"} {
		req := httptest.NewRequest("POST", path, strings.NewReader("--test\r\nContent-Disposition: form-data; name=\"avatar\"; filename=\"student.png\"\r\nContent-Type: image/png\r\n\r\nnot-a-real-image\r\n--test--\r\n"))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
		w := httptest.NewRecorder()
		newRouter(nil).ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("%s got %d: %s", path, w.Code, w.Body.String())
		}
	}
}
