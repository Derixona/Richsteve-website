package middleware

import (
	"net/http"
	"strings"
)

// SecurityHeaders sets the response headers a browser needs in order to apply
// the protections this application assumes are in place.
//
// WHY THIS EXISTS. The server previously sent no security headers at all. That
// is not a neutral default: a browser with no Content-Security-Policy will
// happily execute an injected <script>, a browser with no frame protection will
// render this site inside an attacker's page, and a browser with no nosniff may
// treat a file the server calls text/plain as HTML or JavaScript. Every one of
// those turns a smaller bug -- an unescaped field, a user-uploaded file served
// from the same origin -- into a live one.
//
// It is registered on the ROOT router so that it covers the static file
// handlers as well as every page and API route. Static responses need these
// headers more than the pages do: an uploaded avatar is the one response body
// on this server whose bytes an unprivileged user chooses.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()

		// Stops a browser from second-guessing the Content-Type this server
		// sent. Without it, a file served as text/plain whose bytes look like
		// HTML can be sniffed and rendered as HTML in this origin.
		header.Set("X-Content-Type-Options", "nosniff")

		// Sends the full URL only to same-origin destinations. Cross-origin
		// requests get the bare origin, so a path or query string -- which is
		// where a payment reference or a student id can appear -- does not
		// leak to whatever third party a page links to.
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")

		// Retained alongside the CSP's frame-ancestors below because older
		// browsers honour this one and ignore that.
		header.Set("X-Frame-Options", "DENY")

		header.Set("Content-Security-Policy", contentSecurityPolicy)

		// HSTS is set only when the request actually arrived over TLS.
		//
		// Setting it unconditionally would be actively harmful on a local
		// development server on plain HTTP: the browser would then refuse the
		// http:// origin for a year. Behind a TLS-terminating proxy -- which is
		// how this is deployed -- the hop from the proxy to this process is
		// plain HTTP, so r.TLS is nil and the header the proxy sets is the
		// signal to trust. That header is only consulted to decide whether to
		// send HSTS; nothing else on the request path trusts it.
		if requestIsHTTPS(r) {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy is the policy sent with every response.
//
// WHAT IS UNSET, AND WHY IT IS NO LONGER SIMPLY "NOTHING NEEDS IT".
//
// This policy sets no default-src. It now DOES set connect-src and frame-src,
// which it previously did not, and the direction of that change is worth being
// precise about because it reads like the opposite of what it is.
//
// An unset fetch directive is not a restriction. It falls back to default-src,
// which is also unset, so before Popup V2 this policy permitted XHR, fetch,
// frames and websockets to ANY origin whatsoever. Naming 'self' and Paystack's
// hosts in connect-src and frame-src is strictly narrower than that. The
// historical note that used to stand here -- that the payment page ran Paystack's
// inline checkout, so a default-src would have broken the one page a student pays
// through -- was true of the V1 script, and the V2 script's own configuration is
// now known rather than assumed. See the Paystack section below.
//
// default-src stays unset all the same. Setting it would silently apply to every
// directive not listed here, and this fix is not the place to widen that blast
// radius: the directives that matter are named individually instead.
//
// script-src is the directive that matters most and it IS set. Injected script
// is how an XSS in this application would actually be exploited, so it is
// narrowed to this origin plus the one third-party script the payment page loads
// by name. Inline script no longer runs at all, apart from the one below identified by
// its hash, because the React shell replaced the templates. Historically, every template in
// this project carries its page logic inline -- which is precisely why the
// allow-list, not the inline rule, is what stops a third-party script from being
// pulled in.
//
// style-src, font-src and img-src name exactly what the templates and CSS
// actually load: local assets, Google Fonts (included via @import in
// page.css), inline styles, data: images, and blob: URLs -- the last because
// the registration form previews a chosen photo through URL.createObjectURL.
//
// object-src 'none' and base-uri 'self' close two classic escapes: a plugin
// embed, and a <base> tag that silently re-points every relative URL on the
// page. form-action 'self' keeps an injected form from posting what it has
// scraped to another host. frame-ancestors 'none' is clickjacking protection,
// so this site cannot be framed and used to trick a signed-in admin into
// clicking something.
//
// THE PAYSTACK ENTRIES are what Paystack Popup V2 needs and no more.
//
// They were not guessed at. The script the payment page loads
// (https://js.paystack.co/v2/inline.js) was fetched and read, and its production
// configuration block names three hosts it uses: checkoutUrl is
// https://checkout.paystack.com/, paymentBaseUrl is https://standard.paystack.co/,
// and paystackApiUrl is https://api.paystack.co/. Those three, plus the script's
// own origin, are the whole of what the integration can reach.
//
//   - script-src https://js.paystack.co -- the popup script itself
//     (/v2/inline.js). Without it the script is blocked, PaystackPop is
//     undefined, and Pay Now falls back to the hosted checkout.
//   - frame-src https://checkout.paystack.com -- the popup renders the checkout
//     in an iframe on that host, which is checkoutUrl above. frame-src is listed
//     explicitly rather than left to fall back, so the iframe is confined to
//     Paystack's declared origins (plus the public Google Maps embed) rather
//     than to anywhere a missing directive would allow.
//   - connect-src 'self' https://api.paystack.co -- paystackApiUrl above, which
//     the script reaches from this page. 'self' is included because every other
//     fetch on this site is same-origin and must keep working.
//
// WHAT IS DELIBERATELY NOT ALLOWED. The same config block is the source of the
// entries left out, so these are omissions rather than oversights:
//
//   - pay.google.com and applepay.cdn-apple.com are scripts the popup loads
//     only when a student chooses Google Pay or Apple Pay, and
//     standard.paystack.co is where those two flows POST (googlepay/charge,
//     applepay/charge). Card payment -- what this school actually takes -- needs
//     none of them. A student who picked a wallet the school has not enabled
//     would see that option fail inside the popup and can still pay by card.
//     Enabling either wallet is the point at which these three hosts are added
//     here, together, as a deliberate decision.
//   - pusherUrl and pusherKey sit in that config block too, and are the entries
//     most likely to be copied in by mistake. They are dead: nothing in the
//     script ever reads either one (only checkoutUrl, paymentBaseUrl and
//     paystackApiUrl are dereferenced). No Pusher host is needed, and adding one
//     would be a standing permission for a channel nothing uses.
//
// None of this widens what the SECRET key can reach: the secret is never sent
// to the browser, and adding a host to script-src does not hand it over. There
// is still no 'unsafe-eval' and no wildcard.
// themeScriptHash allows the one inline script the shell has: the few lines in
// frontend/templates/layouts/base.html that set the theme before first paint, to avoid a flash of
// the wrong colours. Nothing else inline can run, so injected markup cannot execute.
// TestThemeScriptHashMatchesTheShell fails if that script changes without this.
const themeScriptHash = "sha256-1G67+QLKhu1OV77rECSvb7g7h8MSOiwks/MQaA//ah4="

const contentSecurityPolicy = "script-src 'self' '" + themeScriptHash + "' https://js.paystack.co; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com data:; " +
	"img-src 'self' data: blob:; " +
	"connect-src 'self' https://api.paystack.co; " +
	// Google Maps is used only by the public campus-location iframe.
	"frame-src https://checkout.paystack.com https://js.paystack.co https://www.google.com; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// requestIsHTTPS reports whether the request reached this process over TLS,
// either directly or through a proxy that terminated it.
func requestIsHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(forwardedProto(r), "https")
}
