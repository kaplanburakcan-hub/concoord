package budget

import (
	"regexp"
	"strings"
)

var codeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,19}$`)

const (
	maxLines   = 300
	maxNameLen = 200
	maxNoteLen = 500
)

// Validate — gönderilen tam bütçe listesini denetler. Hata yoksa boş harita döner.
// Kurallar:
//   - Her satırın kodu benzersiz ve biçimi geçerli olmalı; grubu bilinen ana gruplardan biri olmalı.
//   - Her ana grupta (A,B,C,D,E,F,G,P) en az bir kalem bulunmalı; kalem silinebilir ama grup boşalamaz.
//   - Alt kalem yalnızca tutar tipinde ve üst kalemiyle aynı grupta olabilir; alt kalemin de alt kalemi olamaz.
//   - Yüzde kalemi alt kalem olamaz ve alt kalemi olan bir kalem yüzde olamaz.
func Validate(lines []Line) map[string]string {
	errs := map[string]string{}
	if len(lines) == 0 {
		errs["lines"] = "en az bir kalem gerekli"
		return errs
	}
	if len(lines) > maxLines {
		errs["lines"] = "en fazla 300 kalem"
		return errs
	}
	groupOK := map[string]bool{}
	for _, g := range MainGroups {
		groupOK[g] = true
	}
	byCode := map[string]Line{}
	for _, l := range lines {
		if _, dup := byCode[l.LineCode]; dup {
			errs[l.LineCode] = "kod tekrarlanamaz"
			continue
		}
		byCode[l.LineCode] = l
	}
	covered := map[string]bool{}
	for _, l := range lines {
		key := l.LineCode
		if !codeRe.MatchString(l.LineCode) {
			errs[key] = "kod geçersiz (harf ile başlamalı, en fazla 20 karakter)"
			continue
		}
		if !groupOK[l.GroupCode] {
			errs[key] = "geçersiz ana grup"
			continue
		}
		if name := strings.TrimSpace(l.Name); name == "" {
			errs[key] = "ad zorunlu"
			continue
		} else if len([]rune(name)) > maxNameLen {
			errs[key] = "ad en fazla 200 karakter"
			continue
		}
		if len([]rune(l.Note)) > maxNoteLen {
			errs[key] = "not en fazla 500 karakter"
			continue
		}
		if l.Kind != "amount" && l.Kind != "percent" {
			errs[key] = "geçersiz kalem tipi"
			continue
		}
		if l.Kind == "percent" {
			if l.RatePct == nil || *l.RatePct < 0 || *l.RatePct > 100 {
				errs[key] = "oran 0–100 arasında olmalı"
				continue
			}
			if l.ParentCode != "" {
				errs[key] = "yüzde kalemi alt kalem olamaz"
				continue
			}
		} else if l.Amount < 0 {
			errs[key] = "negatif olamaz"
			continue
		}
		if l.ParentCode != "" {
			parent, ok := byCode[l.ParentCode]
			switch {
			case !ok:
				errs[key] = "üst kalem bulunamadı"
				continue
			case parent.ParentCode != "":
				errs[key] = "alt kalemin alt kalemi olamaz"
				continue
			case parent.GroupCode != l.GroupCode:
				errs[key] = "alt kalem üst kalemle aynı grupta olmalı"
				continue
			case parent.Kind != "amount":
				errs[key] = "yüzde kalemine alt kalem eklenemez"
				continue
			}
		}
		covered[l.GroupCode] = true
	}
	// Üst kalemler: alt kalemi olan kalem yüzde olamaz.
	for _, l := range lines {
		if l.ParentCode == "" {
			continue
		}
		if parent, ok := byCode[l.ParentCode]; ok && parent.Kind == "percent" {
			errs[l.ParentCode] = "yüzde kalemine alt kalem eklenemez"
		}
	}
	for _, g := range MainGroups {
		if !covered[g] {
			errs["group_"+g] = "ana grup " + g + " boş bırakılamaz; en az bir kalem olmalı"
		}
	}
	return errs
}
