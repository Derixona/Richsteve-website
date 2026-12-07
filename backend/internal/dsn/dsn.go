// Package dsn provides strict, read-only parsing of PostgreSQL connection
// strings. It never prints a DSN or any credential: callers receive either a
// host or an error that names the problem, not the connection string.
//
// WHY THIS EXISTS (Checkpoint 4 C1). Two independent safety paths need to know
// where a DSN will really connect: the application's local-development
// database fallback and the test-database guard. Both must fail closed when the
// destination cannot be determined from the text, including key-value DSNs,
// connection-service DSNs, and multi-host DSNs. Keeping one parser means the
// two paths cannot drift apart.
//
// PARSING PARITY. The keyword/value grammar below mirrors pgx v5.10.0's
// pgconn.parseKeywordValueSettings: keys and values may have whitespace around
// "=", single-quoted values support backslash escapes, unquoted values run to
// whitespace, and "\\" and "\'" are unescaped. The URL path mirrors
// pgconn.parseURLSettings for host and database selection. The safety parser
// deliberately rejects service/servicefile DSNs instead of trying to resolve
// them: a partial service-file parser could disagree with pgx about the real
// destination.
package dsn

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	keyHost        = "host"
	keyPort        = "port"
	keyDatabase    = "database"
	keyDbname      = "dbname"
	keyService     = "service"
	keyServiceFile = "servicefile"
)

// parsed is the safety-relevant portion of a PostgreSQL connection string.
type parsed struct {
	host        string
	database    string
	hostSet     bool
	portSet     bool
	serviceSeen bool
}

// Host returns the host a PostgreSQL DSN will really connect to, or refuses a
// DSN whose destination cannot be decided from its text. Every refusal is
// fail-closed: a DSN the parser cannot read is a DSN it cannot clear.
func Host(raw string) (string, error) {
	p, err := parse(raw)
	if err != nil {
		return "", err
	}
	return p.host, nil
}

// DatabaseName extracts the database name from a DSN, or "" when it names none
// or cannot be parsed safely. Callers use this only as an additional guard
// (for example, requiring "test" in a destructive test database name); an
// ambiguous name therefore fails closed by returning "".
func DatabaseName(raw string) string {
	p, err := parse(raw)
	if err != nil {
		return ""
	}
	return p.database
}

// NormalizeHost folds case and treats a pooled endpoint
// (ep-x-pooler.region...) as the same server as its direct endpoint
// (ep-x.region...). Callers that need Supabase's pooler/direct equivalence must
// still list both hostnames explicitly; this only normalizes the common
// "-pooler" prefix convention.
func NormalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	first, rest, found := strings.Cut(host, ".")
	first = strings.TrimSuffix(first, "-pooler")
	if found {
		return first + "." + rest
	}
	return first
}

// IsLocalHost reports whether the exact host string is loopback, localhost, or
// a Unix socket path. It deliberately does not trim whitespace: pgx passes the
// host text through to the dialer, so " localhost " is not the same destination
// as "localhost". A padded host therefore fails closed as non-local.
func IsLocalHost(host string) bool {
	if host != strings.TrimSpace(host) {
		// Any leading/trailing whitespace means pgx will pass a different host
		// string to the dialer than the trimmed loopback name.
		return false
	}
	h := strings.ToLower(host)
	if h == "localhost" || strings.HasPrefix(h, "/") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// IsLocal reports whether raw resolves to a local destination. An unreadable
// destination is not local: false is the fail-closed answer.
func IsLocal(raw string) bool {
	host, err := Host(raw)
	return err == nil && IsLocalHost(host)
}

func parse(raw string) (*parsed, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("DSN is empty")
	}

	var (
		p   *parsed
		err error
	)
	switch {
	case strings.HasPrefix(raw, "postgres://") || strings.HasPrefix(raw, "postgresql://"):
		p, err = parseURL(raw)
	case strings.Contains(raw, "="):
		p, err = parseKeywordValue(raw)
	default:
		return nil, errors.New("DSN is in an unrecognised format")
	}
	if err != nil {
		return nil, err
	}
	if p.serviceSeen {
		return nil, errors.New("DSN names a connection service, so its host cannot be checked")
	}

	if !p.hostSet {
		// pgx merges PGSERVICE into the settings before the connection string.
		// Resolving that file is outside this parser, so an unresolved service
		// environment must never be assumed local.
		if os.Getenv("PGSERVICE") != "" || os.Getenv("PGSERVICEFILE") != "" {
			return nil, errors.New("PGSERVICE is set, so the DSN's host cannot be checked")
		}
		// Do not trim PGHOST: whitespace is part of the host pgx will dial.
		p.host = os.Getenv("PGHOST")
	}

	if p.host == "" {
		if p.hostSet {
			return nil, errors.New("DSN names an empty host, so its destination cannot be checked")
		}
		// pgx's default on Unix is a local socket directory; localhost is the
		// equivalent local destination for this safety decision.
		p.host = "localhost"
	}
	if strings.Contains(p.host, ",") {
		return nil, errors.New("DSN names several hosts; use exactly one")
	}
	if !p.portSet {
		if envPort := os.Getenv("PGPORT"); envPort != "" {
			if _, err := parsePortValue(envPort); err != nil {
				return nil, errors.New("PGPORT is not a valid single port")
			}
		}
	}
	return p, nil
}

func parseURL(raw string) (*parsed, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("DSN is not a valid URL")
	}
	q := u.Query()

	// pgx recognises service/servicefile as connection settings. This parser
	// does not resolve service files, so any presence is refused. Case-insensitive
	// detection is deliberately conservative: an upper-case key that pgx ignores
	// must not become a hidden localhost assumption.
	for k := range q {
		if strings.EqualFold(k, keyService) || strings.EqualFold(k, keyServiceFile) {
			return nil, errors.New("DSN names a connection service, so its host cannot be checked")
		}
	}

	p := &parsed{}
	authority := u.Hostname()
	if strings.Contains(authority, ",") {
		return nil, errors.New("DSN names several hosts; use exactly one")
	}
	if authority != "" {
		p.host = authority
		p.hostSet = true
	}

	// pgx's URL parser lets a host query parameter override the authority
	// section. Refuse conflicting declarations, repeated parameters, and an
	// explicit empty host rather than silently choosing one.
	if hosts, ok := q[keyHost]; ok {
		if len(hosts) != 1 {
			return nil, errors.New("DSN names several hosts; use exactly one")
		}
		h := hosts[0]
		if h == "" {
			return nil, errors.New("DSN names an empty host, so its destination cannot be checked")
		}
		if p.hostSet && !strings.EqualFold(p.host, h) {
			return nil, errors.New("DSN names two different hosts")
		}
		p.host = h
		p.hostSet = true
	}

	if err := validateURLPorts(u, q, p); err != nil {
		return nil, err
	}

	p.database = urlDatabase(q, u.Path)
	return p, nil
}

func urlDatabase(q url.Values, path string) string {
	dbValues, hasDatabase := q[keyDatabase]
	dbnameValues, hasDbname := q[keyDbname]

	// Repeated parameters are ambiguous; pgx uses only the first value.
	if len(dbValues) > 1 || len(dbnameValues) > 1 {
		return ""
	}
	if hasDatabase && hasDbname {
		// pgx canonicalises dbname to database; both spellings therefore target
		// the same setting. Different values are ambiguous.
		if dbValues[0] != dbnameValues[0] {
			return ""
		}
		return dbValues[0]
	}
	if hasDatabase {
		return dbValues[0]
	}
	if hasDbname {
		return dbnameValues[0]
	}
	return strings.TrimLeft(path, "/")
}

// validateURLPorts mirrors pgx's single-host, single-port safety envelope:
// pgx later calls parsePort on the effective port, rejecting empty, zero,
// out-of-range, and non-numeric values. The custom parser must not call an
// invalid port local.
func validateURLPorts(u *url.URL, q url.Values, p *parsed) error {
	authorityPort, hasAuthorityPort := authorityPortText(u.Host)
	if hasAuthorityPort {
		if authorityPort == "" {
			return errors.New("DSN names an empty port")
		}
		if _, err := parsePortValue(authorityPort); err != nil {
			return err
		}
		p.portSet = true
	}

	if values, ok := q[keyPort]; ok {
		if len(values) != 1 {
			return errors.New("DSN declares several ports; use exactly one")
		}
		if values[0] == "" {
			return errors.New("DSN names an empty port")
		}
		queryPort, err := parsePortValue(values[0])
		if err != nil {
			return err
		}
		if p.portSet {
			authorityNum, err := parsePortValue(authorityPort)
			if err != nil {
				return err
			}
			if queryPort != authorityNum {
				return errors.New("DSN declares conflicting ports")
			}
		}
		p.portSet = true
	}
	return nil
}

// authorityPortText reports whether the URL authority contains an explicit port
// delimiter and returns the text after it (which may be empty). It avoids
// treating "[::1]" (no port) as an empty port while still catching "host:".
func authorityPortText(host string) (port string, present bool) {
	if strings.HasPrefix(host, "[") {
		end := strings.LastIndexByte(host, ']')
		if end < 0 || end == len(host)-1 {
			return "", false
		}
		if host[end+1] != ':' {
			return "", false
		}
		return host[end+2:], true
	}
	colon := strings.LastIndexByte(host, ':')
	if colon < 0 {
		return "", false
	}
	return host[colon+1:], true
}

// parsePortValue matches pgx's parsePort: a single unsigned decimal integer in
// the range 1..65535. A comma (pgx's multi-port fallback form) is ambiguous for
// this safety check and is refused.
func parsePortValue(value string) (uint16, error) {
	if value == "" {
		return 0, errors.New("DSN names an empty port")
	}
	if strings.Contains(value, ",") {
		return 0, errors.New("DSN names several ports; use exactly one")
	}
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port < 1 {
		return 0, errors.New("DSN port must be a number between 1 and 65535")
	}
	return uint16(port), nil
}

func parseKeywordValue(raw string) (*parsed, error) {
	p := &parsed{}
	s := strings.TrimLeft(raw, asciiWhitespace)
	for len(s) > 0 {
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			return nil, errors.New("DSN is not a valid keyword/value string")
		}
		key := strings.Trim(s[:eq], asciiWhitespace)
		if key == "" {
			return nil, errors.New("DSN contains an empty keyword")
		}
		value, rest, err := parseKeywordValueToken(s[eq+1:])
		if err != nil {
			return nil, err
		}
		s = rest

		switch key {
		case keyHost:
			// pgx's settings map is last-wins. A duplicate host declaration is
			// ambiguous for a safety check, so it is refused instead.
			if p.hostSet {
				return nil, errors.New("DSN declares the host more than once")
			}
			p.host = value
			p.hostSet = true
		case keyPort:
			if p.portSet {
				return nil, errors.New("DSN declares the port more than once")
			}
			p.portSet = true
			if _, err := parsePortValue(value); err != nil {
				return nil, err
			}
		case keyDatabase, keyDbname:
			// pgx canonicalises dbname to database and its map is last-wins.
			p.database = value
		default:
			// pgx only recognises the lower-case keywords. Refusing a case
			// variant of a service keyword is the conservative choice: it can
			// never turn an unresolved service into a localhost assumption.
			if strings.EqualFold(key, keyService) || strings.EqualFold(key, keyServiceFile) {
				p.serviceSeen = true
			}
		}
	}
	return p, nil
}

// parseKeywordValueToken parses one value and returns the remaining input. It
// mirrors pgx v5.10.0's single-quote/backslash rules.
func parseKeywordValueToken(s string) (value, rest string, err error) {
	s = strings.TrimLeft(s, asciiWhitespace)
	if s == "" {
		return "", "", nil
	}
	if s[0] == '\'' {
		s = s[1:]
		end := 0
		for ; end < len(s); end++ {
			if s[end] == '\'' {
				return unescape(s[:end]), strings.TrimLeft(s[end+1:], asciiWhitespace), nil
			}
			if s[end] == '\\' {
				end++
				if end >= len(s) {
					return "", "", errors.New("DSN contains an invalid backslash escape")
				}
			}
		}
		return "", "", errors.New("DSN contains an unterminated quoted value")
	}

	end := 0
	for ; end < len(s); end++ {
		if strings.ContainsRune(asciiWhitespace, rune(s[end])) {
			break
		}
		if s[end] == '\\' {
			end++
			if end >= len(s) {
				return "", "", errors.New("DSN contains an invalid backslash escape")
			}
		}
	}
	return unescape(s[:end]), strings.TrimLeft(s[end:], asciiWhitespace), nil
}

// unescape matches pgx: only "\\" and "\'" are unescaped.
func unescape(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, `\\`, `\`), `\'`, `'`)
}

const asciiWhitespace = " \t\n\r\v\f"
