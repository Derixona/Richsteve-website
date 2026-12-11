package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestOfficeEmailAudiencePolicy(t *testing.T) {
	// Accepted recipients reach the deliberately disabled mail transport (502),
	// never the network. Rejected recipients stop before the mailer (400/503).
	noMailTransport(t)
	for _, tc := range []struct {
		name, audience           string
		student, parent, teacher bool
		status                   int
	}{
		{"removed student audience", "student", false, false, false, 400},
		{"unknown audience", "all", false, false, false, 400},
		{"student cannot use individual", "individual", true, false, false, 400},
		{"student cannot use legacy body", "", true, false, false, 400},
		{"parent selection cannot target students", "parent", true, false, false, 400},
		{"teacher selection cannot target parents", "teacher", false, true, false, 400},
		{"parent remains eligible", "parent", false, true, false, 502},
		{"teacher remains eligible", "teacher", false, false, true, 502},
		{"shared parent and student address", "parent", true, true, false, 502},
		{"shared teacher and student address", "individual", true, false, true, 502},
		{"external individual contact preserved", "individual", false, false, false, 502},
		{"legacy external contact preserved", "", false, false, false, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if tc.audience == "" || tc.audience == "individual" || tc.audience == "parent" || tc.audience == "teacher" {
				mock.ExpectQuery(regexp.QuoteMeta(composeRecipientQuery)).WithArgs("contact@example.invalid").WillReturnRows(sqlmock.NewRows([]string{"student", "parent", "teacher"}).AddRow(tc.student, tc.parent, tc.teacher))
			}
			payload, _ := json.Marshal(map[string]string{"to": "contact@example.invalid", "subject": "School notice", "body": "Sample message", "audience": tc.audience})
			rec := httptest.NewRecorder()
			(&EmailHandler{DB: db}).SendEmail(rec, httptest.NewRequest(http.MethodPost, "/email/send", strings.NewReader(string(payload))))
			if rec.Code != tc.status {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOfficeEmailRecipientCheckFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(composeRecipientQuery)).WithArgs("contact@example.invalid").WillReturnError(errors.New("private database detail"))
	rec := httptest.NewRecorder()
	(&EmailHandler{DB: db}).SendEmail(rec, httptest.NewRequest(http.MethodPost, "/email/send", strings.NewReader(`{"to":"contact@example.invalid","subject":"School notice","body":"Message","audience":"individual"}`)))
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "private database detail") {
		t.Fatalf("unsafe failure: %d %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOfficeEmailStillRejectsInvalidAddressesBeforeLookup(t *testing.T) {
	for _, address := range []string{"", "not-email", "Name <student@example.invalid>", "a@example.invalid,b@example.invalid"} {
		payload, _ := json.Marshal(map[string]string{"to": address, "subject": "Subject", "body": "Body", "audience": "individual"})
		rec := httptest.NewRecorder()
		(&EmailHandler{}).SendEmail(rec, httptest.NewRequest(http.MethodPost, "/email/send", strings.NewReader(string(payload))))
		if rec.Code != 400 {
			t.Fatalf("address %q: %d", address, rec.Code)
		}
	}
}
