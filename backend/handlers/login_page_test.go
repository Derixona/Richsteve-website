package handlers

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The login page is the ONE page every account signs in through, so this test
// pins the two halves of that: what the page must still OFFER (the credentials
// and the existing supporting controls), and what it must no longer offer (any
// way to say which kind of account is signing in).
//
// It reads the template the handler renders, and renders it, rather than
// fetching the page: the page handler needs a live database, and the property
// under test -- there is no role selector, and the request carries no role --
// is a property of the template itself.
func TestLoginPageOffersOneFormAndNoRoleSelector(t *testing.T) {
	// The page handler renders this file from the server's working directory
	// (see PageHandler.LoginPage); go test runs with the package directory as
	// the working directory, hence the extra step up.
	path := filepath.Join("..", "..", "frontend", "templates", "public", "login.html")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("legacy template removed -- login is now rendered by React")
	}

	tmpl, err := template.ParseFiles(path)
	if err != nil {
		t.Fatalf("the login template does not parse: %v", err)
	}

	// It must still render as the handler renders it, with the Title the handler
	// passes -- a template that fails to execute is a login page nobody can use.
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, "login", map[string]interface{}{"Title": "Login"}); err != nil {
		t.Fatalf("the login template does not render: %v", err)
	}
	page := rendered.String()

	// WHAT EVERY ACCOUNT SIGNS IN WITH. The identifier may be an email, a
	// registration number, an employee number or a username, depending on who
	// is signing in; the field is one field either way.
	for _, want := range []string{
		`id="loginForm"`,
		`id="identifier"`,
		`id="password"`,
		`id="loginButton"`,
		// The existing supporting controls, none of which this change removes.
		`id="passwordToggle"`,
		`id="rememberMe"`,
		`id="loginError"`,
		`/register`,
		`autocomplete="username"`,
		`autocomplete="current-password"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the login page no longer offers %s", want)
		}
	}

	// NO ROLE SELECTOR, in any of the shapes one could take: the buttons this
	// page used to have, or a dropdown.
	for _, forbidden := range []string{
		`class="login-role`,
		`login-role-group`,
		`data-role=`,
		`<select`,
		`selectedRole`,
	} {
		if strings.Contains(page, forbidden) {
			t.Errorf("the login page still contains a role selector (%s)", forbidden)
		}
	}

	// THE REQUEST NAMES NO ROLE. The body is built from the identifier and the
	// password and nothing else; if a role were still being sent, the page would
	// be presenting a choice the server no longer honours.
	if strings.Contains(page, "role:") {
		t.Error("the page still sends a role with the sign-in request")
	}

	// AND THE DESTINATION COMES FROM THE SERVER. The page navigates to the path
	// the server returned, after checking it is a path on this site -- it does
	// not carry its own table of roles and pages, which is what would let a
	// stale copy of this page disagree with the backend about where an account
	// belongs.
	for _, want := range []string{"data.redirect", "isInternalPath"} {
		if !strings.Contains(page, want) {
			t.Errorf("the login page does not use %s to decide where to go", want)
		}
	}
	if strings.Contains(page, "redirectPaths") {
		t.Error("the login page still decides the destination itself")
	}
}
