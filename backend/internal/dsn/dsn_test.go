package dsn

import (
	"strings"
	"testing"
)

// clearDSNEnv removes ambient libpq settings so each case tests the text of the
// DSN rather than the developer's shell.
func clearDSNEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"PGHOST", "PGPORT", "PGSERVICE", "PGSERVICEFILE"} {
		t.Setenv(key, "")
	}
}

func TestHostKeywordValueWhitespace(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name     string
		raw      string
		wantHost string
		wantDB   string
	}{
		{
			name:     "spaces around both assignments",
			raw:      `host = remote.example dbname = school`,
			wantHost: "remote.example",
			wantDB:   "school",
		},
		{
			name:     "space after equals only",
			raw:      `host= remote.example dbname= school`,
			wantHost: "remote.example",
			wantDB:   "school",
		},
		{
			name:     "space before equals only",
			raw:      `host =remote.example dbname =school`,
			wantHost: "remote.example",
			wantDB:   "school",
		},
		{
			name:     "local destination with spaces",
			raw:      `host = localhost dbname = acceptance_test`,
			wantHost: "localhost",
			wantDB:   "acceptance_test",
		},
		{
			name:     "multiple assignments and tabs",
			raw:      "host\t=\tremote.example\tdbname\t=\tschool",
			wantHost: "remote.example",
			wantDB:   "school",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, err := Host(tc.raw)
			if err != nil {
				t.Fatalf("Host failed: %v", err)
			}
			if host != tc.wantHost {
				t.Fatalf("host = %q, want %q", host, tc.wantHost)
			}
			if got := DatabaseName(tc.raw); got != tc.wantDB {
				t.Fatalf("database = %q, want %q", got, tc.wantDB)
			}
		})
	}
}

func TestHostQuotedValuesAndEscapes(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name     string
		raw      string
		wantHost string
		wantDB   string
	}{
		{
			name:     "quoted host and database",
			raw:      `host = 'remote.example' dbname = 'school name'`,
			wantHost: "remote.example",
			wantDB:   "school name",
		},
		{
			name:     "escaped quote in database",
			raw:      `host='remote.example' dbname='sch\'ool'`,
			wantHost: "remote.example",
			wantDB:   "sch'ool",
		},
		{
			name:     "escaped backslash in database",
			raw:      `host='remote.example' dbname='a\\b'`,
			wantHost: "remote.example",
			wantDB:   `a\b`,
		},
		{
			name:     "unquoted escaped backslash",
			raw:      `host=remote.example dbname=a\\b`,
			wantHost: "remote.example",
			wantDB:   `a\b`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, err := Host(tc.raw)
			if err != nil {
				t.Fatalf("Host failed: %v", err)
			}
			if host != tc.wantHost {
				t.Fatalf("host = %q, want %q", host, tc.wantHost)
			}
			if got := DatabaseName(tc.raw); got != tc.wantDB {
				t.Fatalf("database = %q, want %q", got, tc.wantDB)
			}
		})
	}
}

func TestServiceConfigurationsFailClosed(t *testing.T) {
	clearDSNEnv(t)
	cases := []string{
		`service = production`,
		`service=production`,
		`service =`,
		`SERVICE = production`,
		`servicefile = /path/to/service.conf`,
		`servicefile=/path/to/service.conf`,
		`host = remote.example service = production`,
	}
	for i, raw := range cases {
		if host, err := Host(raw); err == nil {
			t.Errorf("case %d: service DSN was accepted with host %q", i, host)
		}
		if IsLocal(raw) {
			t.Errorf("case %d: service DSN was classified local", i)
		}
	}

	t.Run("PGSERVICE environment", func(t *testing.T) {
		t.Setenv("PGSERVICE", "production")
		if _, err := Host(`dbname=acceptance_test`); err == nil {
			t.Fatal("unresolved PGSERVICE was treated as a known destination")
		}
	})
	t.Run("PGSERVICEFILE environment", func(t *testing.T) {
		t.Setenv("PGSERVICEFILE", "/path/to/service.conf")
		if _, err := Host(`dbname=acceptance_test`); err == nil {
			t.Fatal("unresolved PGSERVICEFILE was treated as a known destination")
		}
	})
	t.Run("explicit host wins over PGSERVICE", func(t *testing.T) {
		t.Setenv("PGSERVICE", "production")
		host, err := Host(`host = localhost dbname=school`)
		if err != nil {
			t.Fatalf("explicit host with PGSERVICE failed: %v", err)
		}
		if host != "localhost" {
			t.Fatalf("host = %q, want localhost", host)
		}
	})
	t.Run("explicit remote host stays remote with PGSERVICE", func(t *testing.T) {
		t.Setenv("PGSERVICE", "production")
		if IsLocal(`host = remote.example dbname=school`) {
			t.Fatal("explicit remote host was classified local")
		}
	})
}

func TestAmbiguousAndMalformedFailClosed(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name string
		raw  string
	}{
		{"duplicate host", `host=localhost host=remote.example dbname=school`},
		{"multi-host", `host=host1,host2 dbname=school`},
		{"empty host", `host=`},
		{"empty quoted host", `host='' dbname=school`},
		{"no equals", `host remote.example`},
		{"empty keyword", `=remote.example`},
		{"unterminated quote", `host='remote.example`},
		{"trailing backslash", `host=remote.example\`},
		{"unrecognised text", `not-a-dsn`},
		{"empty DSN", ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if host, err := Host(tc.raw); err == nil {
				t.Fatalf("Host accepted an ambiguous/malformed DSN with host %q", host)
			}
			if IsLocal(tc.raw) {
				t.Fatal("ambiguous/malformed DSN was classified local")
			}
			if got := DatabaseName(tc.raw); got != "" {
				t.Fatalf("DatabaseName returned %q for an ambiguous/malformed DSN", got)
			}
		})
	}
}

func TestURLSyntax(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name     string
		raw      string
		wantHost string
		wantDB   string
		wantErr  bool
	}{
		{
			name:     "localhost URL",
			raw:      `postgres://u:p@localhost:5432/acceptance_test`,
			wantHost: "localhost",
			wantDB:   "acceptance_test",
		},
		{
			name:     "remote URL",
			raw:      `postgres://u:p@remote.example:5432/school`,
			wantHost: "remote.example",
			wantDB:   "school",
		},
		{
			name:     "host query matches authority",
			raw:      `postgres://u:p@localhost:5432/school?host=localhost`,
			wantHost: "localhost",
			wantDB:   "school",
		},
		{
			name:     "host query overrides empty authority",
			raw:      `postgres:///school?host=remote.example`,
			wantHost: "remote.example",
			wantDB:   "school",
		},
		{
			name:     "database query overrides path",
			raw:      `postgres://u:p@localhost/school?dbname=acceptance_test`,
			wantHost: "localhost",
			wantDB:   "acceptance_test",
		},
		{name: "invalid URL", raw: `postgres://%zz`, wantErr: true},
		{name: "conflicting hosts", raw: `postgres://localhost/school?host=remote.example`, wantErr: true},
		{name: "repeated host parameters", raw: `postgres://localhost/school?host=localhost&host=remote.example`, wantErr: true},
		{name: "empty host parameter", raw: `postgres://remote.example/school?host=`, wantErr: true},
		{name: "service parameter", raw: `postgres://localhost/school?service=production`, wantErr: true},
		{name: "servicefile parameter", raw: `postgres://localhost/school?servicefile=/path/to/service.conf`, wantErr: true},
		{name: "multi-host authority", raw: `postgres://host1,host2/school`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, err := Host(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Host accepted an invalid/ambiguous URL with host %q", host)
				}
				if IsLocal(tc.raw) {
					t.Fatal("invalid/ambiguous URL was classified local")
				}
				return
			}
			if err != nil {
				t.Fatalf("Host failed: %v", err)
			}
			if host != tc.wantHost {
				t.Fatalf("host = %q, want %q", host, tc.wantHost)
			}
			if got := DatabaseName(tc.raw); got != tc.wantDB {
				t.Fatalf("database = %q, want %q", got, tc.wantDB)
			}
		})
	}
}

func TestDatabaseName(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"keyword dbname", `host=localhost dbname = acceptance_test`, "acceptance_test"},
		{"keyword database", `host=localhost database = school`, "school"},
		{"last database wins", `host=localhost dbname=school database=acceptance_test`, "acceptance_test"},
		{"uppercase DBNAME is not a pgx keyword", `host=localhost DBNAME=acceptance_test`, ""},
		{"URL path", `postgres://u:p@localhost/school`, "school"},
		{"URL dbname query", `postgres://u:p@localhost/school?dbname=acceptance_test`, "acceptance_test"},
		{"URL conflicting database names", `postgres://u:p@localhost/school?database=school&dbname=acceptance_test`, ""},
		{"service", `service=production dbname=acceptance_test`, ""},
		{"malformed", `not-a-dsn`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DatabaseName(tc.raw); got != tc.want {
				t.Fatalf("database = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsLocal(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"remote keyword/value with spaces", `host = remote.example dbname=school`, false},
		{"remote keyword/value mixed spaces", `host=remote.example dbname = school`, false},
		{"local keyword/value with spaces", `host = localhost dbname = acceptance_test`, true},
		{"quoted local host", `host = 'localhost' dbname = acceptance_test`, true},
		{"service", `service = production`, false},
		{"service keyword without spaces", `service=production`, false},
		{"servicefile", `servicefile = /path/to/service.conf`, false},
		{"unparseable", `not-a-dsn`, false},
		{"remote URL", `postgres://u:p@remote.example/school`, false},
		{"local URL", `postgres://u:p@localhost/school`, true},
		{"conflicting URL hosts", `postgres://localhost/school?host=remote.example`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLocal(tc.raw); got != tc.want {
				t.Fatalf("IsLocal = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("PGHOST remote with no explicit host", func(t *testing.T) {
		t.Setenv("PGHOST", "remote.example")
		if IsLocal(`dbname=acceptance_test`) {
			t.Fatal("PGHOST=remote.example was classified local")
		}
	})
	t.Run("PGHOST multi-host with no explicit host", func(t *testing.T) {
		t.Setenv("PGHOST", "host1,host2")
		if IsLocal(`dbname=acceptance_test`) {
			t.Fatal("multi-host PGHOST was classified local")
		}
	})
}

func TestPortValidation(t *testing.T) {
	clearDSNEnv(t)
	valid := []string{
		`host=localhost port=1 dbname=school`,
		`host=localhost port=5432 dbname=school`,
		`host=localhost port=65535 dbname=school`,
		`host=localhost port = 05432 dbname=school`,
		`host=localhost port='5432' dbname=school`,
		`postgres://localhost:1/school`,
		`postgres://localhost:5432/school`,
		`postgres://localhost:65535/school`,
		`postgres://localhost:05432/school`,
		`postgres://[::1]:5432/school`,
		`postgres://localhost/school?port=5432`,
		`postgres://localhost:5432/school?port=5432`,
	}
	for _, raw := range valid {
		if _, err := Host(raw); err != nil {
			t.Errorf("valid port declaration was rejected")
		}
	}

	invalid := []string{
		`host=localhost port=0 dbname=school`,
		`host=localhost port=65536 dbname=school`,
		`host=localhost port=-1 dbname=school`,
		`host=localhost port=notaport dbname=school`,
		`host=localhost port= dbname=school`,
		`host=localhost dbname=school port=`,
		`host=localhost dbname=school port=''`,
		`host=localhost port=5432,5433 dbname=school`,
		`host=localhost port=' 5432' dbname=school`,
		`host=localhost port=5432 port=5433 dbname=school`,
		`host=localhost port=5432 port=5432 dbname=school`,
		`postgres://localhost:0/school`,
		`postgres://localhost:65536/school`,
		`postgres://localhost:99999/school`,
		`postgres://localhost:/school`,
		`postgres://localhost:notaport/school`,
		`postgres://localhost/school?port=0`,
		`postgres://localhost/school?port=65536`,
		`postgres://localhost/school?port=notaport`,
		`postgres://localhost/school?port=`,
		`postgres://localhost/school?port=5432&port=5433`,
		`postgres://localhost/school?port=5432&port=5432`,
		`postgres://localhost:5432/school?port=5433`,
		`postgres://[::1]:0/school`,
	}
	for _, raw := range invalid {
		if _, err := Host(raw); err == nil {
			t.Errorf("invalid port declaration was accepted")
		}
		if IsLocal(raw) {
			t.Errorf("invalid port declaration was classified local")
		}
	}

	t.Run("PGPORT valid with no explicit port", func(t *testing.T) {
		t.Setenv("PGPORT", "5432")
		if _, err := Host(`host=localhost dbname=school`); err != nil {
			t.Fatalf("valid PGPORT was rejected: %v", err)
		}
	})
	t.Run("PGPORT invalid with no explicit port", func(t *testing.T) {
		t.Setenv("PGPORT", "notaport")
		if _, err := Host(`host=localhost dbname=school`); err == nil {
			t.Fatal("invalid PGPORT was accepted")
		}
	})
	t.Run("PGPORT with whitespace", func(t *testing.T) {
		t.Setenv("PGPORT", " 5432")
		if _, err := Host(`host=localhost dbname=school`); err == nil {
			t.Fatal("whitespace-padded PGPORT was accepted")
		}
	})
	t.Run("PGPORT zero", func(t *testing.T) {
		t.Setenv("PGPORT", "0")
		if _, err := Host(`host=localhost dbname=school`); err == nil {
			t.Fatal("PGPORT 0 was accepted")
		}
	})
	t.Run("explicit valid port wins over invalid PGPORT", func(t *testing.T) {
		t.Setenv("PGPORT", "notaport")
		if _, err := Host(`host=localhost port=5432 dbname=school`); err != nil {
			t.Fatalf("explicit port did not win over PGPORT: %v", err)
		}
	})
}

func TestHostLocalityExact(t *testing.T) {
	clearDSNEnv(t)
	local := []string{
		"localhost",
		"127.0.0.1",
		"127.0.0.2",
		"::1",
		"0:0:0:0:0:0:0:1",
		"::ffff:127.0.0.1",
		"/tmp",
	}
	for _, host := range local {
		if !IsLocalHost(host) {
			t.Errorf("exact local host was rejected")
		}
	}
	nonLocal := []string{
		"",
		" localhost",
		"localhost ",
		" localhost ",
		"\tlocalhost",
		"127.0.0.1 ",
		" ::1",
		"localhost.",
		"0.0.0.0",
		"/tmp ",
		"localhost\n",
	}
	for _, host := range nonLocal {
		if IsLocalHost(host) {
			t.Errorf("non-exact/non-local host was accepted")
		}
	}

	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"exact quoted localhost", `host='localhost' dbname=school`, true},
		{"padded quoted localhost", `host=' localhost ' dbname=school`, false},
		{"trailing padded localhost", `host='localhost ' dbname=school`, false},
		{"leading padded localhost", `host=' localhost' dbname=school`, false},
		{"exact IPv4 loopback", `host='127.0.0.1' dbname=school`, true},
		{"exact IPv4 loopback range", `host='127.0.0.2' dbname=school`, true},
		{"exact IPv6 loopback", `host='::1' dbname=school`, true},
		{"padded IPv6 loopback", `host=' ::1' dbname=school`, false},
		{"exact Unix socket", `host='/tmp' dbname=school`, true},
		{"padded Unix socket", `host=' /tmp' dbname=school`, false},
		{"whitespace-only host", `host=' ' dbname=school`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLocal(tc.raw); got != tc.want {
				t.Fatalf("IsLocal = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("padded PGHOST", func(t *testing.T) {
		t.Setenv("PGHOST", " localhost ")
		if IsLocal(`dbname=school`) {
			t.Fatal("whitespace-padded PGHOST was classified local")
		}
	})
	t.Run("exact PGHOST", func(t *testing.T) {
		t.Setenv("PGHOST", "localhost")
		if !IsLocal(`dbname=school`) {
			t.Fatal("exact localhost PGHOST was not classified local")
		}
	})
}

func TestURLIPAndEncodedForms(t *testing.T) {
	clearDSNEnv(t)
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"IPv4 loopback URL", `postgres://127.0.0.1:5432/school`, true},
		{"IPv4 loopback range URL", `postgres://127.0.0.2/school`, true},
		{"IPv6 loopback URL", `postgres://[::1]:5432/school`, true},
		{"IPv6 loopback URL no port", `postgres://[::1]/school`, true},
		{"IPv4-mapped IPv6 loopback URL", `postgres://[::ffff:127.0.0.1]:5432/school`, true},
		{"encoded localhost query", `postgres:///school?host=local%68ost`, true},
		{"padded encoded localhost query", `postgres:///school?host=%20localhost`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLocal(tc.raw); got != tc.want {
				t.Fatalf("IsLocal = %v, want %v", got, tc.want)
			}
		})
	}

	if got := DatabaseName(`postgres://u:p@localhost/school?dbname=acceptance%5Ftest`); got != "acceptance_test" {
		t.Fatalf("encoded dbname = %q, want acceptance_test", got)
	}
	if got := DatabaseName(`postgres://u:p@localhost/school?dbname=acceptance%20test`); got != "acceptance test" {
		t.Fatalf("encoded dbname with space = %q", got)
	}
}

func TestHostErrorsDoNotEchoDSN(t *testing.T) {
	clearDSNEnv(t)
	raw := `host='unterminated`
	_, err := Host(raw)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), raw) {
		t.Fatal("error repeated the DSN text")
	}
}
