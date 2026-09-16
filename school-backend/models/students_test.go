package models

import "testing"

// TestDepartureStatusNeverGraduates is the important one: a student who
// transfers out, withdraws, or relocates must never be recorded as having
// graduated. Graduation is a separate academic outcome with its own columns
// and its own endpoint.
func TestDepartureStatusNeverGraduates(t *testing.T) {
	for reason := range DepartureReasons {
		status := DepartureStatusForReason(reason)
		if status == StudentStatusGraduated {
			t.Errorf("reason %q maps to %q -- a departure must never be recorded as a graduation", reason, status)
		}
		if status != StudentStatusTransferred && status != StudentStatusInactive {
			t.Errorf("reason %q maps to unexpected status %q", reason, status)
		}
	}
}

// TestDepartureStatusForReason pins the transfer/everything-else split, so a
// withdrawal is not reported as a transfer to another school.
func TestDepartureStatusForReason(t *testing.T) {
	cases := map[string]string{
		"transfer":   StudentStatusTransferred,
		"withdrawal": StudentStatusInactive,
		"relocation": StudentStatusInactive,
		"other":      StudentStatusInactive,
	}
	for reason, want := range cases {
		if got := DepartureStatusForReason(reason); got != want {
			t.Errorf("DepartureStatusForReason(%q) = %q, want %q", reason, got, want)
		}
	}
	// An unrecognised value must still fall on the safe side rather than
	// defaulting to a claim the school cannot support.
	if got := DepartureStatusForReason("something-else"); got != StudentStatusInactive {
		t.Errorf("unknown reason mapped to %q, want %q", got, StudentStatusInactive)
	}
}

// TestDepartureReasonLabel checks that stored values render as readable text
// and that an unknown value is shown as-is rather than silently dropped.
func TestDepartureReasonLabel(t *testing.T) {
	if got := DepartureReasonLabel("transfer"); got != "School transfer" {
		t.Errorf("DepartureReasonLabel(transfer) = %q", got)
	}
	if got := DepartureReasonLabel("legacy-value"); got != "legacy-value" {
		t.Errorf("unknown reason should pass through unchanged, got %q", got)
	}
}

func TestStudentStatusLabel(t *testing.T) {
	cases := map[string]string{
		StudentStatusActive:      "Active",
		StudentStatusGraduated:   "Graduated",
		StudentStatusTransferred: "Transferred",
		StudentStatusInactive:    "Left school",
	}
	for status, want := range cases {
		if got := StudentStatusLabel(status); got != want {
			t.Errorf("StudentStatusLabel(%q) = %q, want %q", status, got, want)
		}
	}
}
