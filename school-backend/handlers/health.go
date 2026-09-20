package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// healthCheckTimeout bounds the database probe. A health check that can hang is
// worse than no health check: the deploy platform waits on it, the wait blocks
// the rollout, and the failure looks like a network problem rather than a
// database one. Two seconds is long enough for a healthy round trip to a
// managed Postgres and short enough that a sick one is reported as sick.
const healthCheckTimeout = 2 * time.Second

// Health answers the deployment platform's liveness/readiness probe.
//
// WHAT IT REPORTS AND WHAT IT DOES NOT. The body is a fixed status word and,
// at most, the word "database". It never carries a driver error, a connection
// string, a host name, a schema name or a row count -- this route is reachable
// without credentials by construction (a probe that needed a session could not
// be used by a probe), so anything in the response is public. The detail goes
// to the server log instead, where it is useful.
//
// IT DOES CHECK THE DATABASE, because this application cannot serve a single
// useful page without one. A probe that only proved the HTTP listener was up
// would report a healthy service while every request returned a 500, which is
// exactly the state a restart is meant to fix.
func Health(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		code := http.StatusOK

		if db == nil {
			// A nil handle is a wiring error, not a database outage, and it is
			// worth saying so in the log rather than reporting "degraded".
			logHealthFailure("database handle is not configured")
			status, code = "degraded", http.StatusServiceUnavailable
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
			defer cancel()
			if err := db.PingContext(ctx); err != nil {
				logHealthFailure(err.Error())
				status, code = "degraded", http.StatusServiceUnavailable
			}
		}

		w.Header().Set("Content-Type", "application/json")
		// A health response must never be served from a cache: a cached "ok"
		// would outlive the outage it is supposed to reveal.
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
	}
}

// logHealthFailure records the reason a probe failed. It is a separate function
// so the one place that has the detail is also the one place that must not send
// it to the client -- keeping the two visibly apart.
func logHealthFailure(detail string) {
	if detail == "" {
		return
	}
	// Prefix matches the rest of the application's log lines so a probe failure
	// is greppable alongside the request failures it explains.
	log.Printf("health: database check failed: %s", detail)
}
