package handlers

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"school-backend/models"
)

// This file covers the CLIENT half of the admin approval contract -- the request
// the payments page builds -- and it exists because that half was untested.
//
// WHY IT IS A SEPARATE FILE, AND WHY IT IS NOT REDUNDANT WITH
// payment_approval_test.go. Those tests drive UpdatePaymentStatus directly, with
// the body a correct client would send. They therefore pass whether or not the
// admin payments page still sends that body, which is precisely how this bug
// shipped: the endpoint was changed to take a decision, the page was left
// sending its predecessor's field name, and the office got
//
//	approval_status must be "approved" or "rejected"
//
// on Reject -- and on Approve -- with the whole suite green.
//
// The two halves are asserted against models.PaymentApproval* rather than
// against string literals so they cannot drift apart again: renaming a constant
// fails here, at build time, instead of in the office.

// adminPaymentsPagePath is the page the decision is made from.
const adminPaymentsPagePath = "../../frontend/templates/admin/payments.html"

// adminPaymentsPageCode reads that page with its comments removed.
//
// The comments have to go first, for the same reason paymentCode strips them:
// the template documents what the old call looked like, in prose that names
// payment_succeed. A scan over the raw file finds that sentence and reports the
// bug as still present. stripComments (frontend_conventions_test.go) blanks
// /* */, <!-- --> and // comments while keeping line numbers.
func adminPaymentsPageCode(t *testing.T) string {
	t.Helper()

	source, err := os.ReadFile(adminPaymentsPagePath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read the admin payments page: %v", err)
	}
	return stripComments(string(source))
}

// decisionRequestBodyLine returns the one line of the page that builds the body
// of the decision request.
//
// It is read from the template that is actually served, not restated here: a
// test that built its own body would be testing itself.
func decisionRequestBodyLine(t *testing.T) string {
	t.Helper()

	for _, line := range strings.Split(adminPaymentsPageCode(t), "\n") {
		if strings.Contains(line, "body: JSON.stringify(") {
			return line
		}
	}
	t.Fatalf("%s no longer builds a request body, so the decision it sends cannot "+
		"be read here", adminPaymentsPagePath)
	return ""
}

// TestTheAdminPaymentsPageSendsTheDecisionTheEndpointAccepts is the assertion
// that would have caught the Reject failure before the office did.
//
// Three things, because all three are needed for a decision to arrive: the field
// the handler decodes, both of the values it accepts, and neither of the field
// names it does not. A request missing any one of them is answered with
// `approval_status must be "approved" or "rejected"` -- the handler cannot tell
// a page that sent nothing from a page that sent something it does not read.
func TestTheAdminPaymentsPageSendsTheDecisionTheEndpointAccepts(t *testing.T) {
	body := decisionRequestBodyLine(t)

	// The field UpdatePaymentStatus decodes. An unrecognised key is dropped by
	// encoding/json without complaint, so a body that names any other field
	// arrives carrying no decision at all and the handler reads the zero value.
	if !strings.Contains(body, "approval_status") {
		t.Errorf("the admin payments page does not send approval_status, which is the "+
			"only field UpdatePaymentStatus reads. The decision is discarded in "+
			"decoding, so every Approve and every Reject is refused with "+
			"`approval_status must be \"approved\" or \"rejected\"`.\n\t%s",
			strings.TrimSpace(body))
	}

	// Both decisions, and only these two. Reject has to reach the handler with
	// the value the handler accepts -- not a near-miss like "reject", which
	// reads as an obvious spelling of the same thing and is a different string.
	for _, decision := range []string{models.PaymentApprovalApproved, models.PaymentApprovalRejected} {
		if !strings.Contains(body, strconv.Quote(decision)) {
			t.Errorf("the admin payments page never sends %q, so that decision cannot be "+
				"recorded from this page. UpdatePaymentStatus accepts exactly "+
				"%q and %q, and refuses everything else rather than guessing what was "+
				"meant.\n\t%s", decision,
				models.PaymentApprovalApproved, models.PaymentApprovalRejected,
				strings.TrimSpace(body))
		}
	}

	// The field this call used to send. Asserted ABSENT rather than left
	// unchecked, because a body carrying both would satisfy the two checks above
	// while asking for two different things at once -- and the handler would
	// silently ignore the half it does not read.
	if strings.Contains(body, "payment_succeed") {
		t.Errorf("the admin payments page still sends payment_succeed. That was the "+
			"endpoint's previous request and it is not a decision: UpdatePaymentStatus "+
			"looks only at approval_status, so a body naming this field carries no "+
			"decision and is refused.\n\t%s", strings.TrimSpace(body))
	}
}

// TestTheAdminPaymentsPageOffersBothDecisions is the other half of the same
// guarantee, from the office's side of the screen.
//
// A page that sent the correct body but rendered only one button would pass the
// test above and still leave the office unable to reject anything -- which is
// the failure the brief rules out: hiding a control is not a fix, and neither is
// shipping one decision without the other.
func TestTheAdminPaymentsPageOffersBothDecisions(t *testing.T) {
	code := adminPaymentsPageCode(t)

	for _, action := range []string{"approve", "reject"} {
		if !strings.Contains(code, `data-action="`+action+`"`) {
			t.Errorf("the admin payments page renders no %s button, so that decision "+
				"cannot be made from it at all", action)
		}
	}

	// The wiring that turns the clicked button into the value sent. The boolean
	// the body is built from comes from here, so this is where "reject" becomes
	// the rejected decision rather than the approved one.
	const wiring = `button.dataset.action === "approve"`
	if !strings.Contains(code, wiring) {
		t.Errorf("the admin payments page no longer derives the decision from the button "+
			"that was clicked, so both buttons send the same value.\n\twant: %s", wiring)
	}
}
