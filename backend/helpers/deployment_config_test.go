package helpers

import (
	"encoding/base64"
	"strings"
	"testing"
)

const syntheticJWTSecret = "0123456789abcdef0123456789abcdef0123456789abcdef"

func setValidProductionEnv(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"APP_ENV":                 EnvProduction,
		"APP_DEBUG":               "false",
		"APP_BASE_URL":            "https://richsteveschool.com.ng",
		"JWT_SECRET":              syntheticJWTSecret,
		"DATABASE_URL":            "postgres://u:p@db.example/x?sslmode=require",
		"ADMIN_ID":                "admin",
		"ADMIN_PASSWORD_HASH":     "",
		"ADMIN_PASSWORD_HASH_B64": base64.StdEncoding.EncodeToString([]byte("$2a$12$abcdefghijklmnopqrstuv")),
		"MAIL_PROVIDER":           "brevo",
		"BREVO_API_KEY":           "brevo-secret",
		"MAIL_FROM":               "noreply@richsteveschool.com.ng",
		"PAYSTACK_SECRET_KEY":     "sk_test_x",
		"PAYSTACK_PUBLIC_KEY":     "pk_test_x",
	} {
		t.Setenv(k, v)
	}
}

func TestValidConfigurationPasses(t *testing.T) {
	setValidProductionEnv(t)
	if err := ValidateDeploymentConfiguration(nil); err != nil {
		t.Fatalf("a complete configuration was refused: %v", err)
	}
}

func TestMissingOrInvalidAppEnvFailsClosed(t *testing.T) {
	for _, value := range []string{"", "prod", "PRODUCTON", "live"} {
		t.Setenv("APP_ENV", value)
		if err := ValidateDeploymentConfiguration(nil); err == nil {
			t.Errorf("APP_ENV=%q was accepted", value)
		}
		if RuntimeSchemaFallbackEnabled() {
			t.Errorf("APP_ENV=%q enabled runtime DDL", value)
		}
	}
}

// The heart of RSA-007: DDL needs an explicit local environment, not merely the
// absence of "production".
func TestRuntimeSchemaFallbackRequiresAnExplicitLocalEnvironment(t *testing.T) {
	cases := []struct {
		env, disable string
		want         bool
	}{
		{"", "", false},
		{EnvProduction, "", false},
		{EnvStaging, "", false},
		{"typo", "", false},
		{EnvDevelopment, "", true},
		{EnvTest, "", true},
		{EnvDevelopment, "true", false},
	}
	for _, c := range cases {
		t.Setenv("APP_ENV", c.env)
		t.Setenv("DISABLE_RUNTIME_SCHEMA_FALLBACK", c.disable)
		if got := RuntimeSchemaFallbackEnabled(); got != c.want {
			t.Errorf("APP_ENV=%q disable=%q: got %v, want %v", c.env, c.disable, got, c.want)
		}
	}
}

func TestLocalEnvironmentsAreNotValidated(t *testing.T) {
	t.Setenv("APP_ENV", EnvDevelopment)
	t.Setenv("JWT_SECRET", "")
	if err := ValidateDeploymentConfiguration(nil); err != nil {
		t.Fatalf("development refused: %v", err)
	}
}

func TestProductionRefusesUnsafeSettings(t *testing.T) {
	cases := []struct{ name, key, value, want string }{
		{"debug on", "APP_DEBUG", "true", "APP_DEBUG"},
		{"short jwt", "JWT_SECRET", "twenty-characters-xx", "JWT_SECRET"},
		{"no database", "DATABASE_URL", "", "DATABASE_URL"},
		{"no base url", "APP_BASE_URL", "", "APP_BASE_URL"},
		{"http base url", "APP_BASE_URL", "http://richsteveschool.com.ng", "https"},
		{"onrender base url", "APP_BASE_URL", "https://richsteve-school.onrender.com", "onrender"},
		{"localhost base url", "APP_BASE_URL", "https://localhost:3000", "this machine"},
		{"path on base url", "APP_BASE_URL", "https://richsteveschool.com.ng/app", "origin"},
		{"no admin", "ADMIN_ID", "", "ADMIN_ID"},
		{"no hash", "ADMIN_PASSWORD_HASH_B64", "", "ADMIN_PASSWORD_HASH"},
		{"bad hash", "ADMIN_PASSWORD_HASH_B64", "bm90LWEtaGFzaA==", "bcrypt"},
		{"no brevo key", "BREVO_API_KEY", "", "BREVO_API_KEY"},
		{"no sender", "MAIL_FROM", "", "MAIL_FROM"},
		{"bad provider", "MAIL_PROVIDER", "bravo", "MAIL_PROVIDER"},
		{"no paystack", "PAYSTACK_SECRET_KEY", "", "PAYSTACK"},
		{"mixed paystack", "PAYSTACK_SECRET_KEY", "sk_live_x", "different modes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setValidProductionEnv(t)
			t.Setenv(c.key, c.value)
			err := ValidateDeploymentConfiguration(nil)
			if err == nil {
				t.Fatalf("%s=%q was accepted", c.key, c.value)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error does not mention %q: %v", c.want, err)
			}
		})
	}
}

func TestStagingMayUseTheRenderHost(t *testing.T) {
	setValidProductionEnv(t)
	t.Setenv("APP_ENV", EnvStaging)
	t.Setenv("APP_BASE_URL", "https://richsteve-staging.onrender.com")
	if err := ValidateDeploymentConfiguration(nil); err != nil {
		t.Fatalf("staging refused its own host: %v", err)
	}
}

func TestConfigurationErrorsNeverContainValues(t *testing.T) {
	setValidProductionEnv(t)
	t.Setenv("MAIL_PROVIDER", "")
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("JWT_SECRET", "short-secret-value")
	err := ValidateDeploymentConfiguration([]string{"SOME_MISSING_NAME"})
	if err == nil {
		t.Fatal("expected a refusal")
	}
	if !strings.Contains(err.Error(), "SOME_MISSING_NAME") {
		t.Fatalf("missing storage variables are not reported: %v", err)
	}
	for _, secret := range []string{"short-secret-value", "sk_test_x"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error exposes a configured value: %v", err)
		}
	}
}

func TestPublicBaseURL(t *testing.T) {
	t.Setenv("PORT", "4000")
	t.Setenv("APP_BASE_URL", "https://richsteveschool.com.ng/")
	t.Setenv("APP_ENV", EnvProduction)
	if got := PublicBaseURL(); got != "https://richsteveschool.com.ng" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("APP_BASE_URL", "")
	if got := PublicBaseURL(); got != "" {
		t.Fatalf("a deployed environment fell back to %q", got)
	}
	t.Setenv("APP_ENV", EnvDevelopment)
	if got := PublicBaseURL(); got != "http://localhost:4000" {
		t.Fatalf("got %q", got)
	}
}

// TestPaymentChargePercentValidation pins the configuration contract for the
// school payment charge: unset/empty is fine (no charge), a number in
// [0, 100] is fine, and anything else -- a typo like "2,5", a negative value,
// or a percentage over 100 -- refuses startup in a deployed environment
// rather than silently charging families a wrong amount.
func TestPaymentChargePercentValidation(t *testing.T) {
	cases := []struct {
		value string
		valid bool
	}{
		{"", true},
		{"0", true},
		{"2.5", true},
		{"100", true},
		{"2,5", false},
		{"-1", false},
		{"101", false},
		{"abc", false},
	}
	for _, tc := range cases {
		t.Run("PAYMENT_CHARGE_PERCENT="+tc.value, func(t *testing.T) {
			t.Setenv("PAYMENT_CHARGE_PERCENT", tc.value)
			err := validatePaymentChargePercent()
			if tc.valid && err != nil {
				t.Errorf("value %q rejected: %v", tc.value, err)
			}
			if !tc.valid && err == nil {
				t.Errorf("value %q accepted, want refusal", tc.value)
			}
			if tc.valid && tc.value != "" {
				// The parser the payment handler uses must agree.
				want := 0.0
				switch tc.value {
				case "2.5":
					want = 2.5
				case "100":
					want = 100
				}
				if got := PaymentChargePercentValue(); got != want {
					t.Errorf("PaymentChargePercentValue() = %v, want %v", got, want)
				}
			}
		})
	}
}
