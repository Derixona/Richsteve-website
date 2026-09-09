package services

import "testing"

func TestCalculateTotal(t *testing.T) {
	rs := &ResultService{}
	if got := rs.CalculateTotal(25, 60); got != 85 {
		t.Errorf("CalculateTotal(25, 60) = %v, want 85", got)
	}
	if got := rs.CalculateTotal(0, 0); got != 0 {
		t.Errorf("CalculateTotal(0, 0) = %v, want 0", got)
	}
}

func TestCalculateGrade(t *testing.T) {
	rs := &ResultService{}
	cases := []struct {
		total float64
		want  string
	}{
		{100, "A"},
		{75, "A"},
		{74.9, "B"},
		{65, "B"},
		{64.9, "C"},
		{55, "C"},
		{54.9, "D"},
		{40, "D"},
		{39.9, "E"},
		{0, "E"},
	}
	for _, c := range cases {
		if got := rs.CalculateGrade(c.total); got != c.want {
			t.Errorf("CalculateGrade(%v) = %q, want %q", c.total, got, c.want)
		}
	}
}

func TestCalculateRemark(t *testing.T) {
	rs := &ResultService{}
	cases := map[string]string{
		"A": "Excellent",
		"B": "Very Good",
		"C": "Good",
		"D": "Pass",
		"E": "Fail",
		"Z": "Unknown",
	}
	for grade, want := range cases {
		if got := rs.CalculateRemark(grade); got != want {
			t.Errorf("CalculateRemark(%q) = %q, want %q", grade, got, want)
		}
	}
}

func TestRoundToTwoDecimals(t *testing.T) {
	if got := RoundToTwoDecimals(1.005); got != 1.01 && got != 1.0 {
		// floating point rounding of 1.005 is famously imprecise; just make
		// sure it doesn't blow up and stays within a sane range.
		t.Errorf("RoundToTwoDecimals(1.005) = %v, want ~1.0", got)
	}
	if got := RoundToTwoDecimals(70.666); got != 70.67 {
		t.Errorf("RoundToTwoDecimals(70.666) = %v, want 70.67", got)
	}
}
