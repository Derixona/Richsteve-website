package handlers

import (
	"html"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPublicParentCallsToActionMatchTheirDestination(t *testing.T) {
	signupLink := regexp.MustCompile(`(?s)<a\b[^>]*\bhref="/(?:apply|register)/?"[^>]*>(.*?)</a\s*>`)
	tags := regexp.MustCompile(`<[^>]*>`)
	for path := range publicPages {
		t.Run(path, func(t *testing.T) {
			for _, open := range []bool{false, true} {
				w := httptest.NewRecorder()
				if !renderPublicPage(w, httptest.NewRequest("GET", path, nil), map[string]interface{}{"RegistrationOpen": open}) || w.Code != 200 {
					t.Fatalf("public route failed: %d", w.Code)
				}
				body := w.Body.String()
				for _, old := range []string{"Student Login", "Students and parents can access", "Apply for Admission", "Apply for Primary School", "Apply for Early Years", "Apply for Junior Secondary", "Apply for Senior Secondary", "Apply Now", "begin your child’s", "managed through our secure online registration portal"} {
					if strings.Contains(body, old) {
						t.Errorf("retired public message remains: %q", old)
					}
				}
				links := signupLink.FindAllStringSubmatch(body, -1)
				if len(links) == 0 {
					t.Fatal("parent signup link missing from public navigation")
				}
				for _, link := range links {
					label := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(link[1], ""))), " ")
					if label != "Create Parent Account" {
						t.Errorf("signup link label is misleading: %q", label)
					}
				}
				if !regexp.MustCompile(`href="/login">Portal Login</a\s*>`).MatchString(body) || !regexp.MustCompile(`href="/admissions">Admissions</a\s*>`).MatchString(body) {
					t.Fatal("shared staff/parent login or admissions information link removed")
				}
				if dir := os.Getenv("PUBLIC_COPY_PREVIEW_DIR"); dir != "" && !open {
					file := strings.Trim(path, "/")
					if file == "" {
						file = "home"
					}
					file = strings.ReplaceAll(file, "/", "-") + ".html"
					if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestPublicParentCopyExplainsAccountAndEnrolmentSeparately(t *testing.T) {
	for path, wants := range map[string][]string{
		"/":           {"Parent Login", "their linked children’s", "fee-clearance rules", "school office verifies and links children", "contact the school office about enrolment", `src="/static/assets/img/proprietor.jpg"`},
		"/academics":  {"Contact the school office about enrolment", "does not enrol a child", "links children separately", "Read Admissions Guidelines"},
		"/admissions": {"Enrolment and Parent Portal Guide", "You can sign in immediately", "Creating an account does not give access to a child", "Students do not receive login accounts", "No student passport or document upload is required", "independently of the school enrolment window"},
	} {
		w := httptest.NewRecorder()
		renderPublicPage(w, httptest.NewRequest("GET", path, nil), nil)
		for _, want := range wants {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s missing %q", path, want)
			}
		}
	}
}

func TestPublicParentSignupAndSharedLoginKeepTheirForms(t *testing.T) {
	for _, path := range []string{"/apply", "/register"} {
		for _, open := range []bool{false, true} {
			w := httptest.NewRecorder()
			renderPublicPage(w, httptest.NewRequest("GET", path, nil), map[string]interface{}{"RegistrationOpen": open})
			body := w.Body.String()
			for _, want := range []string{`<title>Create Parent Account`, "Stay Connected", `id="parent-signup" method="post" action="/register"`, `name="full_name"`, `name="phone_number"`, `name="email"`, `name="password"`, `name="confirm_password"`, "You can sign in with your phone number immediately", "Only the school office can link children", ">Create Parent Account</button>"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s missing preserved signup behaviour %q", path, want)
				}
			}
			for _, forbidden := range []string{`type="file"`, `name="class"`, `name="student_id"`, `name="reg_number"`} {
				if strings.Contains(body, forbidden) {
					t.Errorf("student application field added: %s", forbidden)
				}
			}
		}
	}
	w := httptest.NewRecorder()
	renderPublicPage(w, httptest.NewRequest("GET", "/login", nil), nil)
	for _, want := range []string{`method="post" action="/login"`, `name="identifier"`, `name="password"`, "Phone number, email or staff ID", `href="/register"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("shared login changed: missing %s", want)
		}
	}
}
