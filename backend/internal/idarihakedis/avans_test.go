package idarihakedis

import "testing"

func TestAvansNetVeDogrulama(t *testing.T) {
	if got := avansNet(1000000, 20, 5); got != 1150000 {
		t.Fatalf("net = %v", got)
	}
	a := &avansBody{Avans: Avans{AvansNo: 1, Tutar: 100, KesintiSekli: "taksit", TaksitSayisi: 4, KesintiOrani: 10, TaksitTutari: 5}}
	if f := validateAvans(a); len(f) != 0 || a.KesintiOrani != 0 || a.TaksitTutari != 0 || a.TaksitSayisi != 4 {
		t.Fatalf("taksit: %v %+v", f, a.Avans)
	}
	for _, sekil := range []string{"", "oran", "taksit", "sabit"} {
		bad := &avansBody{Avans: Avans{AvansNo: 1, Tutar: 100, KesintiSekli: sekil}}
		if len(validateAvans(bad)) == 0 {
			t.Fatalf("%q eksik değerle geçmemeli", sekil)
		}
	}
}
