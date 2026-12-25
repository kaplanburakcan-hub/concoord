package estimate

import (
	"testing"
	"time"
)

func TestMatchingOrder(t *testing.T) {
	norms := []Norm{
		{ID: "lib", Imalat: "Seramik yer karosu kaplaması", Birim: "m2", AdamSaat: 1.1, Source: "csb"},
		{ID: "own", Imalat: "Seramik yer kaplaması", Birim: "m2", AdamSaat: 0.8, Source: "firma"},
		{ID: "poz:15.375.1002", Imalat: "15.375.1002 · analiz", Birim: "m2", AdamSaat: 1.3, Source: "csb", PozNo: "15.375.1002", PozOnly: true},
	}
	items := []Item{
		{ID: "a", Kategori: "İnce", Tanim: "Seramik yer karosu kaplaması", Birim: "m²", Miktar: 100},
		{ID: "b", Kategori: "İnce", Tanim: "Başka ad", PozNo: "15.375.1002", Birim: "m²", Miktar: 100},
	}
	p := Params{Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC), HoursPerDay: 9, DaysPerWeek: 6}
	row := func(res Result, id string) Row {
		for _, r := range res.Rows {
			if r.ItemID == id {
				return r
			}
		}
		t.Fatalf("satır yok: %s", id)
		return Row{}
	}

	res := Build(items, norms, nil, p)
	if r := row(res, "a"); r.NormID != "own" || r.MatchKind != "ad" {
		t.Errorf("firma normu öncelikli olmalı: %s %s", r.NormID, r.MatchKind)
	}
	if r := row(res, "b"); r.NormID != "poz:15.375.1002" || r.MatchKind != "poz" || r.AdamSaat != 130 {
		t.Errorf("poz eşleşmesi: %s %s %v", r.NormID, r.MatchKind, r.AdamSaat)
	}

	v := 2.0
	p.NoNorms = true
	res = Build(items, norms, map[string]Override{"a": {UnitHours: &v}}, p)
	if r := row(res, "a"); r.MatchKind != "elle" || r.AdamSaat != 200 {
		t.Errorf("elle girilen değer: %s %v", r.MatchKind, r.AdamSaat)
	}
	if r := row(res, "b"); r.NormID != "" || r.Days != 0 {
		t.Errorf("hazır normlar kapalıyken eşleşme olmamalı: %s %d", r.NormID, r.Days)
	}
}
