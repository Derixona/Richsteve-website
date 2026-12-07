package helpers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strings"

	"school-backend/config"
)

// The deployment environments the application understands. APP_ENV is a closed
// set on purpose: a typo must not be able to select a weaker behaviour.
const (
	EnvProduction  = "production"
	EnvStaging     = "staging"
	EnvDevelopment = "development"
	EnvTest        = "test"
)

// productionMinJWTSecret is the JWT_SECRET length a deployed environment must
// meet (audit RSA-024). Below this the secret is not the 256 bits HS256 expects.
const productionMinJWTSecret = 32

// AppEnv returns the normalised APP_ENV, which may be empty or unrecognised.
func AppEnv() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
}

// IsLocalEnvironment reports whether APP_ENV EXPLICITLY names a non-deployed
// environment. Missing or unrecognised values are not local: everything gated on
// this function fails towards the stricter, deployed behaviour.
func IsLocalEnvironment() bool {
	switch AppEnv() {
	case EnvDevelopment, EnvTest:
		return true
	}
	return false
}

// Runtime schema fallback has been removed entirely (Checkpoint 4 C1). Schema
// creation belongs exclusively to the separately authorized -migrate command;
// there is no environment value that re-enables DDL during server startup.

func deploymentDBPartsConfigured() bool {
	for _, name := range []string{"DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "DB_SSLMODE"} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			return true
		}
	}
	return false
}

// ValidateDeploymentConfiguration reports every configuration problem that would
// make this process unsafe to serve traffic, all at once so an operator fixes
// them in one pass. Messages name variables, never values.
//
// It is called at startup, before any database connection is opened. In a
// deployed environment a failure stops the boot, and Render then keeps the
// previous instance serving -- which is the safe outcome for every problem here.
// cloudinaryMissing comes from the services package, the one component allowed to
// name the Cloudinary secret.
func ValidateDeploymentConfiguration(cloudinaryMissing []string) error {
	env := AppEnv()
	switch env {
	case EnvDevelopment, EnvTest:
		return nil
	case EnvProduction, EnvStaging:
	case "":
		return errors.New("APP_ENV is not set: set APP_ENV=production on a deployed service, or APP_ENV=development on a local machine")
	default:
		return fmt.Errorf("APP_ENV has an unrecognised value: use %s, %s, %s or %s", EnvProduction, EnvStaging, EnvDevelopment, EnvTest)
	}

	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if strings.TrimSpace(os.Getenv("APP_DEBUG")) == "true" {
		add("APP_DEBUG must not be true: it removes the Secure flag from session cookies and shows raw errors to users")
	}
	if len(strings.TrimSpace(os.Getenv("JWT_SECRET"))) < productionMinJWTSecret {
		add("JWT_SECRET must be at least %d characters (generate one with: openssl rand -hex 32)", productionMinJWTSecret)
	}
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) == "" {
		add("DATABASE_URL is not set")
	}
	if deploymentDBPartsConfigured() {
		add("DB_* variables must not be used in a deployed environment: set DATABASE_URL and unset DB_USER, DB_PASSWORD, DB_HOST, DB_PORT, DB_NAME and DB_SSLMODE")
	}

	// Uploads: without all three Cloudinary variables the service cannot keep a
	// file past its next restart (audit RSA-004).
	if len(cloudinaryMissing) > 0 {
		add("durable upload storage is not configured: %s not set", strings.Join(cloudinaryMissing, ", "))
	}

	// Canonical origin: Paystack callbacks and password-reset links are built
	// from this, and the session cookie is host-only (audit RSA-010).
	if err := validateBaseURL(env, os.Getenv("APP_BASE_URL")); err != nil {
		add("%v", err)
	}

	// Sign-in: without these no administrator can ever log in.
	if strings.TrimSpace(os.Getenv("ADMIN_ID")) == "" {
		add("ADMIN_ID is not set")
	}
	if err := validateAdminHash(); err != nil {
		add("%v", err)
	}

	// Mail: approval, password reset and receipts all depend on it.
	if err := validateMailConfiguration(); err != nil {
		add("%v", err)
	}

	// Payments: a matching pair, because mixed test/live keys fail at checkout.
	secret := strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	public := strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY"))
	if secret == "" || public == "" {
		add("PAYSTACK_SECRET_KEY and PAYSTACK_PUBLIC_KEY must both be set")
	} else if strings.HasPrefix(secret, "sk_test_") != strings.HasPrefix(public, "pk_test_") {
		add("PAYSTACK_SECRET_KEY and PAYSTACK_PUBLIC_KEY are from different modes (one test, one live)")
	}

	for _, msg := range validatePaymentSplitConfiguration(
		config.GetPaymentConfig(),
		os.Getenv("PAYMENT_SPLIT_ENABLED"),
		os.Getenv("PAYSTACK_CHARGES_SUBACCOUNT"),
	) {
		add("%s", msg)
	}

	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("refusing to start (APP_ENV=%s):\n  - %s", env, strings.Join(problems, "\n  - "))
}

// validatePaymentSplitConfiguration checks payment rule validity and split-settlement
// environment consistency for deployed (production/staging) startups while keeping
// non-split configurations (GlobalEnabled=false, PAYMENT_SPLIT_ENABLED!=true) valid.
func validatePaymentSplitConfiguration(cfg config.PaymentConfiguration, splitRaw, subaccount string) []string {
	var problems []string
	if err := config.ValidateConfiguration(cfg); err != nil {
		problems = append(problems, fmt.Sprintf("payment configuration is invalid: %v", err))
	}

	splitNorm := strings.ToLower(strings.TrimSpace(splitRaw))
	switch splitNorm {
	case "", "true", "false":
	default:
		problems = append(problems, "PAYMENT_SPLIT_ENABLED must be \"true\" or \"false\" when set")
	}

	splitEnabled := splitNorm == "true"
	sub := strings.TrimSpace(subaccount)

	if splitEnabled {
		if !strings.HasPrefix(sub, "ACCT_") || len(sub) <= len("ACCT_") {
			problems = append(problems, "PAYSTACK_CHARGES_SUBACCOUNT must be set to a valid Paystack subaccount code starting with ACCT_ when PAYMENT_SPLIT_ENABLED=true")
		}
		if !cfg.GlobalEnabled {
			problems = append(problems, "PAYMENT_SPLIT_ENABLED=true is inconsistent with disabled global payment charging (GlobalEnabled=false)")
		}
		if !hasActiveUsableChargeRule(cfg) {
			if cfg.ZeroChargePolicy == config.ZeroChargeRejectOnlinePayment {
				problems = append(problems, "PAYMENT_SPLIT_ENABLED=true with ZeroChargeRejectOnlinePayment and no active charge rules would reject all online checkouts")
			} else {
				problems = append(problems, "PAYMENT_SPLIT_ENABLED=true requires at least one enabled usable charge rule")
			}
		}
	} else if cfg.GlobalEnabled {
		problems = append(problems, "PAYMENT_SPLIT_ENABLED must be \"true\" when global payment charging is enabled")
	}

	return problems
}

func hasActiveUsableChargeRule(cfg config.PaymentConfiguration) bool {
	for _, r := range cfg.GlobalCharges {
		if r.Enabled && ruleCanProducePositiveCharge(r) {
			return true
		}
	}
	for _, cat := range cfg.CategoryPolicies {
		if !cat.Enabled {
			continue
		}
		for _, r := range cat.SpecificCharges {
			if r.Enabled && ruleCanProducePositiveCharge(r) {
				return true
			}
		}
	}
	return false
}

func ruleCanProducePositiveCharge(r config.AdditionalChargeRule) bool {
	switch r.Mode {
	case config.ChargeModeFixed:
		return r.FixedKobo > 0
	case config.ChargeModePercentage:
		return r.BasisPoints > 0
	case config.ChargeModeCompound:
		return r.FixedKobo > 0 && r.BasisPoints > 0
	default:
		return false
	}
}

func validateBaseURL(env, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("APP_BASE_URL is not set (for production: https://richsteveschool.com.ng)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("APP_BASE_URL is not an absolute URL")
	}
	if u.Scheme != "https" {
		return errors.New("APP_BASE_URL must use https")
	}
	if p := strings.TrimRight(u.Path, "/"); p != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("APP_BASE_URL must be an origin with no path or query")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasPrefix(host, "127.") {
		return errors.New("APP_BASE_URL must not point at this machine")
	}
	// The default Render host cannot be canonical in production: sessions are
	// issued on the school's own domain and the cookie is host-only.
	if env == EnvProduction && strings.HasSuffix(host, ".onrender.com") {
		return errors.New("APP_BASE_URL must be the school's own domain in production, not the default onrender.com host")
	}
	return nil
}

func validateAdminHash() error {
	if h := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH")); h != "" {
		if !strings.HasPrefix(h, "$2") {
			return errors.New("ADMIN_PASSWORD_HASH is not a bcrypt hash")
		}
		return nil
	}
	encoded := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH_B64"))
	if encoded == "" {
		return errors.New("set ADMIN_PASSWORD_HASH_B64 or ADMIN_PASSWORD_HASH")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !strings.HasPrefix(string(decoded), "$2") {
		return errors.New("ADMIN_PASSWORD_HASH_B64 is not base64 of a bcrypt hash")
	}
	return nil
}

func validateMailConfiguration() error {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("MAIL_PROVIDER")))
	switch provider {
	case "", "brevo":
		if provider == "" && strings.TrimSpace(os.Getenv("BREVO_API_KEY")) == "" {
			return validateSMTPConfiguration()
		}
		if strings.TrimSpace(os.Getenv("BREVO_API_KEY")) == "" {
			return errors.New("MAIL_PROVIDER is brevo but BREVO_API_KEY is not set")
		}
		if strings.TrimSpace(os.Getenv("MAIL_FROM")) == "" && strings.TrimSpace(os.Getenv("SMTP_USER")) == "" {
			return errors.New("MAIL_FROM is not set")
		}
		return nil
	case "smtp":
		return validateSMTPConfiguration()
	}
	return errors.New("MAIL_PROVIDER must be brevo or smtp")
}

func validateSMTPConfiguration() error {
	for _, name := range []string{"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			return errors.New("email is not configured: set BREVO_API_KEY and MAIL_FROM, or all of the SMTP_* variables")
		}
	}
	return nil
}

// PublicBaseURL is the origin absolute links are built from: APP_BASE_URL, with
// the localhost fallback only in an explicitly local environment. Elsewhere it
// returns "" and the caller must fail rather than send somebody a localhost link.
func PublicBaseURL() string {
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/"); base != "" {
		return base
	}
	if IsLocalEnvironment() {
		return LocalBaseURL()
	}
	return ""
}

// defaultContactEmail is the address the school publishes today. It stays until the
// school provides an official one; set SCHOOL_CONTACT_EMAIL to change it with no rebuild.
const defaultContactEmail = "richsteve503@gmail.com"

// PublicContactEmail is the general enquiries address shown on public pages. It has
// nothing to do with account recovery, which never involves a person's mailbox. A value
// that does not look like an address is ignored rather than published.
func PublicContactEmail() string {
	value := strings.TrimSpace(os.Getenv("SCHOOL_CONTACT_EMAIL"))
	if value == "" {
		return defaultContactEmail
	}
	if address, err := mail.ParseAddress(value); err != nil || address.Address != value {
		return defaultContactEmail
	}
	return value
}
