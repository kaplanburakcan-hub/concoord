package guarantees

import "testing"

func f(v float64) *float64 { return &v }

func TestDegerlendir_Yeterli(t *testing.T) {
	// (1.000.000 + 100.000) × %10 = 110.000 gerekli; kesin 80.000 + fiyat farkı teminatı 30.000 = 110.000
	s := Degerlendir(f(10), f(1000000), 100000, 80000, 30000, false)
	if s.Durum != "yeterli" || s.Gerekli != 110000 || s.Eksik != 0 {
		t.Fatalf("beklenen yeterli/110000/0, alınan %+v", s)
	}
}

func TestDegerlendir_EksikFiyatFarkiDahil(t *testing.T) {
	// fiyat farkı teminatı yok: kesin 80.000 < 110.000 → 30.000 eksik
	s := Degerlendir(f(10), f(1000000), 100000, 80000, 0, false)
	if s.Durum != "eksik" || s.Eksik != 30000 {
		t.Fatalf("beklenen eksik/30000, alınan %+v", s)
	}
	if len(s.Uyarilar) == 0 {
		t.Fatal("eksik durumda uyarı bekleniyordu")
	}
}

func TestDegerlendir_SozlesmeRevizyonuGerekliyi(t *testing.T) {
	// iş artışı: sözleşme 1.000.000 → 1.500.000 (%10) → gerekli 150.000; mevcut 110.000 → eksik 40.000
	s := Degerlendir(f(10), f(1500000), 0, 110000, 0, false)
	if s.Durum != "eksik" || s.Eksik != 40000 {
		t.Fatalf("revizyon sonrası beklenen eksik/40000, alınan %+v", s)
	}
}

func TestDegerlendir_VeriEksik(t *testing.T) {
	if s := Degerlendir(nil, f(1), 0, 0, 0, false); s.Durum != "veri_eksik" {
		t.Fatalf("oran yoksa veri_eksik bekleniyordu: %+v", s)
	}
	if s := Degerlendir(f(10), nil, 0, 0, 0, false); s.Durum != "veri_eksik" {
		t.Fatalf("sözleşme bedeli yoksa veri_eksik bekleniyordu: %+v", s)
	}
}

func TestDegerlendir_ParaBirimiUyarisi(t *testing.T) {
	s := Degerlendir(f(10), f(1000), 0, 1000, 0, true)
	if s.Durum != "yeterli" || len(s.Uyarilar) == 0 {
		t.Fatalf("para birimi uyarısı bekleniyordu: %+v", s)
	}
}
