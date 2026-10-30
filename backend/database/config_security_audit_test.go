package database

import (
	"strings"
	"testing"
)

func TestMalformedDatabaseURLDoesNotLeakCredentials(t *testing.T) {
	const secret = "audit-synthetic-password"
	t.Setenv("DATABASE_URL", "postgres://audit:"+secret+"@localhost:invalid/database")
	db, err := ConnectDB()
	if db != nil {
		db.Close()
	}
	if err == nil {
		t.Fatal("malformed database URL was accepted")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("database startup error exposes the password")
	}
}
