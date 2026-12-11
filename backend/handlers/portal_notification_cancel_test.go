package handlers

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestCanceledNotificationRequestDoesNotBecomeServerFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)
	for _, stage := range []string{"begin", "count"} {
		t.Run(stage, func(t *testing.T) {
			logs.Reset()
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if stage == "begin" {
				cancel()
			} else {
				mock.ExpectBegin()
				mock.ExpectQuery(`SELECT COUNT\(\*\) FILTER`).WithArgs("parent", "7").WillDelayFor(100 * time.Millisecond).WillReturnRows(sqlmock.NewRows([]string{"unread", "latest"}).AddRow(0, 0))
				// database/sql may roll back asynchronously when the context is canceled.
				mock.ExpectRollback()
				timer := time.AfterFunc(10*time.Millisecond, cancel)
				defer timer.Stop()
			}
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/api/notifications", nil).WithContext(ctx), "7", "parent")
			rec := httptest.NewRecorder()
			middleware.RecoverAndLogFailures(http.HandlerFunc((&PortalNotificationHandler{DB: db}).List)).ServeHTTP(rec, req)
			if rec.Code >= 500 || rec.Body.Len() != 0 || logs.Len() != 0 {
				t.Fatalf("canceled %s treated as outage: %d %s %s", stage, rec.Code, rec.Body.String(), logs.String())
			}
			if stage == "begin" {
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestNotificationRequestFailureDoesNotHideRealOutages(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)
	for _, err := range []error{errors.New("private database text"), context.Canceled, context.DeadlineExceeded} {
		logs.Reset()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/notifications", nil)
		notificationRequestFailure(rec, req, "count", "Notifications are temporarily unavailable", err)
		if rec.Code != 503 || !strings.Contains(logs.String(), "event=portal_notification_failure") || strings.Contains(logs.String(), "private database text") {
			t.Fatalf("real failure hidden/leaked: %d %s", rec.Code, logs.String())
		}
	}
	// An expired server deadline is not equivalent to a disconnected browser.
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	rec := httptest.NewRecorder()
	notificationRequestFailure(rec, httptest.NewRequest("GET", "/api/notifications", nil).WithContext(ctx), "count", "Notifications are temporarily unavailable", ctx.Err())
	if rec.Code != 503 {
		t.Fatal("deadline failure hidden")
	}
}
