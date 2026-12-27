package idarihakedis

import "testing"

func TestMahsupHatasi(t *testing.T) {
	for _, c := range []struct {
		yeni, eski, avans, diger float64
		ok                       bool
	}{
		{600000, 0, 1000000, 400000, true},     // kalanın tamamı
		{600000.01, 0, 1000000, 400000, false}, // bir kuruş fazla
		{1, 0, 1000000, 1000000, false},        // avans bitmiş
		{0, 0, 0, 0, true},
		{5, 0, 0, 0, false}, // avans kaydı yok
		{-1, 0, 100, 0, false},
		{50, 50, 0, 0, true},  // eski kayıt, artırılmıyor
		{51, 50, 0, 0, false}, // eski kayıt, artırılıyor
	} {
		if got := mahsupHatasi(c.yeni, c.eski, c.avans, c.diger) == ""; got != c.ok {
			t.Errorf("%+v: ok=%v", c, got)
		}
	}
}

func TestTL(t *testing.T) {
	for v, want := range map[float64]string{0: "0,00", 480000: "480.000,00", 1234567.891: "1.234.567,89", -1000: "-1.000,00"} {
		if got := tl(v); got != want {
			t.Errorf("tl(%v) = %s", v, got)
		}
	}
}
