package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"school-backend/config"
	"school-backend/helpers"
	"strings"
	"time"
)

// CalculatedChargeItem represents a computed individual charge line item.
type CalculatedChargeItem struct {
	ID          string                       `json:"id"`
	Name        string                       `json:"name"`
	AmountKobo  int64                        `json:"amount_kobo"`
	AmountNaira float64                      `json:"amount_naira"`
	Mode        config.ChargeCalculationMode `json:"mode"`
	Description string                       `json:"description,omitempty"`
}

// PaymentCalculationResult contains the full deterministic output of the charging engine.
type PaymentCalculationResult struct {
	ConfigVersion     string                 `json:"config_version"`
	PrincipalKobo     int64                  `json:"principal_kobo"`
	PrincipalNaira    float64                `json:"principal_naira"`
	TotalChargesKobo  int64                  `json:"total_charges_kobo"`
	TotalChargesNaira float64                `json:"total_charges_naira"`
	GrossPayableKobo  int64                  `json:"gross_payable_kobo"`
	GrossPayableNaira float64                `json:"gross_payable_naira"`
	ChargesBreakdown  []CalculatedChargeItem `json:"charges_breakdown"`
	// FeeBearer is empty when CanProceedOnline is false because no fee-routing applies to rejected checkout attempts.
	FeeBearer                config.FeeBearerPolicy `json:"fee_bearer"`
	EstimatedPaystackFeeKobo int64                  `json:"estimated_paystack_fee_kobo"`
	SplitEnabled             bool                   `json:"split_enabled"`
	ChargesSubaccount        string                 `json:"charges_subaccount,omitempty"`
	TransactionChargeKobo    int64                  `json:"transaction_charge_kobo"` // Allocated to Main Merchant (School)
	CalculationTimestamp     time.Time              `json:"calculation_timestamp"`
	Currency                 string                 `json:"currency"`
	CanProceedOnline         bool                   `json:"can_proceed_online"`
	RejectionReason          string                 `json:"rejection_reason,omitempty"`
}

// EstimatePaystackFee calculates Paystack's standard processing fee in kobo:
// For Nigerian Naira (NGN) local transactions:
// 1.5% + ₦100 (10,000 kobo) for amounts >= ₦2,500 (250,000 kobo).
// Under ₦2,500, the ₦100 flat fee is waived.
// Paystack fee is capped at ₦2,000 (200,000 kobo).
func EstimatePaystackFee(grossKobo int64) int64 {
	if grossKobo <= 0 {
		return 0
	}
	// 1.5% = 150 bps
	pctFee := (grossKobo*150 + 5000) / 10000

	var flatFee int64 = 0
	if grossKobo >= 250000 { // >= ₦2,500
		flatFee = 10000 // ₦100 flat fee
	}

	totalFee := pctFee + flatFee
	var capKobo int64 = 200000 // ₦2,000 cap
	if totalFee > capKobo {
		totalFee = capKobo
	}
	return totalFee
}

// CalculateRuleKobo computes a single charge rule against the principal kobo amount.
// Floating-point math is strictly avoided. Rounding uses half-up integer rounding for nonnegative amounts.
func CalculateRuleKobo(rule config.AdditionalChargeRule, principalKobo int64) (int64, error) {
	if !rule.Enabled || principalKobo <= 0 {
		return 0, nil
	}

	// Guard against potential integer multiplication overflow
	if rule.BasisPoints > 0 && principalKobo > (math.MaxInt64-5000)/rule.BasisPoints {
		return 0, errors.New("principal amount exceeds maximum calculable limit")
	}

	var amount int64
	switch rule.Mode {
	case config.ChargeModeFixed:
		amount = rule.FixedKobo
	case config.ChargeModePercentage:
		amount = (principalKobo*rule.BasisPoints + 5000) / 10000
	case config.ChargeModeCompound:
		// Non-compounding: percentage applies strictly to principal
		pct := (principalKobo*rule.BasisPoints + 5000) / 10000
		amount = rule.FixedKobo + pct
	default:
		return 0, fmt.Errorf("unsupported charge mode %q", rule.Mode)
	}

	if rule.MinKobo > 0 && amount < rule.MinKobo {
		amount = rule.MinKobo
	}
	if rule.MaxKobo > 0 && amount > rule.MaxKobo {
		amount = rule.MaxKobo
	}

	return amount, nil
}

// CalculatePaymentCharges evaluates the full charging policy for a given principal fee amount.
func CalculatePaymentCharges(cfg config.PaymentConfiguration, feeType string, principalKobo int64) (*PaymentCalculationResult, error) {
	if principalKobo <= 0 {
		return nil, errors.New("principal amount must be greater than 0")
	}

	res := &PaymentCalculationResult{
		ConfigVersion:        cfg.Version,
		PrincipalKobo:        principalKobo,
		PrincipalNaira:       float64(principalKobo) / 100.0,
		Currency:             "NGN",
		FeeBearer:            cfg.DefaultBearer,
		CalculationTimestamp: time.Now().UTC(),
		ChargesBreakdown:     make([]CalculatedChargeItem, 0),
		CanProceedOnline:     true,
	}

	// 1. If global charging is enabled, evaluate rules
	var totalChargesKobo int64 = 0

	if cfg.GlobalEnabled {
		// Identify category exemptions
		exemptMap := make(map[string]bool)
		var catRules []config.AdditionalChargeRule
		for _, cat := range cfg.CategoryPolicies {
			if strings.EqualFold(cat.FeeType, feeType) && cat.Enabled {
				for _, ex := range cat.ExemptCharges {
					exemptMap[ex] = true
				}
				catRules = cat.SpecificCharges
				break
			}
		}

		// Evaluate global rules
		for _, rule := range cfg.GlobalCharges {
			if !rule.Enabled || exemptMap[rule.ID] {
				continue
			}
			amt, err := CalculateRuleKobo(rule, principalKobo)
			if err != nil {
				return nil, err
			}
			if amt > 0 {
				var sumErr error
				totalChargesKobo, sumErr = helpers.SafeAddInt64(totalChargesKobo, amt)
				if sumErr != nil {
					return nil, sumErr
				}
				res.ChargesBreakdown = append(res.ChargesBreakdown, CalculatedChargeItem{
					ID:          rule.ID,
					Name:        rule.Name,
					AmountKobo:  amt,
					AmountNaira: float64(amt) / 100.0,
					Mode:        rule.Mode,
					Description: rule.Description,
				})
			}
		}

		// Evaluate category-specific rules
		for _, rule := range catRules {
			if !rule.Enabled {
				continue
			}
			amt, err := CalculateRuleKobo(rule, principalKobo)
			if err != nil {
				return nil, err
			}
			if amt > 0 {
				var sumErr error
				totalChargesKobo, sumErr = helpers.SafeAddInt64(totalChargesKobo, amt)
				if sumErr != nil {
					return nil, sumErr
				}
				res.ChargesBreakdown = append(res.ChargesBreakdown, CalculatedChargeItem{
					ID:          rule.ID,
					Name:        rule.Name,
					AmountKobo:  amt,
					AmountNaira: float64(amt) / 100.0,
					Mode:        rule.Mode,
					Description: rule.Description,
				})
			}
		}
	}

	res.TotalChargesKobo = totalChargesKobo
	res.TotalChargesNaira = float64(totalChargesKobo) / 100.0
	grossPayableKobo, sumErr := helpers.SafeAddInt64(principalKobo, totalChargesKobo)
	if sumErr != nil {
		return nil, sumErr
	}
	res.GrossPayableKobo = grossPayableKobo
	res.GrossPayableNaira = float64(res.GrossPayableKobo) / 100.0

	// 2. Estimate Paystack Gateway Processing Fee
	estFee := EstimatePaystackFee(res.GrossPayableKobo)
	res.EstimatedPaystackFeeKobo = estFee

	// 3. Evaluate Split Settlement & Subaccount Environment Configuration (fail-closed)
	rejectOnline := func(reason string) (*PaymentCalculationResult, error) {
		res.SplitEnabled = false
		res.ChargesSubaccount = ""
		res.FeeBearer = ""
		res.TransactionChargeKobo = principalKobo
		res.CanProceedOnline = false
		res.RejectionReason = reason
		return res, nil
	}

	splitEnvEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("PAYMENT_SPLIT_ENABLED")), "true")
	subaccountCode := strings.TrimSpace(os.Getenv("PAYSTACK_CHARGES_SUBACCOUNT"))

	if splitEnvEnabled {
		if !isValidPaystackSubaccount(subaccountCode) {
			return rejectOnline("Split payment configuration error: PAYSTACK_CHARGES_SUBACCOUNT must be a valid Paystack subaccount code starting with ACCT_.")
		}

		if totalChargesKobo > 0 {
			res.SplitEnabled = true
			res.ChargesSubaccount = subaccountCode
			// Under Paystack single-subaccount split mechanics:
			// transaction_charge dictates the allocation to the Main Merchant (School)
			res.TransactionChargeKobo = principalKobo

			// STAGE 1 & 4 Interlock: Ensure charges cover estimated gateway fee
			if cfg.DefaultBearer == config.BearerChargesSubaccount && totalChargesKobo < estFee {
				return rejectOnline(fmt.Sprintf(
					"Insufficient charge coverage: additional charges (%d kobo) do not cover estimated gateway processing fee (%d kobo). Principal cannot be impaired.",
					totalChargesKobo, estFee,
				))
			}
			return res, nil
		}
	}

	// Split settlement is either disabled or totalChargesKobo == 0.
	res.SplitEnabled = false
	res.TransactionChargeKobo = principalKobo

	// Fail closed: never route additional charges through the school's main account
	// when split settlement is disabled.
	if totalChargesKobo > 0 {
		return rejectOnline("Online payment rejected: additional payment charges require split settlement (PAYMENT_SPLIT_ENABLED=true) with a valid subaccount.")
	}

	// Zero additional charges: Evaluate ZeroChargePolicy
	switch cfg.ZeroChargePolicy {
	case config.ZeroChargeRejectOnlinePayment:
		// If the split feature is enabled or charging is globally enabled,
		// strictly reject online payment to shield the school principal.
		// Where both split and global charging are disabled, preserve existing payment
		// functionality (legacy non-split payments where school absorbs gateway fee).
		if splitEnvEnabled || cfg.GlobalEnabled {
			return rejectOnline("Online payment policy requires additional charges to shield school tuition from gateway deductions. Contact the office for bank transfer instructions.")
		}
		res.CanProceedOnline = true
		res.FeeBearer = config.BearerSchoolAccount
	case config.ZeroChargeSchoolBearsFee, config.ZeroChargeBypassSplit:
		// Approved policy: School absorbs Paystack fee
		res.CanProceedOnline = true
		res.FeeBearer = config.BearerSchoolAccount
	default:
		// Fail closed on any unrecognized ZeroChargePolicy
		return rejectOnline(fmt.Sprintf("Unsupported zero-charge payment policy %q. Online payment cannot proceed safely.", cfg.ZeroChargePolicy))
	}

	return res, nil
}

func isValidPaystackSubaccount(code string) bool {
	return strings.HasPrefix(code, "ACCT_") && len(code) > len("ACCT_")
}

// MarshalSnapshot serializes calculation result into immutable JSONB string for database storage.
func (r *PaymentCalculationResult) MarshalSnapshot() (string, error) {
	bytes, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("marshal calculation snapshot: %w", err)
	}
	return string(bytes), nil
}
