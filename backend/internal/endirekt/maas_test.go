package endirekt

import (
	"testing"
	"time"
)

func TestTahakkuk(t *testing.T) {
	g := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	u := []ucret{{g("2026-03-01"), 31000}, {g("2026-04-01"), 60000}}
	for _, c := range []struct {
		ad, bas, son string
		katsayi      float64
		want         float64
	}{
		{"tam ay", "2026-03-01", "2026-03-31", 1, 31000},
		{"yarım başlangıç", "2026-03-22", "2026-03-31", 1, 10000},
		{"zam sonraki aydan", "2026-03-01", "2026-04-30", 1, 91000},
		{"ilk kayıttan önce ilk maaş", "2026-01-01", "2026-01-31", 1, 31000},
		{"işveren katsayısı", "2026-04-01", "2026-04-30", 1.225, 73500},
		{"henüz başlamadı", "2026-05-02", "2026-05-01", 1, 0},
	} {
		if got := tahakkuk(u, g(c.bas), g(c.son), c.katsayi); got != c.want {
			t.Errorf("%s: %v, beklenen %v", c.ad, got, c.want)
		}
	}
	if got := tahakkuk(nil, g("2026-01-01"), g("2026-01-31"), 1); got != 0 {
		t.Errorf("maaşsız: %v", got)
	}
}
