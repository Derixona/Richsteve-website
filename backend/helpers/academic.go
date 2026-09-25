package helpers

import (
	"database/sql"
	"errors"
	"log"
)

// The errors these lookups return.
//
// WHY THEY ARE SENTINELS. Two very different things go wrong here, and they
// need two different answers:
//
//   - the school has not configured an active session or term. That is a setup
//     state, not a fault. The person who can fix it is an administrator, so the
//     message is written for one, and the caller answers 400.
//   - the lookup itself failed: the database is unreachable, a column is
//     missing, the pool is exhausted. That is this server's fault, the caller
//     must answer 500, and its detail belongs in the log and nowhere else.
//
// Callers tell them apart with errors.Is. Before the sentinels existed there
// was one anonymous error for both, so a database outage was reported to a
// parent as a configuration problem -- and, because the failure case wrapped
// the driver error, the driver's text was reported to them too.
var (
	// ErrNoActiveSession means no academic session is marked active.
	ErrNoActiveSession = errors.New("no active academic session has been configured; ask an administrator to create and activate one")
	// ErrNoActiveTerm means the session exists but has no active term.
	ErrNoActiveTerm = errors.New("no active term has been configured for this session; ask an administrator to activate one")
	// ErrAcademicLookup means the lookup could not be run at all.
	ErrAcademicLookup = errors.New("could not read the school's academic configuration")
)

// lookupFailed records a genuine failure in the server log and returns an error
// that is safe to put in an HTTP response.
//
// WHY THE CAUSE IS NOT RETURNED. The handlers that call these lookups answer
// with err.Error(), so whatever this returns reaches a client. A pgx connection
// failure reads like
//
//	failed to connect to `host=ep-xxx.aws.neon.tech user=richsteve database=neondb`: ...
//
// which hands the caller the database host, the role and the database name --
// most of what an attacker needs to aim at it. The detail is not discarded: it
// is logged here, at the point of failure, which is where a failure to reach
// the database has to be diagnosed from anyway. What comes back wraps
// ErrAcademicLookup so the caller can still branch on it.
func lookupFailed(what string, err error) error {
	log.Printf("academic lookup failed (%s): %v", what, err)
	return ErrAcademicLookup
}

// ActiveAcademicSession returns the ID and name of the school's current
// active academic session. Registration and result entry should always
// use this instead of asking a human to type the session in by hand.
func ActiveAcademicSession(db *sql.DB) (id int, name string, err error) {
	err = db.QueryRow("SELECT id, name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&id, &name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", ErrNoActiveSession
		}
		return 0, "", lookupFailed("active academic session", err)
	}
	return id, name, nil
}

// RegistrationState is the school's public student-registration window.
//
// It exists because "the school is in an active academic session" and "the
// school is accepting new student applications" are two different facts, and
// conflating them makes a perfectly ordinary state -- session active, intake
// finished -- impossible to express.
//
// The zero value means "no active session", which allows no registration.
type RegistrationState struct {
	// HasActiveSession reports whether the school has an active session at
	// all. Without one there is no year to enrol an applicant into, so
	// registration is impossible regardless of the open flag.
	HasActiveSession bool
	// Open is the admin-controlled window for that session. It is only
	// meaningful when HasActiveSession is true.
	Open bool
	// SessionID and SessionName identify the session an applicant would be
	// enrolled into. Both are zero when HasActiveSession is false.
	SessionID   int
	SessionName string
}

// AllowsRegistration is the single business rule for whether a public
// applicant may create an account: there must be a session to enrol them
// into, AND the admin must have opened the window for it.
//
// Both halves are required. An active session alone is not enough -- that is
// the conflation this type was introduced to break -- and an open window with
// no active session is not a state the school can be in.
func (s RegistrationState) AllowsRegistration() bool {
	return s.HasActiveSession && s.Open
}

// RegistrationWindow reads the registration window from the database.
//
// A school with no active session is NOT an error: it is a valid, closed
// state (nothing has been set up yet, or the year has been closed), so the
// caller gets a zero-value RegistrationState and a nil error. An error here
// means the lookup itself failed, which the caller must not treat as
// permission to proceed.
func RegistrationWindow(db *sql.DB) (RegistrationState, error) {
	var state RegistrationState
	err := db.QueryRow(
		"SELECT id, name, registration_open FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1",
	).Scan(&state.SessionID, &state.SessionName, &state.Open)
	if errors.Is(err, sql.ErrNoRows) {
		return RegistrationState{}, nil
	}
	if err != nil {
		return RegistrationState{}, lookupFailed("registration window", err)
	}
	state.HasActiveSession = true
	return state, nil
}

// ActiveTerm returns the ID and name of the current active term for the
// given academic session.
func ActiveTerm(db *sql.DB, sessionID int) (id int, name string, err error) {
	err = db.QueryRow("SELECT id, name FROM terms WHERE session_id = $1 AND status = 'active' ORDER BY id DESC LIMIT 1", sessionID).Scan(&id, &name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", ErrNoActiveTerm
		}
		return 0, "", lookupFailed("active term", err)
	}
	return id, name, nil
}

// IsOfficialClass reports whether the given class name exists in the
// school-controlled classes table. Registration and promotion must never
// accept an arbitrary, freely-typed class name.
func IsOfficialClass(db *sql.DB, className string) (bool, error) {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM classes WHERE name = $1", className).Scan(&count); err != nil {
		return false, lookupFailed("official class check", err)
	}
	return count > 0, nil
}

// OfficialClasses returns the school's class names in their configured order.
// It exists so pages that must offer a class picker (public registration, and
// anything else rendered server-side) can populate a <select> from the classes
// table -- the single source of truth -- instead of hardcoding a list that
// would drift from it.
func OfficialClasses(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT name FROM classes ORDER BY id")
	if err != nil {
		return nil, lookupFailed("class list", err)
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, lookupFailed("class list scan", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, lookupFailed("class list read", err)
	}
	return names, nil
}
