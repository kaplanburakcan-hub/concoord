package projects

import "testing"

func TestVergiNormalize(t *testing.T) {
	v := VergiBilgisi{KdvPct: 20, StopajPct: 5, DamgaPct: 0.948, KdvMuaf: true, MuafiyetAciklama: "  teşvik  "}
	if f := v.Normalize(); len(f) != 0 {
		t.Fatalf("beklenmeyen hata: %v", f)
	}
	if v.KdvPct != 0 || v.StopajPct != 5 || v.DamgaPct != 0.948 || v.MuafiyetAciklama != "teşvik" {
		t.Fatalf("beklenmeyen sonuç: %+v", v)
	}
	v = VergiBilgisi{KdvPct: 20, MuafiyetAciklama: "artık muaf değil"}
	v.Normalize()
	if v.MuafiyetAciklama != "" {
		t.Fatalf("muafiyet yokken açıklama temizlenmeli: %q", v.MuafiyetAciklama)
	}
	v = VergiBilgisi{StopajPct: 101}
	if f := v.Normalize(); f["stopaj_pct"] == "" {
		t.Fatal("aralık dışı oran reddedilmeli")
	}
}

func TestContractCurrency(t *testing.T) {
	for _, c := range []string{"TRY", "EUR", "USD"} {
		if !ContractCurrencies[c] {
			t.Fatalf("%s geçerli olmalı", c)
		}
	}
	if ContractCurrencies[""] || ContractCurrencies["GBP"] {
		t.Fatal("yalnızca TRY, EUR, USD seçilebilir")
	}
}
