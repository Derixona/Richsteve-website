package sms

import (
	"database/sql"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	_ "github.com/jackc/pgx/v5/stdlib"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDeliveryRequiresExclusiveDurableClaim(t *testing.T) {
	for _, scenario := range []string{"already claimed", "database unavailable"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv(envEnabled, "true")
			t.Setenv(envAPIKey, "audit-only")
			t.Setenv(envSender, "Richsteve")
			hits := 0
			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) { hits++; w.WriteHeader(http.StatusCreated) })
			db, mock := newMockDB(t)
			claim := mock.ExpectExec("UPDATE sms_outbox.*").WithArgs(StatusFailed, 1, sqlmock.AnyArg(), int64(7), StatusPending, 0)
			if scenario == "already claimed" {
				claim.WillReturnResult(sqlmock.NewResult(0, 0))
			} else {
				claim.WillReturnError(errors.New("database unavailable"))
			}
			deliver(db, outboxRow{id: 7, recipient: "+2348031234567", body: "Audit only"})
			if hits != 0 {
				t.Fatalf("provider received %d requests without a durable exclusive claim", hits)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConcurrentWorkersClaimOneDatabaseMessage(t *testing.T) {
	dsn := os.Getenv("RCCU_AUDIT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable local audit database")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		t.Fatal("local database required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec("CREATE TEMP TABLE sms_outbox(id bigint primary key,status text,attempts integer,last_error text,sent_at timestamptz)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO sms_outbox VALUES(7,'pending',0,'',NULL)"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "audit-only")
	t.Setenv(envSender, "Richsteve")
	var hits atomic.Int32
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(http.StatusCreated) })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			deliver(db, outboxRow{id: 7, recipient: "+2348031234567", body: "Audit only"})
		}()
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("provider calls=%d, want 1", hits.Load())
	}
	var status string
	var attempts int
	if err := db.QueryRow("SELECT status,attempts FROM sms_outbox WHERE id=7").Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != StatusSent || attempts != 1 {
		t.Fatalf("outcome=%s/%d", status, attempts)
	}
}
