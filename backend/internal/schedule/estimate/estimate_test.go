package estimate

import (
	"testing"
	"time"
)

var testNorms = []Norm{
	{ID: "kazi", Imalat: "Kazı İşleri", Birim: "m3", AdamSaat: 0.065},
	{ID: "gro", Imalat: "Grobeton", Birim: "m3", AdamSaat: 0.58},
	{ID: "tbeton", Imalat: "Temel Betonu", Birim: "m3", AdamSaat: 0.9},
	{ID: "tdonati", Imalat: "Temel Donatısı", Birim: "t", AdamSaat: 18},
	{ID: "gaz", Imalat: "İç Gazbeton", Birim: "m2", AdamSaat: 1.1},
}

func build(items []Item, ov map[string]Override) Result {
	// 2027-01-04 Pazartesi.
	return Build(items, testNorms, ov, Params{Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC), HoursPerDay: 9, DaysPerWeek: 6})
}

func byID(r Result, id string) Row {
	for _, row := range r.Rows {
		if row.ItemID == id {
			return row
		}
	}
	return Row{}
}

func intp(v int) *int { return &v }

func TestMatchRequiresCompatibleUnitAndConvertsKg(t *testing.T) {
	r := build([]Item{
		{ID: "a", Kategori: "Betonarme", Tanim: "Temel demiri", Birim: "kg", Miktar: 9000},
		{ID: "b", Kategori: "Betonarme", Tanim: "Temel betonu C30/37", Birim: "adet", Miktar: 10},
	}, nil)
	a := byID(r, "a")
	if a.NormID != "tdonati" || a.AdamSaat < 161.9 || a.AdamSaat > 162.1 {
		t.Fatalf("demir→donatı, kg→t bekleniyor: %+v", a)
	}
	if b := byID(r, "b"); b.NormID != "" || b.Days != 0 || b.Start != "" {
		t.Fatalf("birim uyumsuzsa eşleşmemeli ve tarih verilmemeli: %+v", b)
	}
	if r.Summary.Matched != 1 || r.Summary.NoDuration != 1 {
		t.Fatalf("özet: %+v", r.Summary)
	}
}

func TestDurationAndChainSkipSundays(t *testing.T) {
	// Aşama sırası girdi sırasından bağımsız olmalı.
	r := build([]Item{
		{ID: "gro", Kategori: "Betonarme", Tanim: "Grobeton", Birim: "m3", Miktar: 100},
		{ID: "kazi", Kategori: "Betonarme", Tanim: "Kazı işleri", Birim: "m3", Miktar: 5000},
	}, map[string]Override{"kazi": {Crew: intp(6)}, "gro": {Days: intp(2)}})
	k, g := byID(r, "kazi"), byID(r, "gro")
	// 5000×0.065 = 325 a-s; 6 kişi × 9 sa = 54 → 7 iş günü: 5–12 Ocak (10 Pazar).
	if k.Days != 7 || k.Start != "2027-01-05" || k.Finish != "2027-01-12" {
		t.Fatalf("kazı: %+v", k)
	}
	if g.Start != "2027-01-13" || g.Finish != "2027-01-14" {
		t.Fatalf("grobeton kazıdan sonra başlamalı: %+v", g)
	}
	if len(g.Links) != 1 || g.Links[0].Pred != k.Code || g.Links[0].DepType != "FS" {
		t.Fatalf("bağlantı: %+v", g.Links)
	}
}

func TestMissingStagesAreBridgedAndOverrideNormCanBeCleared(t *testing.T) {
	none := ""
	r := build([]Item{
		{ID: "kazi", Kategori: "Betonarme", Tanim: "Kazı işleri", Birim: "m3", Miktar: 100},
		{ID: "duvar", Kategori: "Mimari", Tanim: "İç gazbeton duvar", Birim: "m2", Miktar: 500},
		{ID: "x", Kategori: "Mimari", Tanim: "Grobeton", Birim: "m3", Miktar: 10},
	}, map[string]Override{"x": {NormID: &none}})
	d := byID(r, "duvar")
	if len(d.Links) != 1 || d.Links[0].Pred != byID(r, "kazi").Code {
		t.Fatalf("ara aşamalar boşken duvar kazıya bağlanmalı: %+v", d.Links)
	}
	if x := byID(r, "x"); x.NormID != "" || x.Days != 0 {
		t.Fatalf("norm temizlenebilmeli: %+v", x)
	}
}

func TestInteriorNeverMatchesExteriorNorm(t *testing.T) {
	norms := []Norm{
		{ID: "dis", Imalat: "Dış Cephe Boya", Birim: "m2", AdamSaat: 0.2},
		{ID: "ic", Imalat: "Boya Yapılması - Duvar", Birim: "m2", AdamSaat: 0.3},
	}
	r := Build([]Item{{ID: "a", Kategori: "Mimari", Tanim: "İç cephe boyası", Birim: "m2", Miktar: 100}}, norms, nil,
		Params{Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)})
	if got := r.Rows[0].NormID; got != "ic" {
		t.Fatalf("iç cephe boyası duvar boyasına eşleşmeli, gelen %q", got)
	}
}

func TestIndirectPredecessorsAreDropped(t *testing.T) {
	r := build([]Item{
		{ID: "d", Kategori: "Mimari", Tanim: "İç gazbeton duvar", Birim: "m2", Miktar: 500},
		{ID: "s", Kategori: "Mimari", Tanim: "Kaba sıva", Birim: "m2", Miktar: 500},
		{ID: "k", Kategori: "Mimari", Tanim: "Seramik döşeme", Birim: "m2", Miktar: 500},
		{ID: "b", Kategori: "Mimari", Tanim: "Tavan boyası", Birim: "m2", Miktar: 500},
		{ID: "b2", Kategori: "Mimari", Tanim: "Duvar boyası", Birim: "m2", Miktar: 500},
	}, map[string]Override{"d": {Days: intp(5)}, "s": {Days: intp(5)}, "k": {Days: intp(5)}, "b2": {Days: intp(5)}})
	l := byID(r, "b2").Links
	if len(l) != 1 || l[0].Pred != byID(r, "k").Code {
		t.Fatalf("boyanın tek öncülü kaplama olmalı: %+v", l)
	}
}
