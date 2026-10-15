package helpers

import (
	"regexp"
	"strings"
	"testing"
)

// e164Shape is what every accepted result must look like: a plus and 8 to 15
// digits, and nothing else. It is checked for every accepted case below rather
// than trusted, because the whole value of NormalizePhone is that its output is
// safe to hand to a provider unexamined.
var e164Shape = regexp.MustCompile(`^\+[0-9]{8,15}$`)

// TestNormalizePhone covers the shapes the school's records actually contain,
// grouped by the question each group asks. The groups are separate functions'
// worth of cases kept in one table so the ACCEPT/REJECT boundary is visible in
// one place: a number that moves from one group to the other is the change that
// matters, and it should be a one-line diff.
func TestNormalizePhone(t *testing.T) {
	const (
		accept = true
		reject = false
	)

	cases := []struct {
		name  string
		raw   string
		want  string
		valid bool
	}{
		// --- Valid Nigerian local numbers, in trunk form ---------------------
		//
		// The dominant shape in this school's data. Every 07x/08x/09x prefix
		// Nigeria actually issues is represented, because the subscriber range
		// check is the thing most likely to be got wrong by a later edit.
		{"local MTN 0803", "08031234567", "+2348031234567", accept},
		{"local 0805", "08051234567", "+2348051234567", accept},
		{"local 0806", "08061234567", "+2348061234567", accept},
		{"local 0703", "07031234567", "+2347031234567", accept},
		{"local 0705", "07051234567", "+2347051234567", accept},
		{"local 0708", "07081234567", "+2347081234567", accept},
		{"local 0810", "08101234567", "+2348101234567", accept},
		{"local 0813", "08131234567", "+2348131234567", accept},
		{"local 0903", "09031234567", "+2349031234567", accept},
		{"local 0915", "09151234567", "+2349151234567", accept},
		{"local with surrounding whitespace", "  08031234567  ", "+2348031234567", accept},

		// --- International-format numbers ------------------------------------
		//
		// Both the explicit "+" and the "00" access prefix, for Nigeria and for
		// other countries. A Nigerian number written internationally must come
		// back identical to the same number written locally -- that equality is
		// the point of normalising at all.
		{"nigerian with plus", "+2348031234567", "+2348031234567", accept},
		{"nigerian with plus and leading zero kept", "+23408031234567", "", reject},
		{"nigerian country code, no plus", "2348031234567", "+2348031234567", accept},
		{"nigerian 00 prefix", "002348031234567", "+2348031234567", accept},
		{"uk mobile", "+447911123456", "+447911123456", accept},
		{"uk mobile 00 prefix", "00447911123456", "+447911123456", accept},
		{"us number", "+14155552671", "+14155552671", accept},
		{"ghana number", "+233244123456", "+233244123456", accept},
		{"kenya number", "+254712345678", "+254712345678", accept},

		// --- Numbers written with spaces, hyphens and brackets ---------------
		//
		// What people type. Separators carry no meaning and must be removed, not
		// treated as definitional: refusing "080 1234 5678" would reject a
		// perfectly good number over how it was punctuated.
		{"local with spaces", "080 3123 4567", "+2348031234567", accept},
		{"local with hyphens", "080-3123-4567", "+2348031234567", accept},
		{"international with spaces", "+234 803 123 4567", "+2348031234567", accept},
		{"international with hyphens and brackets", "+1 (415) 555-2671", "+14155552671", accept},
		{"separators only between groups", "0703.123.4567", "+2347031234567", accept},
		{"nothing but separators around digits", "\t08031234567\r\n", "+2348031234567", accept},
		{"a separator inside the country code", "+2 3 4 8 0 3 1 2 3 4 5 6 7", "+2348031234567", accept},

		// --- Empty numbers ---------------------------------------------------
		//
		// An empty column is the ordinary case, not an error, and the caller
		// skips it quietly. It must still be refused, because "" is not a
		// recipient.
		{"empty string", "", "", reject},
		{"spaces only", "   ", "", reject},
		{"tabs and newlines only", "\t\n ", "", reject},
		{"a lone plus", "+", "", reject},

		// --- Ambiguous numbers -----------------------------------------------
		//
		// THE MOST IMPORTANT GROUP. Each of these could be read two ways, and a
		// guess sends a family's message to a stranger. Refusing is the only
		// answer that cannot cause a disclosure.
		{"subscriber only, no trunk prefix", "8012345678", "", reject},
		{"subscriber only, 7 prefix", "7012345678", "", reject},
		{"subscriber only, 9 prefix", "9012345678", "", reject},
		{"missing a digit", "0803123456", "", reject},
		{"one digit too many", "080312345678", "", reject},
		{"short country-code form", "234803123", "", reject},
		{"bare digits below the E.164 floor", "1234567", "", reject},

		// --- Malformed input -------------------------------------------------
		//
		// A letter anywhere means this is not a phone number, and half-parsing
		// it is worse than refusing it: "call 08031234567" would otherwise
		// become a sendable number.
		{"letters", "not a number", "", reject},
		{"a number with a word", "08031234567 home", "", reject},
		{"letters inside", "0803ABC4567", "", reject},
		{"a pasted sentence", "Ring the office on 08031234567 tomorrow", "", reject},
		{"an email address", "parent@example.com", "", reject},
		{"a URL", "https://example.com", "", reject},
		{"a slash", "0803/123/4567", "", reject},
		{"a comma", "0803,123,4567", "", reject},
		{"two plus signs", "++2348031234567", "", reject},
		{"a plus in the middle", "234+8031234567", "", reject},
		{"a minus sign", "-08031234567", "", reject},

		// --- Overlength values -----------------------------------------------
		//
		// Refused before parsing where the input is absurdly long, and by the
		// E.164 ceiling where it is merely too long. Either way nothing reaches
		// the provider.
		{"E.164 maximum plus one digit", "+2341234567890123", "", reject},
		{"many digits", "0123456789012345678901234567890", "", reject},
		{"a pasted paragraph", strings.Repeat("08031234567 ", 10), "", reject},

		// --- Numbers that are well-formed but not mobile ---------------------
		//
		// Nigerian LANDLINE prefixes. Deliberately refused: SMS to a landline
		// cannot be delivered and may still be billed.
		//
		// The check that produces these rejections is the subscriber-range test
		// in normalizeNigerianSubscriber -- Nigeria issues mobile numbers only
		// in the 07x, 08x and 09x ranges, so anything else is a landline or a
		// typo. NOTE that 0811 is NOT one of these: it is a real MTN mobile
		// range, and a number like 08112345678 must still be accepted, which is
		// what keeps this group from being written as "anything odd-looking".
		{"lagos landline, 10 digits", "0123456789", "", reject},
		{"landline trunk form, 11 digits", "01234567890", "", reject},
		{"landline in country-code form", "+2341234567890", "", reject},
		// The contrast case, kept beside them on purpose: 0811 IS a real MTN
		// mobile range, so this must be accepted. Without it, the three
		// rejections above could be satisfied by a rule that refuses anything
		// beginning "08".
		{"0811 is a mobile range, not a landline", "08112345678", "+2348112345678", accept},

		// --- The E.164 boundaries themselves --------------------------------
		{"shortest accepted international", "+12345678", "+12345678", accept},
		{"longest accepted international", "+123456789012345", "+123456789012345", accept},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NormalizePhone(tc.raw)

			if ok != tc.valid {
				t.Fatalf("NormalizePhone(%q): ok = %v, want %v (got %q)", tc.raw, ok, tc.valid, got)
			}
			if got != tc.want {
				t.Fatalf("NormalizePhone(%q) = %q, want %q", tc.raw, got, tc.want)
			}
			if !ok {
				return
			}

			// Every accepted answer must be something a provider can be handed
			// without a second look.
			if !e164Shape.MatchString(got) {
				t.Errorf("NormalizePhone(%q) = %q, which is not E.164", tc.raw, got)
			}
			if len(got) > 16 { // "+" plus at most 15 digits
				t.Errorf("NormalizePhone(%q) = %q, which exceeds E.164's 15 digits", tc.raw, got)
			}
		})
	}
}

// TestNormalizePhoneIsIdempotent pins the property that makes the function safe
// to call on a value that has already been through it.
//
// This matters because a number can pass through normalisation twice in
// practice: Enqueue normalises before writing the outbox row, and SendSMS
// normalises again on the way out. If the second pass changed the first pass's
// output, the outbox and the wire would disagree, and the stored recipient
// would no longer be the number anybody was shown.
func TestNormalizePhoneIsIdempotent(t *testing.T) {
	inputs := []string{
		"08031234567", "07031234567", "09031234567",
		"+2348031234567", "2348031234567", "002348031234567",
		"+447911123456", "+14155552671",
		"080 3123 4567", "+234 803 123 4567",
	}

	for _, in := range inputs {
		once, ok := NormalizePhone(in)
		if !ok {
			t.Fatalf("NormalizePhone(%q) refused an input this test expects to be accepted", in)
		}
		twice, ok := NormalizePhone(once)
		if !ok {
			t.Fatalf("NormalizePhone(%q) refused its own output %q", in, once)
		}
		if twice != once {
			t.Errorf("normalising twice changed the number: %q -> %q -> %q", in, once, twice)
		}
	}
}

// TestNormalizePhoneDoesNotInventInternationalNumbers pins the boundary that
// keeps a local number from being mistaken for a foreign one.
//
// A bare ten-digit subscriber number beginning with 8 is the shape this is
// about: read as Nigerian it is a typo, read as a number in a country whose
// calling code starts with 8 it is somebody else's handset. There is no way to
// tell, so the answer must be no -- and specifically must NOT be "assume
// Nigeria and prepend 234", which is the tempting repair.
func TestNormalizePhoneDoesNotInventInternationalNumbers(t *testing.T) {
	for _, raw := range []string{"8012345678", "8123456789", "9012345678"} {
		got, ok := NormalizePhone(raw)
		if ok {
			t.Errorf("NormalizePhone(%q) accepted a number with no trunk prefix and no "+
				"international marker, producing %q; it must be refused because the country "+
				"cannot be determined from the digits alone", raw, got)
		}
	}
}
