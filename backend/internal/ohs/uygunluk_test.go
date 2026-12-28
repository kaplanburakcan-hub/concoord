package ohs

import (
	"testing"
	"time"
)

func TestDurumHesapla(t *testing.T) {
	gun := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	bugun := gun("2026-06-15")
	yil := 12
	bitis := gun("2026-06-14")
	for _, c := range []struct {
		ad   string
		k    *kayit
		ay   *int
		want string
	}{
		{"kayıt yok", nil, &yil, durumEksik},
		{"süresiz", &kayit{tarih: gun("2000-01-01")}, nil, durumTamam},
		{"güncel", &kayit{tarih: gun("2026-01-01")}, &yil, durumTamam},
		{"30 gün içinde", &kayit{tarih: gun("2025-07-15")}, &yil, durumYaklasiyor},
		{"bugün bitiyor", &kayit{tarih: gun("2025-06-15")}, &yil, durumYaklasiyor},
		{"geçmiş", &kayit{tarih: gun("2025-06-14")}, &yil, durumGecmis},
		{"elle bitiş önceliklidir", &kayit{tarih: gun("2026-01-01"), bitis: &bitis}, &yil, durumGecmis},
		{"uygun değil", &kayit{tarih: gun("2026-06-01"), sonuc: "uygun_degil"}, &yil, durumUygunDegil},
	} {
		if got, _ := durumHesapla(c.k, c.ay, bugun); got != c.want {
			t.Errorf("%s: %s, beklenen %s", c.ad, got, c.want)
		}
	}
	if got := ayEkle(gun("2026-01-31"), 1).Format(time.DateOnly); got != "2026-02-28" {
		t.Errorf("ay sonu: %s", got)
	}
}

func TestGerekliMi(t *testing.T) {
	g := Gereklilik{Gorevler: []string{"İskele Kalfası", "KAYNAKÇI"}}
	if !gerekliMi(g, "iskele kalfası") || !gerekliMi(g, "Kaynakçı") || gerekliMi(g, "İşçi") {
		t.Error("görev eşleşmesi hatalı")
	}
	if !gerekliMi(Gereklilik{}, "herhangi") {
		t.Error("boş görev listesi herkesi kapsamalı")
	}
}
