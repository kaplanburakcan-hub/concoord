package budget

import (
	"math"
	"testing"
)

// Excel'deki (Genel Gider Özet) değerlerle birebir: toplam 780.371.102,60.
func TestComputeMatchesExcel(t *testing.T) {
	lines := TemplateLines()
	set := map[string]float64{
		"A1": 230008093.88, "A2": 68957021.88, "A5": 180000000, "A6": 175000000,
		"A7": 27889527.32, "A8": 12463444.20,
		"B1": 9219900, "B2": 14677999.86, "B3": 5166500, "B4": 1419937.35,
		"B5": 699000, "B7": 150000,
		"C1": 3000000,
	}
	for i := range lines {
		if v, ok := set[lines[i].LineCode]; ok {
			lines[i].Amount = v
		}
	}
	s := Compute(lines)
	check := func(name string, got, want float64) {
		if math.Abs(got-want) > 0.05 {
			t.Errorf("%s: got %.2f want %.2f", name, got, want)
		}
	}
	check("direct", s.Direct, 694318087.28)
	check("indirect", s.Indirect, 31333337.21)
	check("ara", s.AraToplam, 728651424.49)
	check("statutory", s.Statutory, 15287106.89)
	check("profit", s.Profit, 36432571.22)
	check("grand", s.GrandTotal, 780371102.60)
}

func TestMergeRejectsUnknownAndKeepsAllGroups(t *testing.T) {
	out, unknown := Merge([]Line{{LineCode: "ZZ9", Amount: 5}, {LineCode: "A1", Amount: 10}})
	if len(unknown) != 1 || unknown[0] != "ZZ9" {
		t.Fatalf("bilinmeyen kod yakalanmadı: %v", unknown)
	}
	if len(out) != len(TemplateLines()) {
		t.Fatalf("şablondaki tüm satırlar dönmeli")
	}
}

// Provizyonel kalem tabana girer: müteahhit karı (%5) A+B+C+P üzerinden hesaplanır;
// genel toplamda P bir kez yer alır.
func TestProvisionalIncludedInPercentBase(t *testing.T) {
	lines := TemplateLines()
	for i := range lines {
		switch lines[i].LineCode {
		case "C1":
			lines[i].Amount = 1000
		case "P1":
			lines[i].Amount = 1000
		}
	}
	s := Compute(lines)
	if s.AraToplam != 2000 {
		t.Fatalf("taban 2000 olmalı, %v", s.AraToplam)
	}
	if s.Profit != 100 {
		t.Fatalf("müteahhit karı %%5 of 2000 = 100 olmalı, %v", s.Profit)
	}
	if s.GrandTotal != round2(2000+s.Statutory+s.Reserves+s.Management+s.Profit) {
		t.Fatalf("genel toplam P'yi ikinci kez saymamalı: %v", s.GrandTotal)
	}
}
