package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgconn"

	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
)

var (
	missingTable = &pgconn.PgError{Code: "42P01", Message: "relation does not exist"}
	testPDF      = []byte("%PDF-1.4\nthis is a pdf\n")
	// A one-pixel PNG, which validateAvatarFile really decodes.
	testPNG = []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x60, 0x60, 0x60, 0x60,
		0x00, 0x00, 0x00, 0x05, 0x00, 0x01, 0xa5, 0xf6, 0x45, 0x40, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
)

func mockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})
	return db, mock
}

func publishBody() string {
	return `{"academic_session":"2026/2027","mr_name":"Ada","mr_photo":"a.jpg","miss_name":"Bola","miss_photo":"b.jpg","joint_photo":"/static/uploads/royalty/c.png","is_published":true,"consent_confirmed":true,"coronation_date":"2026-12-01","description":"d"}`
}

func publishAs(t *testing.T, h *RoyaltyHandler, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/royalty/publish", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.PublishRoyalty(rec, middleware.WithIdentity(req, "admin", role))
	return rec
}

// ---- RSA-002: royalty ------------------------------------------------------

func TestRoyaltyPublishPersistsEveryFieldAndRecordsWho(t *testing.T) {
	db, mock := mockDB(t)
	// Publishing withdraws the previous showcase first, in one transaction.
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE school_royalty SET is_published = FALSE`).
		WithArgs("admin").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`INSERT INTO school_royalty`).
		WithArgs("2026/2027", "Ada", "a.jpg", "Bola", "b.jpg", "/static/uploads/royalty/c.png", true, "2026-12-01", "d", "admin").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectCommit()
	rec := publishAs(t, NewRoyaltyHandler(db), "admin", publishBody())
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}

// The heart of RSA-002: a failed write is reported as a failure, and nothing is kept
// anywhere that a later read could mistake for the record.
func TestRoyaltyPublishFailureIsNeverReportedAsSuccess(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"database error", errors.New("connection reset"), http.StatusInternalServerError},
		{"table missing", missingTable, http.StatusServiceUnavailable},
		{"column missing", &pgconn.PgError{Code: "42703"}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE school_royalty SET is_published = FALSE`).
				WithArgs("admin").
				WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectQuery(`INSERT INTO school_royalty`).WillReturnError(c.err)
			mock.ExpectRollback()
			h := NewRoyaltyHandler(db)
			rec := publishAs(t, h, "admin", publishBody())
			if rec.Code != c.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "success") {
				t.Fatalf("a failed write claimed success: %s", rec.Body.String())
			}

			// Read back: the failed names must not appear from any fallback.
			mock.ExpectQuery(`FROM school_royalty`).WillReturnError(sql.ErrNoRows)
			read := httptest.NewRecorder()
			h.GetCurrentRoyalty(read, httptest.NewRequest(http.MethodGet, "/api/royalty/current", nil))
			if strings.Contains(read.Body.String(), "Ada") {
				t.Fatalf("an unsaved winner is being served from memory: %s", read.Body.String())
			}
		})
	}
}

func TestRoyaltyRefusesNonStaffRoles(t *testing.T) {
	db, _ := mockDB(t)
	h := NewRoyaltyHandler(db)
	for _, role := range []string{"teacher", "student", "parent", ""} {
		if rec := publishAs(t, h, role, publishBody()); rec.Code != http.StatusForbidden {
			t.Errorf("role %q publishing got %d", role, rec.Code)
		}
	}
}

// Both kinds of admin-staff account may publish like the main admin: the env
// office account (user ID "admin_staff") and an Admin Staff employee stored
// in the teachers table (numeric user ID, role "staff"). A teacher may not.
func TestRoyaltyAdminStaffMayPublishButTeacherMayNot(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE school_royalty SET is_published = FALSE`).
		WithArgs("admin_staff").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`INSERT INTO school_royalty`).
		WithArgs("2026/2027", "Ada", "a.jpg", "Bola", "b.jpg", "/static/uploads/royalty/c.png", true, "2026-12-01", "d", "admin_staff").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	mock.ExpectCommit()
	req := httptest.NewRequest(http.MethodPost, "/api/royalty/publish", strings.NewReader(publishBody()))
	rec := httptest.NewRecorder()
	NewRoyaltyHandler(db).PublishRoyalty(rec, middleware.WithIdentity(req, "admin_staff", "staff"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin-staff publish: got %d: %s", rec.Code, rec.Body.String())
	}

	db2, _ := mockDB(t)
	req2 := httptest.NewRequest(http.MethodPost, "/api/royalty/publish", strings.NewReader(publishBody()))
	rec2 := httptest.NewRecorder()
	NewRoyaltyHandler(db2).PublishRoyalty(rec2, middleware.WithIdentity(req2, "7", "teacher"))
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("teacher publish: got %d, want 403", rec2.Code)
	}

	// An Admin Staff employee (teachers-table row: numeric ID, role "staff")
	// publishes too, attributed to their own record ID.
	db3, mock3 := mockDB(t)
	mock3.ExpectBegin()
	mock3.ExpectExec(`UPDATE school_royalty SET is_published = FALSE`).
		WithArgs("42").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock3.ExpectQuery(`INSERT INTO school_royalty`).
		WithArgs("2026/2027", "Ada", "a.jpg", "Bola", "b.jpg", "/static/uploads/royalty/c.png", true, "2026-12-01", "d", "42").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
	mock3.ExpectCommit()
	req3 := httptest.NewRequest(http.MethodPost, "/api/royalty/publish", strings.NewReader(publishBody()))
	rec3 := httptest.NewRecorder()
	NewRoyaltyHandler(db3).PublishRoyalty(rec3, middleware.WithIdentity(req3, "42", "staff"))
	if rec3.Code != http.StatusCreated {
		t.Fatalf("admin-staff employee publish: got %d: %s", rec3.Code, rec3.Body.String())
	}
}

func TestRoyaltyValidation(t *testing.T) {
	long := strings.Repeat("x", 151)
	cases := map[string]string{
		"bad session":          `{"academic_session":"2026"}`,
		"non consecutive":      `{"academic_session":"2026/2029"}`,
		"long name":            `{"academic_session":"2026/2027","mr_name":"` + long + `"}`,
		"url as photo":         `{"academic_session":"2026/2027","mr_photo":"https://evil.example/x.jpg"}`,
		"traversal photo":      `{"academic_session":"2026/2027","mr_photo":"../../secret.jpg"}`,
		"bad date":             `{"academic_session":"2026/2027","coronation_date":"tomorrow"}`,
		"published no names":   `{"academic_session":"2026/2027","is_published":true,"mr_photo":"a.jpg","miss_photo":"b.jpg","joint_photo":"c.jpg"}`,
		"published no photo":   `{"academic_session":"2026/2027","is_published":true,"mr_name":"A","miss_name":"B","mr_photo":"a.jpg"}`,
		"published no consent": `{"academic_session":"2026/2027","is_published":true,"mr_name":"A","miss_name":"B","mr_photo":"a.jpg","miss_photo":"b.jpg","joint_photo":"c.jpg"}`,
		"malformed":            `{`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			db, _ := mockDB(t) // no expectation: nothing may reach the database
			if rec := publishAs(t, NewRoyaltyHandler(db), "admin", body); rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRoyaltyDraftMayBeIncomplete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(`INSERT INTO school_royalty`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	rec := publishAs(t, NewRoyaltyHandler(db), "admin", `{"academic_session":"2026/2027","mr_name":"Only one so far"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "draft") {
		t.Errorf("the admin is not told this is only a draft: %s", rec.Body.String())
	}
}

// RSA-014: nothing published means no named person and no photograph of a real
// student on the homepage.
func TestRoyaltyPlaceholderShowsNoStudentPhotographs(t *testing.T) {
	for name, readErr := range map[string]error{"none published": sql.ErrNoRows, "table missing": missingTable} {
		t.Run(name, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectQuery(`FROM school_royalty`).WillReturnError(readErr)
			rec := httptest.NewRecorder()
			NewRoyaltyHandler(db).GetCurrentRoyalty(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("got %d", rec.Code)
			}
			var got RoyaltyData
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.IsPublished || got.MrPhoto != "" || got.MissPhoto != "" || got.JointPhoto != "" {
				t.Fatalf("placeholder carries content: %+v", got)
			}
		})
	}
}

// RSA-025: the read goes straight to the table, with no catalogue probe first.
func TestRoyaltyReadIsOneQueryAndAnOutageIsAnError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(`FROM school_royalty`).WillReturnError(errors.New("connection reset"))
	rec := httptest.NewRecorder()
	NewRoyaltyHandler(db).GetCurrentRoyalty(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("an outage answered %d", rec.Code)
	}
}

func TestRoyaltyPhotoIsServedOnlyWhilePublished(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	if err := os.MkdirAll(filepath.Join(root, "royalty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "royalty", "w.png"), testPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		published bool
		want      int
	}{{true, http.StatusOK}, {false, http.StatusNotFound}} {
		db, mock := mockDB(t)
		mock.ExpectQuery(`FROM school_royalty`).WithArgs("/static/uploads/royalty/w.png").
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(c.published))
		req := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/api/royalty/photo/w.png", nil), map[string]string{"file": "w.png"})
		rec := httptest.NewRecorder()
		NewRoyaltyHandler(db).ServeRoyaltyPhoto(rec, req)
		if rec.Code != c.want {
			t.Errorf("published=%v: got %d, want %d", c.published, rec.Code, c.want)
		}
	}
}

// ---- RSA-003 / RSA-012: admission documents ---------------------------------

func documentRequest(role string, id string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/registration/"+id+"/document", nil)
	req = mux.SetURLVars(req, map[string]string{"id": id})
	return middleware.WithIdentity(req, "u1", role)
}

func expectDocumentPath(mock sqlmock.Sqlmock, path string) {
	mock.ExpectQuery(`SELECT COALESCE\(academic_result_path`).WithArgs(9).
		WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow(path))
}

func TestAdminAndStaffCanOpenADocument(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "documents", "r.pdf"), testPDF, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"admin", "staff"} {
		db, mock := mockDB(t)
		expectDocumentPath(mock, "/static/uploads/documents/r.pdf")
		rec := httptest.NewRecorder()
		(&AdmissionDocumentHandler{DB: db, UploadDir: dir}).ServeDocument(rec, documentRequest(role, "9"))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got %d: %s", role, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
			t.Errorf("Content-Type = %q", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") || !strings.Contains(cc, "private") {
			t.Errorf("a confidential document may be cached: %q", cc)
		}
		if !bytes.Equal(rec.Body.Bytes(), testPDF) {
			t.Error("the body is not the stored document")
		}
	}
}

func TestOtherRolesCannotOpenADocument(t *testing.T) {
	for _, role := range []string{"student", "teacher", "parent", ""} {
		db, _ := mockDB(t) // refused before any query
		rec := httptest.NewRecorder()
		(&AdmissionDocumentHandler{DB: db}).ServeDocument(rec, documentRequest(role, "9"))
		if rec.Code != http.StatusForbidden {
			t.Errorf("role %q got %d", role, rec.Code)
		}
	}
}

func TestMissingDocumentsAre404(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"no document on file": "",
		"file has gone":       "/static/uploads/documents/gone.pdf",
		"not a document path": "/static/uploads/avatars/photo.png",
		"traversal in row":    "/static/uploads/documents/../../../secret",
	}
	for name, stored := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := mockDB(t)
			expectDocumentPath(mock, stored)
			rec := httptest.NewRecorder()
			(&AdmissionDocumentHandler{DB: db, UploadDir: dir}).ServeDocument(rec, documentRequest("admin", "9"))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("got %d", rec.Code)
			}
		})
	}
	t.Run("no such application", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(`SELECT COALESCE\(academic_result_path`).WillReturnError(sql.ErrNoRows)
		rec := httptest.NewRecorder()
		(&AdmissionDocumentHandler{DB: db, UploadDir: dir}).ServeDocument(rec, documentRequest("admin", "9"))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d", rec.Code)
		}
	})
}

type fakeDocumentStore struct {
	body        string
	contentType string
	err         error
	asked       string
}

func (f *fakeDocumentStore) OpenDocument(_ context.Context, id string) (io.ReadCloser, string, error) {
	f.asked = id
	if f.err != nil {
		return nil, "", f.err
	}
	return io.NopCloser(strings.NewReader(f.body)), f.contentType, nil
}

func TestDocumentsAreStreamedFromCloudStorageWithoutExposingIt(t *testing.T) {
	db, mock := mockDB(t)
	expectDocumentPath(mock, "/static/uploads/documents/r.pdf")
	store := &fakeDocumentStore{body: "pdf bytes", contentType: "application/pdf"}
	rec := httptest.NewRecorder()
	(&AdmissionDocumentHandler{DB: db, UploadDir: t.TempDir(), Store: store}).ServeDocument(rec, documentRequest("admin", "9"))
	if rec.Code != http.StatusOK || rec.Body.String() != "pdf bytes" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	if store.asked != "documents/r" {
		t.Errorf("asked the store for %q", store.asked)
	}
	if strings.Contains(strings.Join(rec.Header().Values("Location"), ""), "cloudinary") {
		t.Error("the browser was sent to the store")
	}
}

func TestACloudFetchFailureIsAnErrorNotAnEmptyDocument(t *testing.T) {
	db, mock := mockDB(t)
	expectDocumentPath(mock, "/static/uploads/documents/r.pdf")
	store := &fakeDocumentStore{err: errors.New("cloudinary: 401")}
	rec := httptest.NewRecorder()
	(&AdmissionDocumentHandler{DB: db, UploadDir: t.TempDir(), Store: store}).ServeDocument(rec, documentRequest("admin", "9"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "cloudinary") {
		t.Errorf("provider detail reached the browser: %s", rec.Body.String())
	}
}

// RSA-012: the extension and the bytes must agree.
func TestDocumentValidationSniffsContent(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		content []byte
		ok      bool
	}{
		{"real pdf", "r.pdf", testPDF, true},
		{"real png", "r.PNG", testPNG, true},
		{"html named pdf", "r.pdf", []byte("<html><script>alert(1)</script></html>"), false},
		{"png named pdf", "r.pdf", testPNG, false},
		{"exe", "r.exe", []byte("MZ"), false},
		{"empty", "r.pdf", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			part, _ := w.CreateFormFile("academic_result", c.file)
			_, _ = part.Write(c.content)
			_ = w.Close()
			req := httptest.NewRequest(http.MethodPost, "/", &buf)
			req.Header.Set("Content-Type", w.FormDataContentType())
			file, header, err := req.FormFile("academic_result")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if got := validateAdmissionDocument(file, header); (got == nil) != c.ok {
				t.Fatalf("validate = %v, want ok=%v", got, c.ok)
			}
			if c.ok {
				// The reader must be rewound for the store.
				head := make([]byte, 4)
				if _, err := file.Read(head); err != nil || !bytes.Equal(head, c.content[:4]) {
					t.Fatalf("the file was not rewound: %q %v", head, err)
				}
			}
		})
	}
}

// multipartApplication builds a complete application.
func multipartApplication(t *testing.T, avatar, document []byte, documentName string) *http.Request {
	t.Helper()
	return multipartApplicationForClass(t, "JSS 1A", avatar, document, documentName)
}

func multipartApplicationForClass(t *testing.T, class string, avatar, document []byte, documentName string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range map[string]string{
		"full_name": "Ada Okoro", "email": "ada@example.com", "phone_number": "08030000000",
		"class": class, "gender": "female", "date_of_birth": "2012-04-01",
		"guardian_name": "Chukwuemeka Okoro", "guardian_email": "parent@example.com", "guardian_phone": "08031234567",
		"passport_confirmation_type": "compliant", "admission_type": "transfer", "previous_school": "Old School",
	} {
		_ = w.WriteField(k, v)
	}
	part, _ := w.CreateFormFile("avatar", "passport.png")
	_, _ = part.Write(avatar)
	part, _ = w.CreateFormFile("academic_result", documentName)
	_, _ = part.Write(document)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/register", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestABadDocumentIsRefusedBeforeAnythingIsStored(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	handler, mock := newMockedRegistrationHandler(t)
	expectWindow(mock, 4, "2026/2027", true)
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, []byte("<html></html>"), "result.pdf"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("a refused application stored files: %v", entries)
	}
}

// expectChecksBeforeUpload queues everything up to the point files are stored.
func expectChecksBeforeUpload(mock sqlmock.Sqlmock) {
	expectWindow(mock, 4, "2026/2027", true)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM classes WHERE name = $1`)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)`)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

// A storage failure means no application: no row, and a message that says so.
func TestAFailedUploadSubmitsNothingAndSaysSo(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UPLOAD_ROOT", blocker)
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectChecksBeforeUpload(mock) // and deliberately no INSERT
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, testPDF, "result.pdf"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "NOT been submitted") {
		t.Errorf("the applicant is not told: %s", rec.Body.String())
	}
}

func expectApplicationInsert(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`FROM generate_series`).WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))
}

func storedFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	return files
}

// The reference is written, and it names a file that exists. Before this fix the
// path went to a log line and nowhere else.
func TestAnApplicationRecordsItsDocumentAndAnswers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectChecksBeforeUpload(mock)
	expectApplicationInsert(mock)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE students SET avatar_path = $1 WHERE id = $2`)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	var document hashCapture
	mock.ExpectExec(regexp.QuoteMeta(`SET academic_result_path = $1`)).
		WithArgs(&document, "compliant", "", "not_requested", false, "", "not_requested", "transfer", "Old School", 11).
		WillReturnResult(sqlmock.NewResult(0, 1))
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, testPDF, "My Result (final).pdf"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(document.hash, "/static/uploads/documents/result_") || !strings.HasSuffix(document.hash, ".pdf") {
		t.Fatalf("recorded path = %q", document.hash)
	}
	if strings.Contains(document.hash, "Result (final)") {
		t.Errorf("the applicant's own file name was kept: %q", document.hash)
	}
	onDisk := filepath.Join(root, strings.TrimPrefix(document.hash, "/static/uploads/"))
	if got, err := os.ReadFile(onDisk); err != nil || !bytes.Equal(got, testPDF) {
		t.Fatalf("the recorded path does not name the stored file: %v", err)
	}
}

// No orphans in either direction: a failed insert removes the files.
func TestAFailedInsertLeavesNoFilesBehind(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectChecksBeforeUpload(mock)
	mock.ExpectQuery(`FROM generate_series`).WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).WillReturnError(errors.New("connection reset"))
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, testPDF, "result.pdf"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("orphaned files: %v", files)
	}
}

// And a row that could not record its documents is withdrawn, with them.
func TestAnApplicationThatCannotRecordItsDocumentIsWithdrawn(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectChecksBeforeUpload(mock)
	expectApplicationInsert(mock)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE students SET avatar_path = $1 WHERE id = $2`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`SET academic_result_path = $1`)).WillReturnError(&pgconn.PgError{Code: "42703"})
	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM students WHERE id = $1 AND status = 'pending'`)).WithArgs(11).WillReturnResult(sqlmock.NewResult(0, 1))
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, testPDF, "result.pdf"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("orphaned files: %v", files)
	}
}

// ---- RSA-004: durable storage ------------------------------------------------

func TestDeployedEnvironmentsRefuseLocalDisk(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	for _, env := range []string{helpers.EnvProduction, helpers.EnvStaging, "", "typo"} {
		t.Setenv("APP_ENV", env)
		_, err := StoreUpload(context.Background(), "avatars", "a.png", bytes.NewReader(testPNG))
		if !errors.Is(err, ErrDurableStorageUnavailable) {
			t.Errorf("APP_ENV=%q: err = %v", env, err)
		}
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("a deployed environment wrote to disk: %v", files)
	}
}

func TestDeleteUploadStaysInsideTheRoot(t *testing.T) {
	outer := t.TempDir()
	root := filepath.Join(outer, "uploads")
	if err := os.MkdirAll(filepath.Join(root, "documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UPLOAD_ROOT", root)
	secret := filepath.Join(outer, "secret.txt")
	if err := os.WriteFile(secret, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = DeleteUpload(context.Background(), "/static/uploads/../secret.txt")
	if _, err := os.Stat(secret); err != nil {
		t.Fatal("DeleteUpload escaped the upload root")
	}
	if err := DeleteUpload(context.Background(), "/static/uploads/documents/none.pdf"); err != nil {
		t.Fatalf("deleting a file already gone: %v", err)
	}
}

func TestReplacingAnAvatarRemovesTheOldFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	if err := os.MkdirAll(filepath.Join(root, "parents"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "parents", "old.png")
	if err := os.WriteFile(old, testPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(`SELECT COALESCE\(avatar_path`).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("/static/uploads/parents/old.png"))
	mock.ExpectExec(`UPDATE parents SET avatar_path`).WillReturnResult(sqlmock.NewResult(0, 1))

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("avatar", "new.png")
	_, _ = part.Write(testPNG)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/parent/avatar", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	(&ParentHandler{DB: db}).UpdateAvatar(rec, middleware.WithIdentity(req, "5", "parent"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the replaced photograph is still on disk")
	}
}

// ---- Section 16: admission notifications --------------------------------------

func resendRequest(id string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/registration/"+id+"/resend-credentials", nil)
	return mux.SetURLVars(req, map[string]string{"id": id})
}

func TestARetryDeliversAnActivationLink(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	hash := &hashCapture{}
	expectDeliveryStarted(mock, 11, "ada@example.com", hash)
	expectDeliverySucceeded(mock, 11)
	rec := httptest.NewRecorder()
	handler.ResendCredentials(rec, resendRequest("11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if len(*sent) != 1 {
		t.Fatalf("sent %d", len(*sent))
	}
	if hash.hash != hashResetToken(activationTokenFrom(t, (*sent)[0].Body)) {
		t.Error("the retried link does not match the stored hash")
	}
}

// Already delivered, or being delivered right now: no second message.
func TestDeliveredCredentialsAreNotSentAgain(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`FROM admission_notifications n`)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	rec := httptest.NewRecorder()
	handler.ResendCredentials(rec, resendRequest("11"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("got %d", rec.Code)
	}
	if len(*sent) != 0 {
		t.Fatalf("a duplicate was sent")
	}
}

// An account that has signed in needs no link, and gets none.
func TestARetrySendsNothingToAnAccountAlreadyInUse(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`FROM admission_notifications n`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "reg_number", "class", "awaiting"}).AddRow(11, "Ada", "a@example.com", "R", "C", false))
	mock.ExpectExec(regexp.QuoteMeta(`no longer awaits first login`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	rec := httptest.NewRecorder()
	handler.ResendCredentials(rec, resendRequest("11"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("got %d", rec.Code)
	}
	if len(*sent) != 0 {
		t.Fatal("mail was sent for an account that has already signed in")
	}
}

func TestAFailedRetryIsRecordedAndReported(t *testing.T) {
	failTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectDeliveryStarted(mock, 11, "ada@example.com", &hashCapture{})
	expectDeliveryFailed(mock, 11)
	rec := httptest.NewRecorder()
	handler.ResendCredentials(rec, resendRequest("11"))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "stays admitted") {
		t.Errorf("the message does not preserve the decision: %s", rec.Body.String())
	}
}

func TestGuardianOutboxIsDrainedAndFailuresRecorded(t *testing.T) {
	previous := sendGuardianEmail
	t.Cleanup(func() { sendGuardianEmail = previous })

	t.Run("sends and marks", func(t *testing.T) {
		var got []string
		sendGuardianEmail = func(to, _, _ string) error { got = append(got, to); return nil }
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`FROM parent_email_outbox`).WillReturnRows(sqlmock.NewRows([]string{"id", "attempts", "to", "s", "b", "class", "session", "term", "parent", "pupil"}).AddRow(1, 0, "g@example.com", "s", "b", nil, nil, nil, nil, nil))
		mock.ExpectExec(`SET status = 'sent'`).WithArgs(1).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		mock.ExpectBegin()
		mock.ExpectQuery(`FROM parent_email_outbox`).WillReturnError(sql.ErrNoRows)
		mock.ExpectRollback()
		drainGuardianOutbox(context.Background(), db)
		if len(got) != 1 || got[0] != "g@example.com" {
			t.Fatalf("sent %v", got)
		}
	})
	t.Run("gives up after the attempt limit but keeps the row", func(t *testing.T) {
		sendGuardianEmail = func(_, _, _ string) error { return errors.New("provider down") }
		db, mock := mockDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`FROM parent_email_outbox`).WillReturnRows(sqlmock.NewRows([]string{"id", "attempts", "to", "s", "b", "class", "session", "term", "parent", "pupil"}).AddRow(1, notificationMaxAttempts-1, "g@example.com", "s", "b", nil, nil, nil, nil, nil))
		mock.ExpectExec(`UPDATE parent_email_outbox\s+SET status`).WithArgs("failed", "provider down", sqlmock.AnyArg(), 1).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		drainGuardianOutbox(context.Background(), db)
	})
}

// ---- RSA-011: password recovery --------------------------------------------

func newInlineResetHandler(db *sql.DB) *PasswordResetHandler {
	h := NewPasswordResetHandler(db)
	h.runInBackground = func(work func()) { work() }
	return h
}

func captureResetMail(t *testing.T) *[]capturedMail {
	t.Helper()
	sent := &[]capturedMail{}
	previous := sendPasswordResetEmail
	sendPasswordResetEmail = func(to, subject, body string) error {
		*sent = append(*sent, capturedMail{To: to, Subject: subject, Body: body})
		return nil
	}
	t.Cleanup(func() { sendPasswordResetEmail = previous })
	return sent
}

func forgotRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/password/forgot", strings.NewReader(body))
}

var accountColumns = []string{"id", "role", "name"}

func TestForgotPasswordCannotBeUsedToProbeForAccounts(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	sent := captureResetMail(t)

	// An address with no account.
	db, mock := mockDB(t)
	mock.ExpectQuery(`FROM students`).WillReturnRows(sqlmock.NewRows(accountColumns))
	unknown := httptest.NewRecorder()
	newInlineResetHandler(db).RequestReset(unknown, forgotRequest(`{"email":"nobody@example.com"}`))

	// An address with one.
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(`FROM students`).WillReturnRows(sqlmock.NewRows(accountColumns).AddRow("5", "student", "Ada"))
	mock2.ExpectQuery(`SELECT COUNT\(\*\) FROM password_reset_tokens`).WithArgs("student", "5").WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(0))
	mock2.ExpectExec(`SET invalidated_at = NOW\(\)`).WillReturnResult(sqlmock.NewResult(0, 0))
	var storedHash hashCapture
	mock2.ExpectExec(`INSERT INTO password_reset_tokens`).WithArgs(&storedHash, "5", "student", sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
	known := httptest.NewRecorder()
	newInlineResetHandler(db2).RequestReset(known, forgotRequest(`{"email":"ada@example.com"}`))

	if unknown.Code != known.Code || unknown.Body.String() != known.Body.String() {
		t.Fatalf("the responses differ:\n%d %s\n%d %s", unknown.Code, unknown.Body.String(), known.Code, known.Body.String())
	}
	if len(*sent) != 1 {
		t.Fatalf("sent %d messages", len(*sent))
	}
	_, after, found := strings.Cut((*sent)[0].Body, "https://richsteveschool.com.ng/reset-password?token=")
	if !found {
		t.Fatalf("the link is not on the canonical origin: %s", (*sent)[0].Body)
	}
	token := strings.Fields(after)[0]
	if len(token) != 64 {
		t.Errorf("token length %d", len(token))
	}
	if storedHash.hash == token || storedHash.hash != hashResetToken(token) {
		t.Fatal("the token itself was stored, or the stored hash is not its hash")
	}
}

// The request never waits on the work, so timing reveals nothing either.
func TestForgotPasswordAnswersBeforeTheWorkFinishes(t *testing.T) {
	h := NewPasswordResetHandler(nil)
	released := make(chan struct{})
	h.runInBackground = func(work func()) {
		go func() { <-released }()
	}
	defer close(released)
	rec := httptest.NewRecorder()
	h.RequestReset(rec, forgotRequest(`{"email":"a@example.com"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestResetIsThrottledPerAccount(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	sent := captureResetMail(t)
	db, mock := mockDB(t)
	mock.ExpectQuery(`FROM students`).WillReturnRows(sqlmock.NewRows(accountColumns).AddRow("5", "student", "Ada"))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM password_reset_tokens`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(passwordResetPerHour))
	rec := httptest.NewRecorder()
	newInlineResetHandler(db).RequestReset(rec, forgotRequest(`{"email":"ada@example.com"}`))
	if rec.Code != http.StatusOK || len(*sent) != 0 {
		t.Fatalf("got %d with %d messages", rec.Code, len(*sent))
	}
}

func TestAnUndeliveredLinkIsRetired(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng")
	previous := sendPasswordResetEmail
	sendPasswordResetEmail = func(_, _, _ string) error { return errors.New("provider down") }
	t.Cleanup(func() { sendPasswordResetEmail = previous })
	db, mock := mockDB(t)
	mock.ExpectQuery(`FROM students`).WillReturnRows(sqlmock.NewRows(accountColumns).AddRow("5", "student", "Ada"))
	mock.ExpectQuery(`SELECT COUNT\(\*\)`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(0))
	mock.ExpectExec(`SET invalidated_at = NOW\(\)`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO password_reset_tokens`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`SET invalidated_at = NOW\(\) WHERE token_hash`).WillReturnResult(sqlmock.NewResult(0, 1))
	rec := httptest.NewRecorder()
	newInlineResetHandler(db).RequestReset(rec, forgotRequest(`{"email":"ada@example.com"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
}

func completeRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/password/reset", strings.NewReader(body))
}

func TestCompletingAResetChangesThePasswordAndEndsEverySession(t *testing.T) {
	db, mock := mockDB(t)
	token := strings.Repeat("a", 64)
	hash := &hashCapture{}
	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE password_reset_tokens SET used_at = NOW\(\)`).WithArgs(hashResetToken(token)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "role"}).AddRow("5", "teacher"))
	mock.ExpectExec(`UPDATE teachers SET password_hashed = \$1, is_first_login = FALSE WHERE id = \$2`).WithArgs(hash, "5").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM sessions WHERE user_id = \$1 AND role = \$2`).WithArgs("5", "teacher").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	rec := httptest.NewRecorder()
	NewPasswordResetHandler(db).CompleteReset(rec, completeRequest(`{"token":"`+token+`","new_password":"a-new-password"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !helpers.CheckPasswordMatch(hash.hash, "a-new-password") {
		t.Fatal("the stored hash is not of the new password")
	}
}

// Used, expired, retired and made-up tokens all miss the conditional UPDATE, and
// nothing else is touched.
func TestASpentOrUnknownTokenChangesNothing(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE password_reset_tokens SET used_at = NOW\(\) WHERE token_hash = \$1 AND used_at IS NULL AND invalidated_at IS NULL AND expires_at > NOW\(\)`).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	rec := httptest.NewRecorder()
	NewPasswordResetHandler(db).CompleteReset(rec, completeRequest(`{"token":"used","new_password":"a-new-password"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestAShortPasswordIsRefusedBeforeTheTokenIsSpent(t *testing.T) {
	db, _ := mockDB(t)
	rec := httptest.NewRecorder()
	NewPasswordResetHandler(db).CompleteReset(rec, completeRequest(`{"token":"t","new_password":"short12"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

// ---- RSA-009 ----------------------------------------------------------------

func changePasswordRequest(body, token string) *http.Request {
	req := httptest.NewRequest(http.MethodPut, "/change-password", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	return middleware.WithIdentity(req, "7", "teacher")
}

func TestChangingAPasswordEndsOtherSessionsButNotThisOne(t *testing.T) {
	old, err := helpers.HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(`SELECT password_hashed, role FROM teachers`).WillReturnRows(sqlmock.NewRows([]string{"h", "r"}).AddRow(old, "teacher"))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE teachers SET password_hashed`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM sessions WHERE user_id = \$1 AND role = \$2 AND token <> \$3`).WithArgs("7", "teacher", "this-session").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	rec := httptest.NewRecorder()
	(&AuthHandler{DB: db}).ChangePassword(rec, changePasswordRequest(`{"old_password":"old-password","new_password":"new-password"}`, "this-session"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}

// If sessions cannot be ended, the password does not change either.
func TestAFailedRevocationRollsThePasswordBack(t *testing.T) {
	old, _ := helpers.HashPassword("old-password")
	db, mock := mockDB(t)
	mock.ExpectQuery(`SELECT password_hashed, role FROM teachers`).WillReturnRows(sqlmock.NewRows([]string{"h", "r"}).AddRow(old, "teacher"))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE teachers SET password_hashed`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM sessions`).WillReturnError(errors.New("connection reset"))
	mock.ExpectRollback()
	rec := httptest.NewRecorder()
	(&AuthHandler{DB: db}).ChangePassword(rec, changePasswordRequest(`{"old_password":"old-password","new_password":"new-password"}`, "s"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestAPasswordBelowTheMinimumIsRefused(t *testing.T) {
	db, _ := mockDB(t)
	rec := httptest.NewRecorder()
	(&AuthHandler{DB: db}).ChangePassword(rec, changePasswordRequest(`{"old_password":"old-password","new_password":"1234567"}`, "s"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

// ---- RSA-010 ----------------------------------------------------------------

func TestADeployedServerWithoutABaseURLStartsNoPayment(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/x"}
	handler, _ := newInitializePaymentHandler(t, paystack) // no query may run
	t.Setenv("APP_ENV", helpers.EnvProduction)
	t.Setenv("APP_BASE_URL", "")
	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 {
		t.Fatal("Paystack was called")
	}
}

// The callback is the canonical origin plus the payment page, however the request
// itself arrived (a Host header cannot steer where Paystack sends the student).
func TestPaystackCallbackIsBuiltFromTheCanonicalOriginOnly(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/x"}
	handler, mock := newInitializePaymentHandler(t, paystack)
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng/")
	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)
	req := payNowRequest(t, "11")
	req.Host = "evil.example"
	req.Header.Set("X-Forwarded-Host", "evil.example")
	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCallbackURL != "https://richsteveschool.com.ng/student/payment" {
		t.Fatalf("callback = %q", paystack.initCallbackURL)
	}
}

// ---- RSA-013: gallery ---------------------------------------------------------

func galleryUpload(t *testing.T, role, title string, photo []byte, name string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", title)
	_ = w.WriteField("consent_confirmed", "on")
	part, _ := w.CreateFormFile("photo", name)
	_, _ = part.Write(photo)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/gallery", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return middleware.WithIdentity(req, "admin", role)
}

func TestGalleryCreateStoresAndRecords(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db, mock := mockDB(t)
	mock.ExpectQuery(`INSERT INTO gallery_items`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(3))
	rec := httptest.NewRecorder()
	NewGalleryHandler(db).CreateGalleryItem(rec, galleryUpload(t, "admin", "Sports Day", testPNG, "p.png"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "/api/gallery/photo/gallery_") {
		t.Errorf("response has no public photo URL: %s", rec.Body.String())
	}
	if len(storedFiles(t, root)) != 1 {
		t.Error("no file stored")
	}
}

func TestGalleryFailuresLeaveNothingBehind(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db, mock := mockDB(t)
	mock.ExpectQuery(`INSERT INTO gallery_items`).WillReturnError(missingTable)
	rec := httptest.NewRecorder()
	NewGalleryHandler(db).CreateGalleryItem(rec, galleryUpload(t, "admin", "T", testPNG, "p.png"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("orphaned: %v", files)
	}
}

func TestGalleryRefusesOthersAndNonImages(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db, _ := mockDB(t)
	h := NewGalleryHandler(db)
	for _, role := range []string{"teacher", "student", "parent"} {
		rec := httptest.NewRecorder()
		h.CreateGalleryItem(rec, galleryUpload(t, role, "T", testPNG, "p.png"))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: got %d", role, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.CreateGalleryItem(rec, galleryUpload(t, "admin", "T", []byte("<svg onload=alert(1)>"), "p.png"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a non-image got %d", rec.Code)
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("stored: %v", files)
	}
}

// Both kinds of admin-staff account may add gallery photographs (the env
// office account and Admin Staff employees); a teacher may not.
func TestGalleryAdminStaffMayAddButTeacherMayNot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db, mock := mockDB(t)
	mock.ExpectQuery(`INSERT INTO gallery_items`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(4))
	rec := httptest.NewRecorder()
	req := middleware.WithIdentity(galleryUpload(t, "admin", "T", testPNG, "p.png"), "admin_staff", "staff")
	NewGalleryHandler(db).CreateGalleryItem(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin-staff gallery add: got %d: %s", rec.Code, rec.Body.String())
	}

	db2, _ := mockDB(t)
	rec2 := httptest.NewRecorder()
	req2 := middleware.WithIdentity(galleryUpload(t, "admin", "T", testPNG, "p.png"), "7", "teacher")
	NewGalleryHandler(db2).CreateGalleryItem(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("teacher gallery add: got %d, want 403", rec2.Code)
	}

	db3, mock3 := mockDB(t)
	mock3.ExpectQuery(`INSERT INTO gallery_items`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
	rec3 := httptest.NewRecorder()
	req3 := middleware.WithIdentity(galleryUpload(t, "admin", "T", testPNG, "p.png"), "42", "staff")
	NewGalleryHandler(db3).CreateGalleryItem(rec3, req3)
	if rec3.Code != http.StatusCreated {
		t.Fatalf("admin-staff employee gallery add: got %d: %s", rec3.Code, rec3.Body.String())
	}
}

func TestGalleryListIsEmptyNotAnErrorBeforeTheMigration(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(`FROM gallery_items`).WillReturnError(missingTable)
	rec := httptest.NewRecorder()
	NewGalleryHandler(db).ListGallery(rec, httptest.NewRequest(http.MethodGet, "/api/gallery", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestGalleryDeleteRemovesRowThenFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	if err := os.MkdirAll(filepath.Join(root, "gallery"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "gallery", "g.png")
	if err := os.WriteFile(file, testPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(`DELETE FROM gallery_items`).WithArgs(3).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("/static/uploads/gallery/g.png"))
	req := mux.SetURLVars(httptest.NewRequest(http.MethodDelete, "/api/gallery/3", nil), map[string]string{"id": "3"})
	rec := httptest.NewRecorder()
	NewGalleryHandler(db).DeleteGalleryItem(rec, middleware.WithIdentity(req, "admin", "admin"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("file not removed")
	}
}

// ---- Phase 31.34 --------------------------------------------------------------

// The finding itself: a message that opens an account must reach its owner alone. The
// fan-out seam is wired to fail the test if anything goes through it.
func TestAdmissionLinkNeverGoesThroughTheParentFanOut(t *testing.T) {
	sealTestMail(t)
	previous := notifyStudentAndParent
	notifyStudentAndParent = func(_ *sql.DB, _ models.Student, subject, _ string) error {
		t.Errorf("%q went through the path that copies a linked parent", subject)
		return nil
	}
	t.Cleanup(func() { notifyStudentAndParent = previous })
	handler, mock := newMockedRegistrationHandler(t)
	expectPendingApplication(mock, 11, "ada@example.com")
	expectApprovalCommitted(mock, 11)
	if rec := approveRequest(handler, "11"); rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
}

// The guardian notice is queued for a different person, so it must carry nothing that
// opens an account.
func TestGuardianNoticeCarriesNoCredentialOrLink(t *testing.T) {
	var body hashCapture
	db, mock := mockDB(t)
	mock.ExpectExec(`INSERT INTO parent_email_outbox`).WithArgs(sqlmock.AnyArg(), 11, "g@example.com", sqlmock.AnyArg(), &body).WillReturnResult(sqlmock.NewResult(1, 1))
	queueGuardianNotificationTx(db, models.Student{ID: 11, FullName: "Ada", RegNumber: "R", Class: "C"}, "G", "g@example.com", "0803")
	lower := strings.ToLower(body.hash)
	for _, forbidden := range []string{"password", "token", "activate?", "http"} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("the guardian notice contains %q:\n%s", forbidden, body.hash)
		}
	}
}

func activateRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/account/activate", strings.NewReader(body))
}

func TestActivationSetsThePasswordAndConsumesTheToken(t *testing.T) {
	db, mock := mockDB(t)
	token := strings.Repeat("b", 64)
	hash := &hashCapture{}
	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE account_activation_tokens SET used_at = NOW\(\) WHERE token_hash = \$1 AND used_at IS NULL AND invalidated_at IS NULL AND expires_at > NOW\(\)`).
		WithArgs(hashResetToken(token)).WillReturnRows(sqlmock.NewRows([]string{"user_id", "role"}).AddRow("5", "parent"))
	mock.ExpectExec(`UPDATE parents SET password_hashed = \$1, is_first_login = FALSE WHERE id = \$2 AND is_first_login = TRUE AND status <> 'inactive'`).WithArgs(hash, "5").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE parents SET status = 'active'`).WithArgs("5").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	rec := httptest.NewRecorder()
	NewAccountActivationHandler(db).CompleteActivation(rec, activateRequest(`{"token":"`+token+`","new_password":"Parent!New2026"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !helpers.CheckPasswordMatch(hash.hash, "Parent!New2026") {
		t.Fatal("the stored hash is not of the chosen password")
	}
}

func TestActivationRefusesBadTokensIdentically(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE account_activation_tokens`).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	rec := httptest.NewRecorder()
	NewAccountActivationHandler(db).CompleteActivation(rec, activateRequest(`{"token":"unknown","new_password":"a-new-password"}`))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid, has expired, or has already been used") {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}

// A link cannot be used on an account already in use, so nothing is written or kept.
func TestActivationCannotOverwriteAnAccountInUse(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE account_activation_tokens`).WillReturnRows(sqlmock.NewRows([]string{"user_id", "role"}).AddRow("5", "teacher"))
	mock.ExpectExec(`UPDATE teachers SET password_hashed`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	rec := httptest.NewRecorder()
	NewAccountActivationHandler(db).CompleteActivation(rec, activateRequest(`{"token":"t","new_password":"a-new-password"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestActivationRefusesAShortPasswordBeforeSpendingTheToken(t *testing.T) {
	db, _ := mockDB(t)
	rec := httptest.NewRecorder()
	NewAccountActivationHandler(db).CompleteActivation(rec, activateRequest(`{"token":"t","new_password":"short12"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestResendActivationIsForTheOfficeAndNeverStudents(t *testing.T) {
	db, _ := mockDB(t)
	h := NewAccountActivationHandler(db)
	send := func(callerRole, role string) int {
		req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/", nil), map[string]string{"role": role, "id": "5"})
		rec := httptest.NewRecorder()
		h.ResendActivation(rec, middleware.WithIdentity(req, "u", callerRole))
		return rec.Code
	}
	for _, role := range []string{"student", "teacher", "parent"} {
		if got := send(role, "parent"); got != http.StatusForbidden {
			t.Errorf("%s resending: %d", role, got)
		}
	}
	if got := send("admin", "student"); got != http.StatusBadRequest {
		t.Errorf("a student link through this route: %d", got)
	}
	if got := send("admin", "admin"); got != http.StatusBadRequest {
		t.Errorf("an unknown role: %d", got)
	}
}

// RSA-036: behind the proxy each visitor is their own client, while a public peer still
// cannot choose its key.
func TestFeedbackLimiterKeysOnTheRealClient(t *testing.T) {
	behindProxy := httptest.NewRequest(http.MethodPost, "/feedback", nil)
	behindProxy.RemoteAddr = "10.1.2.3:1"
	behindProxy.Header.Set("CF-Connecting-IP", "41.58.0.1")
	if got := clientKey(behindProxy); got != "41.58.0.1" {
		t.Fatalf("got %q", got)
	}
	public := httptest.NewRequest(http.MethodPost, "/feedback", nil)
	public.RemoteAddr = "203.0.113.7:1"
	public.Header.Set("CF-Connecting-IP", "1.1.1.1")
	if got := clientKey(public); got != "203.0.113.7" {
		t.Fatalf("a public peer chose its own key: %q", got)
	}
}

func TestOneGuardianAddressCannotFloodApplications(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectChecksBeforeUpload(mock)
	mock.ExpectQuery(`LOWER\(guardian_email\)`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(maxPendingApplicationsPerGuardian))
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, multipartApplication(t, testPNG, testPDF, "result.pdf"))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("stored files for a refused application: %v", files)
	}
}

func TestGalleryRefusesAPhotographWithoutConsent(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_ROOT", root)
	db, _ := mockDB(t)
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", "T")
	part, _ := w.CreateFormFile("photo", "p.png")
	_, _ = part.Write(testPNG)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/gallery", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	NewGalleryHandler(db).CreateGalleryItem(rec, middleware.WithIdentity(req, "admin", "admin"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
	if files := storedFiles(t, root); len(files) != 0 {
		t.Fatalf("kept the file: %v", files)
	}
}

func TestNotificationQueueIsMainAdminOnly(t *testing.T) {
	db, _ := mockDB(t)
	h := NewNotificationOutboxHandler(db)
	for _, role := range []string{"staff", "teacher", "student", "parent", ""} {
		req := mux.SetURLVars(httptest.NewRequest(http.MethodPost, "/", nil), map[string]string{"id": "1", "action": "release"})
		for name, handler := range map[string]http.HandlerFunc{"list": h.ListForReview, "one": h.Decide, "all": h.DecideAllHeld} {
			rec := httptest.NewRecorder()
			handler(rec, middleware.WithIdentity(req, "u", role))
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s as %q: %d", name, role, rec.Code)
			}
		}
	}
}
