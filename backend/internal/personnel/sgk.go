package personnel

// SGK alanlarının saf doğrulama ve dönüştürme kuralları.

import (
	"strings"
	"time"
)

// validTC — T.C. kimlik numarasının kontrol hanesi kuralı.
func validTC(s string) bool {
	if len(s) != 11 || s[0] == '0' {
		return false
	}
	var d [11]int
	for i := range d {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		d[i] = int(s[i] - '0')
	}
	tek := d[0] + d[2] + d[4] + d[6] + d[8]
	cift := d[1] + d[3] + d[5] + d[7]
	ilkOn := tek + cift + d[9]
	return ((tek*7-cift)%10+10)%10 == d[9] && ilkOn%10 == d[10]
}

func maskTC(s string) string {
	if len(s) <= 4 {
		return s
	}
	return strings.Repeat("*", len(s)-4) + s[len(s)-4:]
}

// parseTarih — "2006-01-02" ya da "02.01.2006"; boş → "".
func parseTarih(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	for _, layout := range []string{"2006-01-02", "2.1.2006", "2/1/2006"} {
		if t, err := time.Parse(layout, s); err == nil && t.Year() >= 1950 && t.Year() <= 2100 {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// foldTR — Türkçe harf farkı gözetmeden karşılaştırma anahtarı.
func foldTR(s string) string {
	s = strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g",
		"Ü", "u", "ü", "u", "Ö", "o", "ö", "o", "Ç", "c", "ç", "c").Replace(s)
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// ayrilmis — SGK çıkış tarihi gelmişse personel pasiftir.
func ayrilmis(cikis string, bugun time.Time) bool {
	return cikis != "" && cikis <= bugun.Format("2006-01-02")
}
