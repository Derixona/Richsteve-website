package helpers

import (
	"encoding/base64"
	"os"
	"school-backend/config"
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
	// Deployed environments must not rely on the local-only DB_* fallback.
	for _, k := range []string{"DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "DB_SSLMODE"} {
		t.Setenv(k, "")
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
	}
}

// Runtime schema fallback no longer exists. This test is deliberately a static
// assertion: it fails if a future change reintroduces a startup DDL helper name
// or an environment switch that could re-enable it.
func TestNoRuntimeSchemaFallbackSwitchRemains(t *testing.T) {
	body, err := os.ReadFile("deployment_config.go")
	if err != nil {
		t.Fatalf("read deployment_config.go: %v", err)
	}
	for _, forbidden := range []string{"RuntimeSchemaFallbackEnabled", "DISABLE_RUNTIME_SCHEMA_FALLBACK"} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("startup DDL switch %q is present again", forbidden)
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
		{"db parts fallback", "DB_HOST", "db.example", "DB_*"},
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

func TestProductionValidNonSplitConfigurationPasses(t *testing.T) {
	for _, splitVal := range []string{"", "false"} {
		t.Run("PAYMENT_SPLIT_ENABLED="+splitVal, func(t *testing.T) {
			setValidProductionEnv(t)
			t.Setenv("PAYMENT_SPLIT_ENABLED", splitVal)
			t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "")
			if err := ValidateDeploymentConfiguration(nil); err != nil {
				t.Fatalf("valid non-split production config was rejected: %v", err)
			}
		})
	}
}

func TestProductionRefusesSplitEnabledWithMissingOrMalformedSubaccount(t *testing.T) {
	for _, sub := range []string{"", "BAD_CODE", "ACCT_"} {
		t.Run("subaccount="+sub, func(t *testing.T) {
			setValidProductionEnv(t)
			t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
			t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", sub)
			err := ValidateDeploymentConfiguration(nil)
			if err == nil {
				t.Fatal("expected production startup validation failure for invalid subaccount")
			}
			if !strings.Contains(err.Error(), "PAYSTACK_CHARGES_SUBACCOUNT") {
				t.Fatalf("expected PAYSTACK_CHARGES_SUBACCOUNT in error, got: %v", err)
			}
		})
	}
}

func TestProductionRefusesInconsistentSplitAndGlobalChargingConfig(t *testing.T) {
	setValidProductionEnv(t)
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_PROD_001")
	err := ValidateDeploymentConfiguration(nil)
	if err == nil {
		t.Fatal("expected startup failure when PAYMENT_SPLIT_ENABLED=true while ActivePaymentConfig.GlobalEnabled=false")
	}

	validActiveCfg := config.PaymentConfiguration{
		Version:          "prod-v1",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:        "portal_charge",
				Name:      "Portal Fee",
				Enabled:   true,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 200000,
			},
		},
	}

	if probs := validatePaymentSplitConfiguration(validActiveCfg, "true", "ACCT_PROD_001"); len(probs) != 0 {
		t.Fatalf("expected consistent enabled split config to pass, got %v", probs)
	}
	if probs := validatePaymentSplitConfiguration(validActiveCfg, "false", "ACCT_PROD_001"); len(probs) == 0 {
		t.Fatal("expected inconsistency error when GlobalEnabled=true and PAYMENT_SPLIT_ENABLED=false")
	}
	if probs := validatePaymentSplitConfiguration(config.GetPaymentConfig(), "maybe", ""); len(probs) == 0 {
		t.Fatal("expected error for non-boolean PAYMENT_SPLIT_ENABLED")
	}
}

func TestStagingSplitConfigurationValidation(t *testing.T) {
	setStaging := func(t *testing.T) {
		t.Helper()
		setValidProductionEnv(t)
		t.Setenv("APP_ENV", EnvStaging)
		t.Setenv("APP_BASE_URL", "https://richsteve-staging.onrender.com")
	}

	t.Run("valid non-split staging passes", func(t *testing.T) {
		setStaging(t)
		t.Setenv("PAYMENT_SPLIT_ENABLED", "false")
		t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "")
		if err := ValidateDeploymentConfiguration(nil); err != nil {
			t.Fatalf("valid non-split staging config rejected: %v", err)
		}
	})

	t.Run("staging rejects split without valid subaccount", func(t *testing.T) {
		for _, sub := range []string{"", "INVALID", "ACCT_"} {
			setStaging(t)
			t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
			t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", sub)
			err := ValidateDeploymentConfiguration(nil)
			if err == nil {
				t.Fatalf("expected staging validation failure for subaccount=%q", sub)
			}
			if !strings.Contains(err.Error(), "PAYSTACK_CHARGES_SUBACCOUNT") {
				t.Fatalf("expected PAYSTACK_CHARGES_SUBACCOUNT error, got: %v", err)
			}
		}
	})

	t.Run("staging rejects split when GlobalEnabled is false", func(t *testing.T) {
		setStaging(t)
		t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
		t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_STAGE_001")
		if err := ValidateDeploymentConfiguration(nil); err == nil {
			t.Fatal("expected staging failure when PAYMENT_SPLIT_ENABLED=true while GlobalEnabled=false")
		}
	})
}

func TestSplitEnabledRequiresUsableActiveChargeRule(t *testing.T) {
	baseCfg := config.PaymentConfiguration{
		Version:          "prod-v1",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
	}

	t.Run("rejects split with no rules under ZeroChargeRejectOnlinePayment", func(t *testing.T) {
		probs := validatePaymentSplitConfiguration(baseCfg, "true", "ACCT_PROD_001")
		if len(probs) == 0 || !strings.Contains(strings.Join(probs, "; "), "reject all online checkouts") {
			t.Fatalf("expected all-rejected split config error, got: %v", probs)
		}
	})

	t.Run("rejects split when all rules are disabled under ZeroChargeSchoolBearsFee", func(t *testing.T) {
		cfg := baseCfg
		cfg.ZeroChargePolicy = config.ZeroChargeSchoolBearsFee
		cfg.GlobalCharges = []config.AdditionalChargeRule{
			{
				ID:        "portal_charge",
				Name:      "Portal Fee",
				Enabled:   false,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 200000,
			},
		}
		probs := validatePaymentSplitConfiguration(cfg, "true", "ACCT_PROD_001")
		if len(probs) == 0 || !strings.Contains(strings.Join(probs, "; "), "usable charge rule") {
			t.Fatalf("expected usable-rule validation error, got: %v", probs)
		}
	})

	t.Run("rejects split when only disabled category has enabled rule", func(t *testing.T) {
		cfg := baseCfg
		cfg.CategoryPolicies = []config.CategoryPolicy{
			{
				FeeType: "Tuition",
				Enabled: false,
				SpecificCharges: []config.AdditionalChargeRule{
					{
						ID:        "cat_fee",
						Name:      "Cat Fee",
						Enabled:   true,
						Mode:      config.ChargeModeFixed,
						FixedKobo: 200000,
					},
				},
			},
		}
		if probs := validatePaymentSplitConfiguration(cfg, "true", "ACCT_PROD_001"); len(probs) == 0 {
			t.Fatal("expected error when only disabled category holds enabled rule")
		}
	})

	t.Run("accepts valid split with enabled category rule", func(t *testing.T) {
		cfg := baseCfg
		cfg.CategoryPolicies = []config.CategoryPolicy{
			{
				FeeType: "Tuition",
				Enabled: true,
				SpecificCharges: []config.AdditionalChargeRule{
					{
						ID:          "cat_pct",
						Name:        "Processing",
						Enabled:     true,
						Mode:        config.ChargeModePercentage,
						BasisPoints: 150,
					},
				},
			},
		}
		if probs := validatePaymentSplitConfiguration(cfg, "true", "ACCT_PROD_001"); len(probs) != 0 {
			t.Fatalf("expected valid category-rule split config to pass, got: %v", probs)
		}
	})
}
