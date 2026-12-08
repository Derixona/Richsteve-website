package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"
)

// A retired upload must never read a body or touch storage/the database.
type unreadStudentUpload struct{ t *testing.T }

func (b unreadStudentUpload) Read([]byte) (int, error) {
	b.t.Fatal("disabled upload read request body")
	return 0, nil
}
func (b unreadStudentUpload) Close() error { return nil }

func TestStudentAvatarDisabledForEveryRoleWithoutReadingBody(t *testing.T) {
	for _, role := range []string{"admin", "staff", "student", "teacher", "parent", ""} {
		t.Run(role, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/student/avatar", nil)
			r.Body = unreadStudentUpload{t}
			r.Header.Set("Content-Type", "multipart/form-data; boundary=never-read")
			if role != "" {
				r = middleware.WithIdentity(r, "7", role)
			}
			w := httptest.NewRecorder()
			(&AdminSettingsHandler{}).UpdateStudentAvatar(w, r)
			want := 410
			if role == "" {
				want = 401
			}
			if w.Code != want {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			if role != "" && !strings.Contains(w.Body.String(), "uploads are disabled") {
				t.Fatal(w.Body.String())
			}
		})
	}
}

func TestStudentImportRejectsFileColumnsBeforeDatabaseAccess(t *testing.T) {
	for _, column := range []string{"passport", "avatar", "avatar_path", "passport_url", "image", "photo", "academic_result", "document", "file", "guardian_name", ""} {
		t.Run(column, func(t *testing.T) {
			csv := "full_name,reg_number,class,session," + column + "\nAda Okoro,A1,Primary 4,2026/2027,https://example.invalid/never-fetch.jpg"
			for _, confirm := range []bool{false, true} {
				body, _ := json.Marshal(map[string]interface{}{"csv": csv, "confirm": confirm})
				r := middleware.WithIdentity(httptest.NewRequest("POST", "/student/import", strings.NewReader(string(body))), "admin_staff", "staff")
				w := httptest.NewRecorder()
				(&StudentHandler{}).ImportRecords(w, r)
				if w.Code != 400 || !strings.Contains(w.Body.String(), "unsupported CSV column") {
					t.Fatalf("got %d: %s", w.Code, w.Body.String())
				}
			}
		})
	}
}

func TestStudentInformationOnlyCSVSupportsOptionalGender(t *testing.T) {
	for _, text := range []string{
		"full_name,reg_number,class,session\nAda Okoro,A1,Primary 4,2026/2027",
		"full_name,reg_number,class,session,gender\nAda Okoro,A1,Primary 4,2026/2027,female",
		"gender,session,class,reg_number,full_name\nfemale,2026/2027,Primary 4,A1,Ada Okoro",
	} {
		rows, err := parseStudentRecords(text)
		if err != nil || len(rows) != 1 || rows[0].FullName != "Ada Okoro" {
			t.Fatalf("%+v %v", rows, err)
		}
	}
}
