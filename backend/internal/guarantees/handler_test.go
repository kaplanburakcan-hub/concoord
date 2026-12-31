package guarantees

import "testing"

func TestValidate_TeminatMektubu(t *testing.T) {
	ok := reqBody{Tur: "kesin", Banka: "Ziraat", MektupNo: "TM-1", Durum: "aktif"}
	if f := validate(ok); len(f) != 0 {
		t.Fatalf("geçerli kayıt reddedildi: %v", f)
	}
	bad := reqBody{Tur: "xxx", Durum: "bilinmiyor"}
	f := validate(bad)
	for _, k := range []string{"tur", "banka", "mektup_no", "durum"} {
		if _, ok := f[k]; !ok {
			t.Errorf("%s için doğrulama hatası bekleniyordu", k)
		}
	}
	neg := -5.0
	bt := "2026-13-40"
	f = validate(reqBody{Tur: "avans", Banka: "a", MektupNo: "b", Tutar: &neg, VadeTarihi: &bt})
	if _, ok := f["tutar"]; !ok {
		t.Error("negatif tutar reddedilmedi")
	}
	if _, ok := f["vade_tarihi"]; !ok {
		t.Error("geçersiz tarih reddedilmedi")
	}
}
