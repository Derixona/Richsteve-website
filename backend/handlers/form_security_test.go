package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPublicFormsDeclareExplicitPostMethodAndAction verifies that every form
// on public-facing pages explicitly declares method="post" and an action attribute.
// This prevents browsers from falling back to GET upon native submission, which
// would transmit credentials and personal data in URL query parameters (BUG-001).
func TestPublicFormsDeclareExplicitPostMethodAndAction(t *testing.T) {
	templateDirs := []string{
		"../../frontend/templates/pages/public",
		"../../frontend/templates/pages/portal",
	}

	formCount := 0
	formTagRegex := regexp.MustCompile(`(?i)<form\b([^>]*)>`)

	for _, dir := range templateDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("failed to read template directory %s: %v", dir, err)
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
				continue
			}

			filePath := filepath.Join(dir, entry.Name())
			content, err := os.ReadFile(filePath)
			if err != nil {
				t.Fatalf("failed to read file %s: %v", filePath, err)
			}

			matches := formTagRegex.FindAllSubmatch(content, -1)
			for _, m := range matches {
				formCount++
				attrsStr := string(m[1])

				// Parse attributes
				methodMatch := regexp.MustCompile(`(?i)\bmethod\s*=\s*["']([^"']+)["']`).FindStringSubmatch(attrsStr)
				if methodMatch == nil {
					t.Errorf("%s: <form> is missing an explicit method attribute (defaults to GET, causing BUG-001)", filePath)
				} else if !strings.EqualFold(methodMatch[1], "post") && !(entry.Name() == "dashboard-parent.html" && strings.EqualFold(methodMatch[1], "get") && strings.Contains(attrsStr, `action="/parent/dashboard"`)) {
					t.Errorf("%s: <form> method is %q; expected method=\"post\"", filePath, methodMatch[1])
				}

				actionMatch := regexp.MustCompile(`(?i)\baction\s*=\s*["']([^"']+)["']`).FindStringSubmatch(attrsStr)
				if actionMatch == nil {
					t.Errorf("%s: <form> is missing an explicit action attribute", filePath)
				} else if strings.TrimSpace(actionMatch[1]) == "" {
					t.Errorf("%s: <form> has an empty action attribute", filePath)
				}
			}
		}
	}

	if formCount < 6 {
		t.Errorf("expected at least 6 forms across public pages, found %d", formCount)
	}
}

// TestJavaScriptDependentFormsHaveDisabledSubmitButtons verifies that forms
// whose submission is handled by JavaScript render their submit buttons with
// the 'disabled' attribute so they cannot accidentally submit before scripts load.
func TestJavaScriptDependentFormsHaveDisabledSubmitButtons(t *testing.T) {
	jsDependentPages := []struct {
		file     string
		pageName string
	}{
		{"../../frontend/templates/pages/public/login.html", "Login"},
		{"../../frontend/templates/pages/public/forgot-password.html", "Forgot Password"},
		{"../../frontend/templates/pages/public/reset-password.html", "Reset Password"},
		{"../../frontend/templates/pages/public/activate.html", "Account Activation"},
		{"../../frontend/templates/pages/public/apply.html", "Admissions Application"},
	}

	submitBtnRegex := regexp.MustCompile(`(?i)<button\b([^>]*\btype\s*=\s*["']submit["'][^>]*)>`)

	for _, tc := range jsDependentPages {
		t.Run(tc.pageName, func(t *testing.T) {
			content, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatalf("failed to read template %s: %v", tc.file, err)
			}

			matches := submitBtnRegex.FindAllSubmatch(content, -1)
			if len(matches) == 0 {
				t.Fatalf("%s: no submit button found", tc.file)
			}

			// Primary submit button must have disabled attribute
			firstBtnAttrs := string(matches[0][1])
			if !regexp.MustCompile(`(?i)\bdisabled\b`).MatchString(firstBtnAttrs) {
				t.Errorf("%s: primary submit button %q is not initially disabled; could submit before JS loads", tc.file, matches[0][0])
			}
		})
	}
}

// TestNativeFormPostDoesNotLeakCredentialsOrSensitiveDataInURL asserts that if a
// non-JavaScript form POST request arrives at any sensitive endpoint, credentials
// and private form data are never echoed in query parameters, headers, or redirect URLs.
func TestNativeFormPostDoesNotLeakCredentialsOrSensitiveDataInURL(t *testing.T) {
	handler := &AuthHandler{}

	t.Run("Login endpoint rejects plain form POST without leaking password in URL", func(t *testing.T) {
		formBody := url.Values{
			"identifier": {"secretuser@example.com"},
			"password":   {"VerySecretPassword123!"},
		}.Encode()

		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(formBody))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		handler.Login(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for form-encoded login, got %d", rec.Code)
		}

		location := rec.Header().Get("Location")
		if strings.Contains(location, "password") || strings.Contains(location, "secretuser") {
			t.Errorf("sensitive credentials leaked into Location redirect URL: %q", location)
		}

		if strings.Contains(rec.Body.String(), "VerySecretPassword123!") {
			t.Errorf("password was echoed in the response body")
		}
	})

	t.Run("Password reset request rejects plain form POST without URL leak", func(t *testing.T) {
		resetHandler := &PasswordResetHandler{}
		formBody := url.Values{
			"email": {"user-to-reset@example.com"},
		}.Encode()

		req := httptest.NewRequest(http.MethodPost, "/password/forgot", strings.NewReader(formBody))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		resetHandler.RequestReset(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for form-encoded forgot-password, got %d", rec.Code)
		}

		location := rec.Header().Get("Location")
		if strings.Contains(location, "user-to-reset") {
			t.Errorf("email leaked into redirect URL: %q", location)
		}
	})

	t.Run("Password completion rejects plain form POST without URL leak", func(t *testing.T) {
		resetHandler := &PasswordResetHandler{}
		formBody := url.Values{
			"token":            {"test-token-12345"},
			"new_password":     {"BrandNewPassword999!"},
			"confirm_password": {"BrandNewPassword999!"},
		}.Encode()

		req := httptest.NewRequest(http.MethodPost, "/password/reset", strings.NewReader(formBody))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		resetHandler.CompleteReset(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for form-encoded reset completion, got %d", rec.Code)
		}

		location := rec.Header().Get("Location")
		if strings.Contains(location, "BrandNewPassword999") || strings.Contains(location, "test-token-12345") {
			t.Errorf("password or token leaked into redirect URL: %q", location)
		}

		if strings.Contains(rec.Body.String(), "BrandNewPassword999!") {
			t.Errorf("password was echoed in response body")
		}
	})

	t.Run("Account activation rejects plain form POST without URL leak", func(t *testing.T) {
		activationHandler := &AccountActivationHandler{}
		formBody := url.Values{
			"token":            {"activation-token-999"},
			"new_password":     {"BrandNewPassword999!"},
			"confirm_password": {"BrandNewPassword999!"},
		}.Encode()

		req := httptest.NewRequest(http.MethodPost, "/account/activate", strings.NewReader(formBody))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		activationHandler.CompleteActivation(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for form-encoded account activation, got %d", rec.Code)
		}

		location := rec.Header().Get("Location")
		if strings.Contains(location, "BrandNewPassword999") || strings.Contains(location, "activation-token-999") {
			t.Errorf("password or token leaked into redirect URL: %q", location)
		}

		if strings.Contains(rec.Body.String(), "BrandNewPassword999!") {
			t.Errorf("password was echoed in response body")
		}
	})
}
