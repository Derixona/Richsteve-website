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
// IT DELIBERATELY DOES NOT SET default-src, connect-src OR frame-src.
//
// The fetch directives that are set close the specific vectors this
// application is exposed to. The ones left unset are left unset because the
// Paystack inline checkout script -- loaded from js.paystack.co and driven from
// templates/student/payment.html -- opens its own frame and makes its own
// network calls from origins it does not document. A directive naming the wrong
// origin there does not degrade gracefully: it fails the checkout, which is how
// a student pays the school. Leaving those unrestricted costs nothing here,
// because the origin is already restricted to what this server serves.
//
// script-src is the directive that matters most and it IS set. Injected script
// is how an XSS in this application would actually be exploited, so it is
// narrowed to this origin plus Paystack's script host. Inline scripts still run
// ('unsafe-inline') because every template in this project carries its page
// logic inline -- which is precisely why the allow-list, not the inline rule,
// is what stops a third-party script from being pulled in.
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
const contentSecurityPolicy = "script-src 'self' 'unsafe-inline' https://js.paystack.co; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com data:; " +
	"img-src 'self' data: blob:; " +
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
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}
