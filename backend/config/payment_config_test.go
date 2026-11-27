package config

import (
	"testing"
)

func TestActivePaymentConfigDefaults(t *testing.T) {
	// 1. All charges must be SHIPPED DISABLED by default
	if ActivePaymentConfig.GlobalEnabled {
		t.Errorf("ActivePaymentConfig.GlobalEnabled is true, want false by default")
	}

	for _, rule := range ActivePaymentConfig.GlobalCharges {
		if rule.Enabled {
			t.Errorf("Charge rule %q is enabled by default, all charges must ship disabled", rule.ID)
		}
	}

	// 2. Default fee bearer must be charges subaccount (shielding school principal)
	if ActivePaymentConfig.DefaultBearer != BearerChargesSubaccount {
		t.Errorf("ActivePaymentConfig.DefaultBearer = %q, want %q",
			ActivePaymentConfig.DefaultBearer, BearerChargesSubaccount)
	}

	// 3. ZeroChargePolicy must default to REJECT_ONLINE_PAYMENT to strictly protect school principal
	if ActivePaymentConfig.ZeroChargePolicy != ZeroChargeRejectOnlinePayment {
		t.Errorf("ActivePaymentConfig.ZeroChargePolicy = %q, want %q",
			ActivePaymentConfig.ZeroChargePolicy, ZeroChargeRejectOnlinePayment)
	}

	// 4. Default configuration must be valid
	if err := ActivePaymentConfig.ValidateConfiguration(); err != nil {
		t.Errorf("ActivePaymentConfig failed validation: %v", err)
	}
}

func TestValidateConfiguration(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*PaymentConfiguration)
		wantErr bool
	}{
		{
			name:    "valid base configuration",
			modify:  func(c *PaymentConfiguration) {},
			wantErr: false,
		},
		{
			name: "negative fixed kobo",
			modify: func(c *PaymentConfiguration) {
				c.GlobalCharges = append(c.GlobalCharges, AdditionalChargeRule{
					ID:        "neg_fixed",
					Name:      "Negative Fixed",
					Mode:      ChargeModeFixed,
					FixedKobo: -100,
				})
			},
			wantErr: true,
		},
		{
			name: "basis points exceed 10000",
			modify: func(c *PaymentConfiguration) {
				c.GlobalCharges = append(c.GlobalCharges, AdditionalChargeRule{
					ID:          "over_pct",
					Name:        "Over 100%",
					Mode:        ChargeModePercentage,
					BasisPoints: 10001,
				})
			},
			wantErr: true,
		},
		{
			name: "negative basis points",
			modify: func(c *PaymentConfiguration) {
				c.GlobalCharges = append(c.GlobalCharges, AdditionalChargeRule{
					ID:          "neg_pct",
					Name:        "Negative Pct",
					Mode:        ChargeModePercentage,
					BasisPoints: -10,
				})
			},
			wantErr: true,
		},
		{
			name: "min kobo greater than max kobo",
			modify: func(c *PaymentConfiguration) {
				c.GlobalCharges = append(c.GlobalCharges, AdditionalChargeRule{
					ID:          "invalid_clamp",
					Name:        "Invalid Clamp",
					Mode:        ChargeModePercentage,
					BasisPoints: 150,
					MinKobo:     50000,
					MaxKobo:     20000,
				})
			},
			wantErr: true,
		},
		{
			name: "invalid zero charge policy",
			modify: func(c *PaymentConfiguration) {
				c.ZeroChargePolicy = "INVALID_POLICY"
			},
			wantErr: true,
		},
		{
			name: "invalid bearer policy",
			modify: func(c *PaymentConfiguration) {
				c.DefaultBearer = "student"
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := ActivePaymentConfig
			tc.modify(&cfg)
			err := cfg.ValidateConfiguration()
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateConfiguration() err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
