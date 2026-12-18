package budget

import "math"

// Line — bütçe satırı. Kind "percent" ise tutar, ara toplam (A+B+C) üzerinden
// RatePct ile sunucuda hesaplanır. Kind "amount" ise tutar doğrudan girilir.
type Line struct {
	GroupCode string   `json:"group_code"`
	LineCode  string   `json:"line_code"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	RatePct   *float64 `json:"rate_pct"`
	Amount    float64  `json:"amount"`
	Note      string   `json:"note"`
}

// Summary — PMP grup toplamları.
type Summary struct {
	Direct      float64 `json:"direct"`      // A
	Indirect    float64 `json:"indirect"`    // B
	Central     float64 `json:"central"`     // C
	AraToplam   float64 `json:"ara_toplam"`  // A+B+C (yüzde kalemlerinin tabanı)
	Statutory   float64 `json:"statutory"`   // D
	Reserves    float64 `json:"reserves"`    // E
	Provisional float64 `json:"provisional"` // P (ayrı satır)
	Management  float64 `json:"management"`  // F
	Profit      float64 `json:"profit"`      // G
	GrandTotal  float64 `json:"grand_total"` // ara + D + E + P + F + G
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Compute — yüzde kalemlerinin tutarını hesaplar (yerinde günceller) ve grup
// toplamlarını döndürür. Taban A+B+C'dir; yüzde kalemleri tabana girmez.
func Compute(lines []Line) Summary {
	var s Summary
	for _, l := range lines {
		switch l.GroupCode {
		case "A":
			s.Direct += l.Amount
		case "B":
			s.Indirect += l.Amount
		case "C":
			s.Central += l.Amount
		}
	}
	s.AraToplam = s.Direct + s.Indirect + s.Central
	for i := range lines {
		if lines[i].Kind == "percent" {
			rate := 0.0
			if lines[i].RatePct != nil {
				rate = *lines[i].RatePct
			}
			lines[i].Amount = round2(s.AraToplam * rate / 100)
		}
		l := lines[i]
		switch l.GroupCode {
		case "D":
			s.Statutory += l.Amount
		case "E":
			s.Reserves += l.Amount
		case "P":
			s.Provisional += l.Amount
		case "F":
			s.Management += l.Amount
		case "G":
			s.Profit += l.Amount
		}
	}
	s.Direct, s.Indirect, s.Central = round2(s.Direct), round2(s.Indirect), round2(s.Central)
	s.AraToplam = round2(s.AraToplam)
	s.Statutory, s.Reserves, s.Provisional = round2(s.Statutory), round2(s.Reserves), round2(s.Provisional)
	s.Management, s.Profit = round2(s.Management), round2(s.Profit)
	s.GrandTotal = round2(s.AraToplam + s.Statutory + s.Reserves + s.Provisional + s.Management + s.Profit)
	return s
}
