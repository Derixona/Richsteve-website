package database

import (
	"strings"
	"testing"
)

// These tests cover the rebaseline mechanism: the one sanctioned way a migration
// that was edited after it was applied can be reconciled without touching
// schema_migrations.
//
// The cases that matter most are the NEGATIVE ones. A rebaseline exists to stop a
// warning for one specific, verified piece of drift -- so the tests below are
// mostly about proving it does not widen: a different recorded checksum, or any
// further edit to the file, must put the warning back.

const (
	declaredApplied = "e77a011988c0a7f6f37d6d47156e8d45d6daa1c2a0f8e056865de7d26890d95f"
	otherChecksum   = "1111111111111111111111111111111111111111111111111111111111111111"
)

// withDeclaration appends the two declaration lines to a migration body with
// payload, the way a real rebaselined file carries them, and returns the
// resulting file text together with the body checksum that text should declare.
//
// body must end in a newline, as every migration file does.
func withDeclaration(t *testing.T, body string) (string, string) {
	t.Helper()
	if !strings.HasSuffix(body, "\n") {
		t.Fatalf("fixture body must end in a newline, got %q", body)
	}
	declLines := "-- rebaselined-applied-checksum: " + declaredApplied + "\n" +
		"-- rebaselined-body-checksum: " + rebaselineBodyChecksum(body) + "\n"
	return body + declLines, rebaselineBodyChecksum(body)
}

func TestParseRebaselineReadsBothDeclarations(t *testing.T) {
	body := "-- a migration\nSELECT 1;\n" +
		"-- rebaselined-applied-checksum: " + declaredApplied + "\n" +
		"-- rebaselined-body-checksum: 392679b8e4968c9eb4953c6a4d73238a9b69bcd5eb720c6217e76e6aa77b8d10\n"

	decl, err := parseRebaseline(body)
	if err != nil {
		t.Fatalf("a complete declaration must parse, got %v", err)
	}
	if decl.appliedChecksum != declaredApplied {
		t.Errorf("appliedChecksum = %q, want %q", decl.appliedChecksum, declaredApplied)
	}
	if decl.bodyChecksum != "392679b8e4968c9eb4953c6a4d73238a9b69bcd5eb720c6217e76e6aa77b8d10" {
		t.Errorf("bodyChecksum = %q, want the declared value", decl.bodyChecksum)
	}
}

func TestParseRebaselineWithoutDeclarationsIsNotAnError(t *testing.T) {
	// Every migration except a rebaselined one takes this path, so it must be
	// silent and must yield the zero value.
	for _, body := range []string{
		"",
		"-- an ordinary migration\nALTER TABLE students ADD COLUMN IF NOT EXISTS x INT;\n",
		// Prose that mentions the directive, but not as a declaration line.
		"-- see the rebaselined-applied-checksum note in migration 014\nSELECT 1;\n",
	} {
		decl, err := parseRebaseline(body)
		if err != nil {
			t.Errorf("body %q should not be an error, got %v", body, err)
		}
		if decl.appliedChecksum != "" || decl.bodyChecksum != "" {
			t.Errorf("body %q produced a declaration %+v, want the zero value", body, decl)
		}
	}
}

func TestParseRebaselineRejectsHalfADeclaration(t *testing.T) {
	// A declaration with only one of its two values must be reported, not
	// ignored. Ignoring it silently would look like the drift was accounted for
	// when only half of it was stated.
	half := []string{
		"-- rebaselined-applied-checksum: " + declaredApplied + "\n",
		"-- rebaselined-body-checksum: 392679b8e4968c9eb4953c6a4d73238a9b69bcd5eb720c6217e76e6aa77b8d10\n",
		"-- rebaselined-applied-checksum:\n-- rebaselined-body-checksum: abc\n",
	}
	for _, body := range half {
		if _, err := parseRebaseline(body); err == nil {
			t.Errorf("body %q states only half a declaration and must be reported", body)
		}
	}
}

func TestRebaselineBodyChecksumIgnoresDeclarationLinesAndTracksEverythingElse(t *testing.T) {
	body := "-- a migration\nSELECT 1;\n"

	// The declaration lines are excluded, which is what lets a file state its own
	// body hash without that statement changing the value it states.
	withDecl, expected := withDeclaration(t, body)
	if got := rebaselineBodyChecksum(withDecl); got != expected {
		t.Errorf("adding declaration lines changed the body checksum: %q, want %q", got, expected)
	}
	if got := rebaselineBodyChecksum(body); got != expected {
		t.Errorf("body checksum of the undeclared text = %q, want %q", got, expected)
	}

	// Anything else must move it, or a rebaseline could hide a later edit.
	for _, edited := range []string{
		body + "\nALTER TABLE students DROP COLUMN x;\n", // an appended statement
		"-- a migration\nSELECT 2;\n",                    // an altered statement
		"-- a migration\n SELECT 1;\n",                   // whitespace only
	} {
		if rebaselineBodyChecksum(edited) == expected {
			t.Errorf("editing the body to %q left the checksum unchanged; a rebaseline must not survive a later edit", edited)
		}
	}
}

func TestClassifyAppliedMigration(t *testing.T) {
	const body = "-- a migration\nSELECT 1;\n"
	withDecl, _ := withDeclaration(t, body)

	undeclared := migrationFile{version: "014_x.sql", body: body, checksum: "file-checksum"}
	decl, err := parseRebaseline(withDecl)
	if err != nil {
		t.Fatalf("fixture declaration did not parse: %v", err)
	}
	declared := migrationFile{version: "014_x.sql", body: withDecl, checksum: "file-checksum", rebaseline: decl}

	cases := []struct {
		name     string
		file     migrationFile
		recorded string
		want     migrationDrift
	}{
		{
			name:     "file unchanged since it was applied",
			file:     undeclared,
			recorded: "file-checksum",
			want:     driftNone,
		},
		{
			name:     "declared drift on the declared revision",
			file:     declared,
			recorded: declaredApplied,
			want:     driftRebaselined,
		},
		{
			name:     "edited with no declaration",
			file:     undeclared,
			recorded: "something-else",
			want:     driftModified,
		},
		{
			// A third revision nobody declared: the database applied bytes that
			// are neither this file nor the revision the declaration names. It
			// must warn.
			name:     "recorded checksum is neither the file nor the declared revision",
			file:     declared,
			recorded: otherChecksum,
			want:     driftModified,
		},
		{
			// The declaration matched once, but the file has been edited since.
			// This is the case that keeps a rebaseline from becoming a permanent
			// licence to edit an applied migration.
			name: "file edited again after the rebaseline",
			file: migrationFile{
				version:    "014_x.sql",
				body:       withDecl + "\nSELECT 2;\n",
				checksum:   "file-checksum",
				rebaseline: decl,
			},
			recorded: declaredApplied,
			want:     driftModified,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := classifyAppliedMigration(c.file, c.recorded); got != c.want {
				t.Errorf("classifyAppliedMigration() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestEmbeddedMigrationRebaselinesAreValid is the guard that keeps a declaration
// honest. It reads the migrations that actually ship, so a stale body checksum --
// or an edit made without re-running the hash -- fails the build here rather than
// only showing up as a warning at startup.
func TestEmbeddedMigrationRebaselinesAreValid(t *testing.T) {
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}

	declared := 0
	for _, file := range files {
		if file.rebaseline.appliedChecksum == "" {
			continue
		}
		declared++

		if got := rebaselineBodyChecksum(file.body); got != file.rebaseline.bodyChecksum {
			t.Errorf("%s declares body-checksum %s but its body hashes to %s; "+
				"recompute it and update the declaration, or move the change into a new migration",
				file.version, file.rebaseline.bodyChecksum, got)
		}
		// A truncated paste is the easy way to get this wrong, and it fails
		// silently by never matching, so check the shape too.
		for name, value := range map[string]string{
			"applied-checksum": file.rebaseline.appliedChecksum,
			"body-checksum":    file.rebaseline.bodyChecksum,
		} {
			if len(value) != 64 {
				t.Errorf("%s: %s is %d characters, want 64 (a full sha256)", file.version, name, len(value))
			}
			if strings.ToLower(value) != value {
				t.Errorf("%s: %s must be lowercase hex, got %q", file.version, name, value)
			}
		}
		// The declaration is only meaningful when the recorded and file checksums
		// genuinely differ -- i.e. the file really was edited after application.
		if file.rebaseline.appliedChecksum == file.checksum {
			t.Errorf("%s declares a rebaseline to a checksum identical to its own; "+
				"no drift exists, so the declaration should be removed", file.version)
		}
	}

	if declared == 0 {
		t.Fatal("no rebaseline declarations found; if the 014 reconciliation was removed, delete this test too rather than leaving it vacuous")
	}
}
