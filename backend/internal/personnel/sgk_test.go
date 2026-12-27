package personnel

import (
	"testing"
	"time"
)

func TestSGKKurallari(t *testing.T) {
	// 10000000146: kontrol haneleri tutan bilinen deneme numarası.
	for s, want := range map[string]bool{
		"10000000146": true, "10000000147": false, "00000000000": false, "123": false, "1000000014a": false,
	} {
		if validTC(s) != want {
			t.Errorf("validTC(%s) != %v", s, want)
		}
	}
	for in, want := range map[string]string{"2026-01-05": "2026-01-05", "5.1.2026": "2026-01-05", "05/01/2026": "2026-01-05", "": ""} {
		if got, ok := parseTarih(in); !ok || got != want {
			t.Errorf("parseTarih(%q) = %q %v", in, got, ok)
		}
	}
	if _, ok := parseTarih("31.02.2026"); ok {
		t.Error("olmayan tarih kabul edildi")
	}
	if foldTR("  IŞIK  İnşaat ") != foldTR("ışık inşaat") {
		t.Error("foldTR")
	}
	if maskTC("10000000146") != "*******0146" {
		t.Error("maskTC")
	}
	bugun := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if !ayrilmis("2026-06-01", bugun) || ayrilmis("2026-06-02", bugun) || ayrilmis("", bugun) {
		t.Error("ayrilmis")
	}
}
