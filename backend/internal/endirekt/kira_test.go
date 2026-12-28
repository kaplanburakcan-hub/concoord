package endirekt

import (
	"testing"
	"time"
)

func TestKiraTahakkuk(t *testing.T) {
	g := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	aylik := []kira{{g("2026-03-01"), "aylik", 30000}}
	gunluk := []kira{{g("2026-03-01"), "gunluk", 1000}, {g("2026-03-11"), "gunluk", 1500}}
	for _, c := range []struct {
		ad       string
		k        []kira
		bas, son string
		faturali []donem
		want     float64
	}{
		{"aylık tam iki ay", aylik, "2026-03-01", "2026-04-30", nil, 60000},
		{"faturalı ay hesaplanmaz", aylik, "2026-03-01", "2026-04-30", []donem{{g("2026-03-01"), g("2026-03-31")}}, 30000},
		{"günlük ve ücret değişimi", gunluk, "2026-03-09", "2026-03-12", nil, 5000},
		{"bitmiş kiralama", gunluk, "2026-03-09", "2026-03-08", nil, 0},
	} {
		if got := kiraTahakkuk(c.k, g(c.bas), g(c.son), c.faturali); got != c.want {
			t.Errorf("%s: %v, beklenen %v", c.ad, got, c.want)
		}
	}
}
