package services

import (
	"encoding/json"
	"math"
	"school-backend/config"
	"testing"
)

func TestCalculateRuleKobo(t *testing.T) {
	tests := []struct {
		name          string
		rule          config.AdditionalChargeRule
		principalKobo int64
		wantKobo      int64
		wantErr       bool
	}{
		{
			name: "disabled rule returns 0",
			rule: config.AdditionalChargeRule{
				Enabled:   false,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 50000,
			},
			principalKobo: 1000000,
			wantKobo:      0,
		},
		{
			name: "fixed charge",
			rule: config.AdditionalChargeRule{
				Enabled:   true,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 50000, // ₦500.00
			},
			principalKobo: 5000000, // ₦50,000.00
			wantKobo:      50000,
		},
		{
			name: "percentage charge 1.5% on ₦50,000",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModePercentage,
				BasisPoints: 150, // 1.50%
			},
			principalKobo: 5000000, // ₦50,000.00
			wantKobo:      75000,   // ₦750.00
		},
		{
			name: "percentage charge rounding half-up",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModePercentage,
				BasisPoints: 250, // 2.50%
			},
			principalKobo: 333333, // ₦3,333.33
			wantKobo:      8333,   // (333333 * 250 + 5000) / 10000 = 8333.325 -> 8333
		},
		{
			name: "compound charge (fixed + percentage of principal, non-compounding)",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModeCompound,
				FixedKobo:   50000, // ₦500.00
				BasisPoints: 150,   // 1.50%
			},
			principalKobo: 5000000, // ₦50,000.00
			wantKobo:      125000,  // 50,000 + 75,000 = ₦1,250.00
		},
		{
			name: "minimum floor clamping",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModePercentage,
				BasisPoints: 100,   // 1.00%
				MinKobo:     20000, // ₦200.00 min
			},
			principalKobo: 500000, // ₦5,000.00 (1% is ₦50 / 5,000 kobo)
			wantKobo:      20000,  // Clamped to ₦200
		},
		{
			name: "maximum ceiling clamping",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModePercentage,
				BasisPoints: 100,    // 1.00%
				MaxKobo:     100000, // ₦1,000.00 max
			},
			principalKobo: 50000000, // ₦500,000.00 (1% is ₦5,000 / 500,000 kobo)
			wantKobo:      100000,   // Clamped to ₦1,000
		},
		{
			name: "integer overflow protection",
			rule: config.AdditionalChargeRule{
				Enabled:     true,
				Mode:        config.ChargeModePercentage,
				BasisPoints: 5000,
			},
			principalKobo: math.MaxInt64 - 100,
			wantErr:       true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CalculateRuleKobo(tc.rule, tc.principalKobo)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CalculateRuleKobo() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.wantKobo {
				t.Errorf("CalculateRuleKobo() = %d, want %d", got, tc.wantKobo)
			}
		})
	}
}

func TestEstimatePaystackFee(t *testing.T) {
	tests := []struct {
		name      string
		grossKobo int64
		wantFee   int64
	}{
		{
			name:      "below 2500 naira (flat fee waived)",
			grossKobo: 200000, // ₦2,000.00
			wantFee:   3000,   // 1.5% = ₦30.00 (3,000 kobo)
		},
		{
			name:      "exactly 2500 naira (flat fee applies)",
			grossKobo: 250000, // ₦2,500.00
			wantFee:   13750,  // 1.5% (3750) + 10000 flat = 13,750 kobo (₦137.50)
		},
		{
			name:      "50,000 naira standard tuition",
			grossKobo: 5000000, // ₦50,000.00
			wantFee:   85000,   // 1.5% (75000) + 10000 flat = 85,000 kobo (₦850.00)
		},
		{
			name:      "large amount exceeding 2,000 naira fee cap",
			grossKobo: 20000000, // ₦200,000.00
			wantFee:   200000,   // Capped at ₦2,000.00 (200,000 kobo)
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := EstimatePaystackFee(tc.grossKobo)
			if got != tc.wantFee {
				t.Errorf("EstimatePaystackFee(%d) = %d, want %d", tc.grossKobo, got, tc.wantFee)
			}
		})
	}
}

func TestCalculatePaymentCharges_ZeroChargePolicies(t *testing.T) {
	principalKobo := int64(5000000) // ₦50,000.00

	t.Run("default policy REJECT_ONLINE_PAYMENT rejects 0 charges", func(t *testing.T) {
		t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
		cfg := config.ActivePaymentConfig
		cfg.GlobalEnabled = false
		cfg.ZeroChargePolicy = config.ZeroChargeRejectOnlinePayment

		res, err := CalculatePaymentCharges(cfg, "Tuition", principalKobo)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.CanProceedOnline {
			t.Errorf("expected CanProceedOnline to be false under ZeroChargeRejectOnlinePayment")
		}
		if res.RejectionReason == "" {
			t.Errorf("expected rejection reason to be populated")
		}
	})

	t.Run("SCHOOL_BEARS_FEE permits payment with school bearer", func(t *testing.T) {
		cfg := config.ActivePaymentConfig
		cfg.GlobalEnabled = false
		cfg.ZeroChargePolicy = config.ZeroChargeSchoolBearsFee

		res, err := CalculatePaymentCharges(cfg, "Tuition", principalKobo)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !res.CanProceedOnline {
			t.Errorf("expected CanProceedOnline to be true under SCHOOL_BEARS_FEE")
		}
		if res.FeeBearer != config.BearerSchoolAccount {
			t.Errorf("expected FeeBearer = %q, got %q", config.BearerSchoolAccount, res.FeeBearer)
		}
		if res.TotalChargesKobo != 0 {
			t.Errorf("expected TotalChargesKobo = 0, got %d", res.TotalChargesKobo)
		}
		if res.GrossPayableKobo != principalKobo {
			t.Errorf("expected GrossPayableKobo = %d, got %d", principalKobo, res.GrossPayableKobo)
		}
	})
}

func TestCalculatePaymentCharges_PreFlightFeeCoverageGuard(t *testing.T) {
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_TEST_CHARGES")

	principalKobo := int64(5000000) // ₦50,000.00
	// For ₦50,000, estimated fee is ~₦850 (85,000 kobo).
	// If charge rule only charges ₦500 (50,000 kobo), charge coverage is insufficient!
	cfg := config.PaymentConfiguration{
		Version:          "test-v1",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:        "low_charge",
				Name:      "Low Charge",
				Enabled:   true,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 50000, // ₦500.00 (< ₦850 estimated fee)
			},
		},
	}

	res, err := CalculatePaymentCharges(cfg, "Tuition", principalKobo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.CanProceedOnline {
		t.Errorf("expected Pre-flight Fee Coverage Guard to reject transaction when charges < estimated gateway fee")
	}
	if res.RejectionReason == "" {
		t.Errorf("expected rejection reason explaining insufficient charge coverage")
	}
}

func TestCalculatePaymentCharges_PaystackSingleSubaccountSplitMath(t *testing.T) {
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_TEST_CHARGES")

	principalKobo := int64(5000000) // ₦50,000.00
	cfg := config.PaymentConfiguration{
		Version:          "test-v1",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:        "portal_charge",
				Name:      "Portal Maintenance",
				Enabled:   true,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 200000, // ₦2,000.00 (> ₦880 estimated fee)
			},
		},
	}

	res, err := CalculatePaymentCharges(cfg, "Tuition", principalKobo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Mathematical Invariant Checks:
	// 1. Gross = Principal + Charges
	if res.GrossPayableKobo != principalKobo+200000 {
		t.Errorf("GrossPayableKobo = %d, want %d", res.GrossPayableKobo, principalKobo+200000)
	}

	// 2. Paystack transaction_charge = principal_kobo (allocated to Main Merchant / School)
	if res.TransactionChargeKobo != principalKobo {
		t.Errorf("TransactionChargeKobo = %d, want %d (must equal principal to shield school)",
			res.TransactionChargeKobo, principalKobo)
	}

	// 3. Subaccount receives additional charges
	if res.ChargesSubaccount != "ACCT_TEST_CHARGES" {
		t.Errorf("ChargesSubaccount = %q, want ACCT_TEST_CHARGES", res.ChargesSubaccount)
	}

	// 4. Fee bearer is subaccount
	if res.FeeBearer != config.BearerChargesSubaccount {
		t.Errorf("FeeBearer = %q, want %q", res.FeeBearer, config.BearerChargesSubaccount)
	}

	// 5. Snapshot serialization
	snapshot, err := res.MarshalSnapshot()
	if err != nil {
		t.Fatalf("MarshalSnapshot error: %v", err)
	}
	var unmarshaled PaymentCalculationResult
	if err := json.Unmarshal([]byte(snapshot), &unmarshaled); err != nil {
		t.Fatalf("Unmarshal snapshot failed: %v", err)
	}
	if unmarshaled.PrincipalKobo != principalKobo || unmarshaled.GrossPayableKobo != res.GrossPayableKobo {
		t.Errorf("Snapshot verification mismatch")
	}
}
