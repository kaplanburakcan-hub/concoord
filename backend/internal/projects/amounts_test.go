package projects

import "testing"

func f64(v float64) *float64 { return &v }

func TestValidateAmounts(t *testing.T) {
	if got := ValidateAmounts(nil, nil); len(got) != 0 {
		t.Fatalf("boş tutarlar geçerli olmalı, got %v", got)
	}
	if got := ValidateAmounts(f64(0), f64(0)); len(got) != 0 {
		t.Fatalf("sıfır geçerli olmalı, got %v", got)
	}
	got := ValidateAmounts(f64(-1), f64(-5))
	if got["budget_total"] == "" || got["contract_amount"] == "" {
		t.Fatalf("negatif tutarlar reddedilmeli, got %v", got)
	}
}
