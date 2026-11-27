package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

func TestResolveNoticeExpiration_EventDateLagosBoundary(t *testing.T) {
	now := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	exp, err := resolveNoticeExpiration("2026-11-09", "", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Event on Nov 9 -> visible Nov 9 and Nov 10, expires 00:00:00 WAT (23:00:00 UTC Nov 10) on Nov 11.
	want := time.Date(2026, 11, 10, 23, 0, 0, 0, time.UTC)
	if !exp.Equal(want) {
		t.Fatalf("expires_at = %s, want %s", exp, want)
	}

	beforeBoundary := time.Date(2026, 11, 10, 22, 59, 59, 0, time.UTC) // 23:59:59 WAT Nov 10
	if !exp.After(beforeBoundary) {
		t.Fatalf("expected notice to still be active at 23:59:59 WAT Nov 10")
	}
	atBoundary := time.Date(2026, 11, 10, 23, 0, 0, 0, time.UTC) // 00:00:00 WAT Nov 11
	if exp.After(atBoundary) {
		t.Fatalf("expected notice to expire at 00:00:00 WAT Nov 11")
	}
}

func TestGetNotices_AudienceTotalAndArchiveVisibility(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	fixedNow := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	h := &NoticeHandler{DB: db, Now: func() time.Time { return fixedNow }}

	// Student caller: total query MUST filter by audience ('all' or 'students') and ignore status=archived.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM notices WHERE status = 'published' AND expires_at > \$2 AND \(audience = 'all' OR audience = \$1\)`).
		WithArgs("students", fixedNow).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`SELECT id, subject, content, category, audience, status`).
		WithArgs("students", fixedNow, 10, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "subject", "content", "category", "audience", "status", "author_id", "author_name", "author_role", "pinned", "expires_at", "created_at", "updated_at"}))

	req := withAuthContext(httptest.NewRequest(http.MethodGet, "/api/notices?status=archived", nil), "student", "1")
	rec := httptest.NewRecorder()
	h.GetNotices(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("student GetNotices status = %d, want 200", rec.Code)
	}
	var studentResp struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &studentResp); err != nil {
		t.Fatal(err)
	}
	if studentResp.Total != 2 {
		t.Fatalf("student total = %d, want 2 (audience-filtered)", studentResp.Total)
	}

	// Admin caller requesting archived notices: allowed to read status = 'archived'.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM notices WHERE status = 'archived'`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT id, subject, content, category, audience, status`).
		WithArgs(10, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "subject", "content", "category", "audience", "status", "author_id", "author_name", "author_role", "pinned", "expires_at", "created_at", "updated_at"}).
			AddRow(7, "Old Event", "Archived body", "Event", "all", "archived", 1, "Administrator", "Administration", false, fixedNow, fixedNow, fixedNow))

	adminReq := withAuthContext(httptest.NewRequest(http.MethodGet, "/api/notices?status=archived", nil), "admin", "admin")
	adminRec := httptest.NewRecorder()
	h.GetNotices(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin archived GetNotices status = %d, want 200", adminRec.Code)
	}
	if !bytes.Contains(adminRec.Body.Bytes(), []byte(`"Old Event"`)) {
		t.Fatalf("expected archived notice in admin response, got %s", adminRec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestDeleteNotice_SoftArchivesInsteadOfHardDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	h := NewNoticeHandler(db)
	mock.ExpectQuery(`SELECT author_id FROM notices WHERE id = \$1`).
		WithArgs(12).
		WillReturnRows(sqlmock.NewRows([]string{"author_id"}).AddRow(1))
	mock.ExpectExec(`UPDATE notices SET status = 'archived', updated_at = NOW\(\) WHERE id = \$1`).
		WithArgs(12).
		WillReturnResult(sqlmock.NewResult(0, 1))

	req := withAuthContext(httptest.NewRequest(http.MethodDelete, "/api/notices/12", nil), "admin", "admin")
	req = mux.SetURLVars(req, map[string]string{"id": "12"})
	rec := httptest.NewRecorder()
	h.DeleteNotice(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DeleteNotice status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
