package endirekt

import (
	"strings"
	"testing"
)

// Şablon projeye yüklenirken benzersizlik kuralına takılıp kalem yutmamalı.
func TestSablonTutarli(t *testing.T) {
	kat := map[string]bool{}
	for _, k := range Kategoriler {
		kat[k.Kod] = true
	}
	gorulen, kullanilan := map[string]bool{}, map[string]bool{}
	for _, s := range sablon {
		if !kat[s.kategori] {
			t.Errorf("tanımsız kategori %q", s.kategori)
		}
		kullanilan[s.kategori] = true
		for _, ad := range s.adlar {
			a := s.kategori + "|" + strings.ToLower(s.bolum) + "|" + strings.ToLower(ad)
			if gorulen[a] {
				t.Errorf("yinelenen kalem %q", a)
			}
			gorulen[a] = true
		}
	}
	for k := range kat {
		if !kullanilan[k] {
			t.Errorf("kalemsiz kategori %q", k)
		}
	}
	t.Logf("%d kalem", len(gorulen))
}
