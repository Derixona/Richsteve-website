package helpers

import "strings"

// Phone-number normalisation, in one place so the SMS transport and any write
// path that wants to check a number before storing it agree on what a number
// is.
//
// WHY REFUSING IS THE FEATURE. A phone number guessed wrong does not fail
// visibly: it resolves to a real handset belonging to somebody else, and the
// message goes to them. An acknowledgment naming an applicant, or a receipt
// naming a child, delivered to a stranger is a disclosure that cannot be taken
// back. Every rule below is therefore biased toward returning ok=false, and a
// caller's job when it sees false is to skip the message -- never to repair the
// number.
//
// WHAT IS ACCEPTED. The school is in Nigeria and its records are overwhelmingly
// Nigerian mobile numbers written in the local trunk form ("08012345678",
// often typed "080 1234 5678"). Those, plus anything carrying an explicit
// international marker, are the only shapes that are unambiguous:
//
//	08012345678        Nigerian local, trunk prefix   -> +2348012345678
//	+2348012345678     Nigerian, international form   -> +2348012345678
//	2348012345678      Nigerian, country code no plus -> +2348012345678
//	+447911123456      another country, explicit "+"  -> +447911123456
//	00447911123456     international "00" prefix      -> +447911123456
//
// WHAT IS REJECTED, AND WHY EACH REJECTION IS CORRECT:
//
//	8012345678         no trunk prefix, no "+". Under E.164 this is
//	                   indistinguishable from a number in another country whose
//	                   calling code begins with 8, and the digits alone do not
//	                   say which was meant. Ambiguous, so refused.
//	08112345678        a local number whose subscriber part does not begin with
//	                   7, 8 or 9. Nigeria allocates mobile numbers only in
//	                   those ranges, so this is a landline or a mis-typed
//	                   number; an SMS to it fails or bills for nothing.
//	""                 nothing to send to. An empty column is the ordinary case
//	                   rather than an error, and the caller skips it quietly.
//	"not a number"     malformed.
//	+2341234567890123  longer than E.164 permits.
//
// NORMALISATION NEVER REWRITES STORED DATA. The database keeps every number
// exactly as it was entered; the E.164 form exists only on the way to the
// provider. Silently rewriting a stored number would be indistinguishable from
// data corruption to whoever noticed it later, and it would erase the only
// record of what the family actually typed.

const (
	// maxE164Digits is the most digits E.164 permits in a complete number,
	// country code included.
	maxE164Digits = 15

	// minE164Digits is the shortest thing treated as a real international
	// number. E.164 sets no minimum beyond the calling code, but every
	// assigned code is followed by several digits, and a lower floor would
	// let "1234567" through to the provider.
	minE164Digits = 8

	// nigeriaCountryCode is Nigeria's calling code, written without the plus.
	nigeriaCountryCode = "234"

	// nigerianMobileLocalLength is a Nigerian mobile number in trunk form,
	// leading zero included -- what "08012345678" is.
	nigerianMobileLocalLength = 11

	// nigerianSubscriberLength is the national significant number that follows
	// the country code -- what "8012345678" is.
	nigerianSubscriberLength = 10

	// maxPhoneInputRunes bounds what will be parsed at all. It is far longer
	// than any real number and short enough that a pasted paragraph, a
	// template string, or a column full of junk is refused before parsing
	// rather than after.
	maxPhoneInputRunes = 40

	// phoneSeparators are the characters people type between the groups of a
	// number. They carry no meaning and are removed before anything is
	// decided. The newline and carriage return are here on purpose: a value
	// that reached a database column with a line break in it should be
	// recognised as a number and normalised, not refused as malformed.
	phoneSeparators = " \t\r\n.-()"
)

// NormalizePhone converts a stored or submitted phone number to E.164.
//
// It returns the E.164 form -- "+" followed by 8 to 15 digits -- and true, or
// the empty string and false when the number cannot be determined with
// confidence. Callers MUST NOT send to a number this function refuses; see the
// file comment for why a wrong guess is worse than a missing message.
func NormalizePhone(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if len([]rune(trimmed)) > maxPhoneInputRunes {
		return "", false
	}

	// A separator is only a separator BETWEEN digits. A value that opens with
	// "-" or "." is a sign or a list marker, and one that ends with a separator
	// is a truncation -- neither is a phone number, however good the digits in
	// the middle look. The check is here rather than inside the loop because it
	// is about POSITION, and the loop has already discarded position by the
	// time it could ask.
	trimmedRunes := []rune(trimmed)
	if !isPhoneDigit(trimmedRunes[0]) && trimmedRunes[0] != '+' {
		return "", false
	}
	if !isPhoneDigit(trimmedRunes[len(trimmedRunes)-1]) {
		return "", false
	}

	plus := strings.HasPrefix(trimmed, "+")
	body := trimmed
	if plus {
		body = trimmed[1:]
	}

	var digits strings.Builder
	for _, r := range body {
		switch {
		case isPhoneDigit(r):
			digits.WriteRune(r)
		case strings.ContainsRune(phoneSeparators, r):
			// Grouping only; dropped.
		default:
			// A letter or symbol means this is not a phone number. Refusing
			// here is what stops "call 0803..." or a pasted address from
			// being half-parsed into something that looks sendable.
			return "", false
		}
	}

	national := digits.String()
	if national == "" {
		return "", false
	}

	// "00" is the international access prefix in Nigeria and most of the
	// world, and it means the same thing as a leading "+". Normalising it to
	// one here rather than passing it through is what stops "00447911123456"
	// from being read as a country code of 0044.
	if !plus && strings.HasPrefix(national, "00") {
		plus = true
		national = national[2:]
		if national == "" {
			return "", false
		}
	}

	if plus {
		return normalizeInternational(national)
	}
	return normalizeWithoutInternationalMarker(national)
}

// isPhoneDigit reports whether r is one of the ten characters that may appear in
// a phone number. Named rather than inlined so the "is this a digit" question
// reads the same in the position check and in the loop.
func isPhoneDigit(r rune) bool { return r >= '0' && r <= '9' }

// normalizeInternational validates a number that has already declared itself
// international, by a leading "+" or a leading "00".
func normalizeInternational(digits string) (string, bool) {
	if len(digits) < minE164Digits || len(digits) > maxE164Digits {
		return "", false
	}
	if strings.HasPrefix(digits, nigeriaCountryCode) {
		return normalizeNigerianSubscriber(digits, len(nigeriaCountryCode))
	}
	return "+" + digits, true
}

// normalizeWithoutInternationalMarker validates a number that carries no "+"
// and no "00", and which must therefore be in Nigerian form to be accepted.
func normalizeWithoutInternationalMarker(digits string) (string, bool) {
	switch {
	case strings.HasPrefix(digits, "0"):
		// Trunk form: "08012345678". The leading zero is replaced by the
		// country code, which is exactly what it stands in for.
		if len(digits) != nigerianMobileLocalLength {
			return "", false
		}
		return normalizeNigerianSubscriber(nigeriaCountryCode+digits[1:], len(nigeriaCountryCode))
	case strings.HasPrefix(digits, nigeriaCountryCode):
		// "2348012345678" -- the country code written out without a plus.
		return normalizeNigerianSubscriber(digits, len(nigeriaCountryCode))
	default:
		// No trunk prefix, no country code, no "+". Ambiguous by
		// construction; refused rather than guessed at.
		return "", false
	}
}

// normalizeNigerianSubscriber checks the part after the country code against
// the ranges Nigeria actually allocates to mobile subscribers, and returns the
// E.164 form.
func normalizeNigerianSubscriber(digits string, codeLength int) (string, bool) {
	if len(digits) != codeLength+nigerianSubscriberLength {
		return "", false
	}

	subscriber := digits[codeLength:]
	switch subscriber[0] {
	case '7', '8', '9':
		// The only leading digits Nigeria issues to mobile networks (070x,
		// 080x, 081x, 090x, 091x and so on). A number outside those ranges is
		// a landline or a typo; an SMS to it cannot be delivered and may
		// still be billed for.
		return "+" + digits, true
	default:
		return "", false
	}
}
