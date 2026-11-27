package config

import (
	"errors"
	"fmt"
	"strings"
)

// ChargeCalculationMode defines how an additional charge is computed.
type ChargeCalculationMode string

const (
	ChargeModeFixed      ChargeCalculationMode = "FIXED"
	ChargeModePercentage ChargeCalculationMode = "PERCENTAGE"
	ChargeModeCompound   ChargeCalculationMode = "COMPOUND" // Fixed + Percentage of Principal
)

// ZeroChargePolicy defines how transactions with 0 additional charges are handled.
type ZeroChargePolicy string

const (
	// ZeroChargeRejectOnlinePayment strictly rejects online payment if additional charges
	// cannot cover processing fees and principal protection is mandated.
	ZeroChargeRejectOnlinePayment ZeroChargePolicy = "REJECT_ONLINE_PAYMENT"

	// ZeroChargeSchoolBearsFee allows online payment but explicitly acknowledges that
	// the school's account will absorb Paystack's transaction fee.
	ZeroChargeSchoolBearsFee ZeroChargePolicy = "SCHOOL_BEARS_FEE"

	// ZeroChargeBypassSplit initializes a standard direct transaction to the school
	// (legacy behavior where school receives payout net of Paystack fee).
	ZeroChargeBypassSplit ZeroChargePolicy = "BYPASS_SPLIT"
)

// FeeBearerPolicy defines who absorbs the Paystack processing fee.
type FeeBearerPolicy string

const (
	// BearerChargesSubaccount specifies that the developer-designated charges subaccount
	// bears the Paystack processing fee, strictly shielding the school's principal.
	BearerChargesSubaccount FeeBearerPolicy = "subaccount"

	// BearerSchoolAccount specifies that the main school merchant account bears the fee.
	BearerSchoolAccount FeeBearerPolicy = "account"
)

// AdditionalChargeRule defines a single additional fee or levy.
type AdditionalChargeRule struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Enabled     bool                  `json:"enabled"`
	Mode        ChargeCalculationMode `json:"mode"`
	FixedKobo   int64                 `json:"fixed_kobo"`   // In integer kobo (₦1 = 100 kobo)
	BasisPoints int64                 `json:"basis_points"` // 100 bps = 1.00%, max 10000 (100%)
	MinKobo     int64                 `json:"min_kobo"`     // Optional floor (0 = none)
	MaxKobo     int64                 `json:"max_kobo"`     // Optional cap (0 = none)
	Description string                `json:"description"`
}

// CategoryPolicy defines fee-type specific exemptions and additional overrides.
type CategoryPolicy struct {
	FeeType         string                 `json:"fee_type"`
	Enabled         bool                   `json:"enabled"`
	ExemptCharges   []string               `json:"exempt_charges"`
	SpecificCharges []AdditionalChargeRule `json:"specific_charges"`
}

// PaymentConfiguration defines the centralized, strongly-typed charging configuration.
type PaymentConfiguration struct {
	Version            string                 `json:"version"`
	GlobalEnabled      bool                   `json:"global_enabled"`
	DefaultBearer      FeeBearerPolicy        `json:"default_bearer"`
	ZeroChargePolicy   ZeroChargePolicy       `json:"zero_charge_policy"`
	AllowPartialCharge bool                   `json:"allow_partial_charge"` // Whether charges apply to partial payments
	GlobalCharges      []AdditionalChargeRule `json:"global_charges"`
	CategoryPolicies   []CategoryPolicy       `json:"category_policies"`
}

// ActivePaymentConfig is the single, immutable developer configuration for this deployment.
// NOTE: All additional charges are SHIPPED DISABLED (Enabled: false).
// Under Project Owner Directives, no administrator can modify these values via API or UI.
var ActivePaymentConfig = PaymentConfiguration{
	Version:            "2026.11.v1-dev",
	GlobalEnabled:      false, // Master switch for additional charges
	DefaultBearer:      BearerChargesSubaccount,
	ZeroChargePolicy:   ZeroChargeRejectOnlinePayment, // Default policy: protect school principal
	AllowPartialCharge: true,
	GlobalCharges: []AdditionalChargeRule{
		{
			ID:          "tech_portal_fee",
			Name:        "Digital Portal Maintenance",
			Enabled:     false, // DISABLED BY DEFAULT
			Mode:        ChargeModeFixed,
			FixedKobo:   50000, // ₦500.00
			BasisPoints: 0,
			MinKobo:     0,
			MaxKobo:     0,
			Description: "Campus cloud portal and student database maintenance",
		},
		{
			ID:          "gateway_convenience_charge",
			Name:        "Online Processing Levy",
			Enabled:     false, // DISABLED BY DEFAULT
			Mode:        ChargeModePercentage,
			FixedKobo:   0,
			BasisPoints: 150,   // 1.50%
			MinKobo:     20000, // ₦200.00 minimum
			MaxKobo:     200000,// ₦2,000.00 cap
			Description: "Online payment processor handling charge",
		},
	},
	CategoryPolicies: []CategoryPolicy{
		{
			FeeType:       "Graduation Levy",
			Enabled:       true,
			ExemptCharges: []string{"tech_portal_fee"},
		},
	},
}

// ValidateConfiguration checks for semantic and arithmetic validity on boot.
func (cfg PaymentConfiguration) ValidateConfiguration() error {
	return ValidateConfiguration(cfg)
}

func ValidateConfiguration(cfg PaymentConfiguration) error {
	if strings.TrimSpace(cfg.Version) == "" {
		return errors.New("payment configuration must have a non-empty Version")
	}

	switch cfg.DefaultBearer {
	case BearerChargesSubaccount, BearerSchoolAccount:
	default:
		return fmt.Errorf("invalid DefaultBearer %q: must be subaccount or account", cfg.DefaultBearer)
	}

	switch cfg.ZeroChargePolicy {
	case ZeroChargeRejectOnlinePayment, ZeroChargeSchoolBearsFee, ZeroChargeBypassSplit:
	default:
		return fmt.Errorf("invalid ZeroChargePolicy %q", cfg.ZeroChargePolicy)
	}

	seenIDs := make(map[string]bool)

	validateRule := func(r AdditionalChargeRule, prefix string) error {
		if strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("%srule has empty ID", prefix)
		}
		if seenIDs[r.ID] {
			return fmt.Errorf("%sduplicate charge rule ID %q", prefix, r.ID)
		}
		seenIDs[r.ID] = true

		if r.FixedKobo < 0 {
			return fmt.Errorf("%srule %q has negative FixedKobo (%d)", prefix, r.ID, r.FixedKobo)
		}
		if r.BasisPoints < 0 || r.BasisPoints > 10000 {
			return fmt.Errorf("%srule %q has invalid BasisPoints (%d): must be between 0 and 10000", prefix, r.ID, r.BasisPoints)
		}
		if r.MinKobo < 0 {
			return fmt.Errorf("%srule %q has negative MinKobo (%d)", prefix, r.ID, r.MinKobo)
		}
		if r.MaxKobo < 0 {
			return fmt.Errorf("%srule %q has negative MaxKobo (%d)", prefix, r.ID, r.MaxKobo)
		}
		if r.MaxKobo > 0 && r.MinKobo > r.MaxKobo {
			return fmt.Errorf("%srule %q MinKobo (%d) exceeds MaxKobo (%d)", prefix, r.ID, r.MinKobo, r.MaxKobo)
		}

		switch r.Mode {
		case ChargeModeFixed:
			if r.FixedKobo == 0 && r.Enabled {
				return fmt.Errorf("%senabled fixed rule %q has 0 FixedKobo", prefix, r.ID)
			}
		case ChargeModePercentage:
			if r.BasisPoints == 0 && r.Enabled {
				return fmt.Errorf("%senabled percentage rule %q has 0 BasisPoints", prefix, r.ID)
			}
		case ChargeModeCompound:
			if (r.FixedKobo == 0 || r.BasisPoints == 0) && r.Enabled {
				return fmt.Errorf("%senabled compound rule %q must have both FixedKobo and BasisPoints > 0", prefix, r.ID)
			}
		default:
			return fmt.Errorf("%srule %q has unsupported ChargeCalculationMode %q", prefix, r.ID, r.Mode)
		}
		return nil
	}

	for _, rule := range cfg.GlobalCharges {
		if err := validateRule(rule, "global charge "); err != nil {
			return err
		}
	}

	for _, cat := range cfg.CategoryPolicies {
		if strings.TrimSpace(cat.FeeType) == "" {
			return errors.New("category policy has empty FeeType")
		}
		for _, rule := range cat.SpecificCharges {
			if err := validateRule(rule, fmt.Sprintf("category %q specific charge ", cat.FeeType)); err != nil {
				return err
			}
		}
	}

	return nil
}

// GetPaymentConfig returns the active immutable payment configuration.
func GetPaymentConfig() PaymentConfiguration {
	return ActivePaymentConfig
}
