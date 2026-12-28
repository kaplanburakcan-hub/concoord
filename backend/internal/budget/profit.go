package budget

// ComputeWithContract — sözleşme bedeli biliniyorsa müteahhit karı orandan
// değil, bedel eksi diğer her şeyden hesaplanır: genel toplam bedele eşit olur.
// Fark ilk alt kalemsiz G satırına yazılır (yerinde günceller).
func ComputeWithContract(lines []Line, contract *float64) Summary {
	s := Compute(lines)
	if contract == nil || *contract <= 0 {
		return s
	}
	hasChild := map[string]bool{}
	for _, l := range lines {
		if l.ParentCode != "" {
			hasChild[l.ParentCode] = true
		}
	}
	for i := range lines {
		l := &lines[i]
		if l.GroupCode != "G" || l.ParentCode != "" || hasChild[l.LineCode] {
			continue
		}
		cost := s.GrandTotal - s.Profit
		l.Amount = round2(*contract - cost - (s.Profit - l.Amount))
		if l.Kind == "percent" {
			// Oran yalnız bilgidir; sütun 0–100 kabul eder.
			rate := 0.0
			if s.AraToplam > 0 {
				if r := l.Amount / s.AraToplam * 100; r >= 0 && r <= 100 {
					rate = r
				}
			}
			l.RatePct = &rate
		}
		s.Profit = round2(*contract - cost)
		s.GrandTotal = round2(*contract)
		return s
	}
	return s
}
