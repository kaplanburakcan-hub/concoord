// Package estimate — keşif kalemleri + verimlilik normlarından süreli,
// bağımlılıklı bir iş programı öngörüsü üretir. Saf hesap: DB erişimi yok.
//
// Süre = miktar × birim adam-saat ÷ (ekip × günlük saat), iş günü olarak
// yukarı yuvarlanır. Bağımlılıklar imalat aşaması kurallarından gelir ve
// tarihler yer tesliminden ileri doğru hesaplanır. Resmi tatiller sayılmaz.
package estimate

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Item — keşif kalemi.
type Item struct {
	ID       string
	Kategori string
	Tanim    string
	Birim    string
	Miktar   float64
	Tutar    float64
	PozID    string
	PozNo    string // keşifteki poz numarası
}

// Norm — verimlilik normu (birim başına adam-saat).
type Norm struct {
	ID       string  `json:"id"`
	Kategori string  `json:"kategori"`
	Imalat   string  `json:"imalat"`
	Birim    string  `json:"birim"`
	AdamSaat float64 `json:"adam_saat"`
	Source   string  `json:"source"` // kullanici | firma | csb | navfac
	PozNo    string  `json:"poz_no,omitempty"`
	PozOnly  bool    `json:"-"` // yalnız poz numarasıyla eşleşir, adla değil
}

// sourceBonus — ada göre eşleşmede kullanıcının ve firmanın kendi verisi,
// hazır kütüphaneden önce gelir.
var sourceBonus = map[string]float64{"kullanici": 0.3, "firma": 0.2}

// Override — kullanıcının önizlemede değiştirdiği değerler.
// NormID nil → otomatik eşleştirme; "" → eşleştirme yok.
type Override struct {
	NormID    *string  `json:"norm_id,omitempty"`
	UnitHours *float64 `json:"unit_hours,omitempty"` // elle birim adam-saat
	Crew      *int     `json:"crew,omitempty"`
	Days      *int     `json:"days,omitempty"`
}

type Params struct {
	Start       time.Time // yer teslimi; ilk iş günü ertesi gündür
	HoursPerDay float64
	DaysPerWeek int  // 5, 6 veya 7
	NoNorms     bool // hazır normlar uygulanmaz; yalnız elle girilenler
}

type Link struct {
	Pred    string `json:"pred"` // satır kodu
	DepType string `json:"dep_type"`
	Lag     int    `json:"lag"` // iş günü
}

type Row struct {
	ItemID    string  `json:"item_id"`
	Code      string  `json:"code"`
	Kategori  string  `json:"kategori"`
	Name      string  `json:"name"`
	Birim     string  `json:"birim"`
	Miktar    float64 `json:"miktar"`
	Tutar     float64 `json:"tutar"`
	PozID     string  `json:"-"`
	NormID    string  `json:"norm_id"`
	NormName  string  `json:"norm_name"`
	Score     float64 `json:"score"`
	AdamSaat  float64 `json:"adam_saat"`  // toplam
	UnitHours float64 `json:"unit_hours"` // birim başına
	MatchKind string  `json:"match_kind"` // elle | poz | ad | secim | ""
	Source    string  `json:"source"`
	PozNo     string  `json:"poz_no"`
	Crew      int     `json:"crew"`
	Days      int     `json:"days"` // 0 → süre yok, ağa girmez
	Start     string  `json:"start"`
	Finish    string  `json:"finish"`
	Stage     string  `json:"stage"`
	Links     []Link  `json:"links"`
}

type Summary struct {
	Items      int    `json:"items"`
	Matched    int    `json:"matched"`
	NoDuration int    `json:"no_duration"`
	WorkDays   int    `json:"work_days"`
	Finish     string `json:"finish"`
}

type Result struct {
	Rows    []Row   `json:"rows"`
	Summary Summary `json:"summary"`
}

const (
	minScore   = 0.5
	targetDays = 20 // otomatik ekip büyüklüğü bu süreyi hedefler
	minCrew    = 2
	maxCrew    = 40
	maxDays    = 3650

	// projeMinScore — proje normunun poz koduna ek olarak istediği ad benzerliği.
	projeMinScore = 0.8

	// truncatedName — bu uzunluktaki norm adı 300 bayt sınırında kesilmiş sayılır.
	truncatedName = 296
)

// ---------------------------------------------------------------------------
// Eşleştirme
// ---------------------------------------------------------------------------

var trFold = strings.NewReplacer(
	"İ", "i", "I", "i", "ı", "i", "Ç", "c", "ç", "c", "Ğ", "g", "ğ", "g",
	"Ö", "o", "ö", "o", "Ş", "s", "ş", "s", "Ü", "u", "ü", "u", "²", "2", "³", "3",
)

func fold(s string) string { return strings.ToLower(trFold.Replace(s)) }

var synonyms = map[string]string{"demi": "dona", "hafr": "kazi"}

var stopWords = map[string]bool{
	"ve": true, "ile": true, "yapi": true, "isle": true, "isi": true,
	"imal": true, "temi": true, "ahsa": false,
}

// stems — Türkçe ekleri kabaca atmak için ilk 4 harf.
func stems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(fold(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(w) > 4 {
			w = w[:4]
		}
		if v, ok := synonyms[w]; ok {
			w = v
		}
		// "temel" anlamlı bir ayraçtır; "temi" (temini) değildir.
		if len(w) < 2 || stopWords[w] {
			continue
		}
		out[w] = true
	}
	return out
}

// unitFactor — keşif birimini norm birimine çeviren çarpan; uyumsuzsa 0.
func unitFactor(item, norm string) float64 {
	canon := func(u string) string {
		u = strings.TrimSpace(fold(u))
		u = strings.TrimSuffix(u, ".")
		switch u {
		case "m", "mt", "metre", "mtul":
			return "m"
		case "t", "ton":
			return "t"
		case "tk", "takim":
			return "takim"
		case "ad", "adet":
			return "adet"
		}
		return u
	}
	a, b := canon(item), canon(norm)
	switch {
	case a == b && a != "":
		return 1
	case a == "kg" && b == "t":
		return 0.001
	}
	return 0
}

func score(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := 0
	for k := range a {
		if b[k] {
			n++
		}
	}
	return 2 * float64(n) / float64(len(a)+len(b))
}

var numberRe = regexp.MustCompile(`\d+(?:[.,/]\d+)*`)

// sameNumbers — ölçü ve çaplar (1/2" ↔ 11/4") kök benzerliğinde kaybolur; proje
// normunda addaki sayılar da aynı olmalı. 300 baytta kesilmiş norm adında son
// sayı yarım kalabileceği için yalnız öncesi karşılaştırılır.
func sameNumbers(item, norm string) bool {
	nums := func(s string) []string {
		return numberRe.FindAllString(strings.ReplaceAll(fold(s), ",", "."), -1)
	}
	a, b := nums(item), nums(norm)
	if len(norm) >= truncatedName && len(b) <= len(a) {
		b = b[:max(len(b)-1, 0)]
		a = a[:len(b)]
	}
	return slices.Equal(a, b)
}

// match — birimi uyumlu normlar içinde en yüksek skorlu olan (ilk sıradaki).
// opposed — "iç" bir kalem "dış" normuna (ya da tersi) eşleşmemeli.
func opposed(a, b map[string]bool) bool {
	return a["ic"] && b["dis"] || a["dis"] && b["ic"]
}

func match(it Item, norms []Norm) (Norm, float64, bool) {
	// İç cephe işleri normlarda "duvar" adıyla geçer.
	want := stems(strings.ReplaceAll(fold(it.Tanim), "ic cephe", "ic duvar"))
	var best Norm
	bestScore, bestRank := 0.0, 0.0
	for _, n := range norms {
		if n.PozOnly || unitFactor(it.Birim, n.Birim) == 0 || opposed(want, stems(n.Imalat)) {
			continue
		}
		s := score(want, stems(n.Imalat))
		if s >= minScore && s+sourceBonus[n.Source] > bestRank {
			best, bestScore, bestRank = n, s, s+sourceBonus[n.Source]
		}
	}
	return best, bestScore, bestScore >= minScore
}

// matchPoz — poz numarası aynı olan norm; kullanıcının kendi kaydı önce gelir.
func matchPoz(it Item, norms []Norm) (Norm, bool) {
	want := strings.TrimSpace(it.PozNo)
	var best Norm
	found := false
	var proje Norm
	projeScore := 0.0
	for _, n := range norms {
		if want == "" || strings.TrimSpace(n.PozNo) != want || unitFactor(it.Birim, n.Birim) == 0 {
			continue
		}
		// Ada göre kütüphane normları birkaç pozun özetidir; asıl poz kaydı tercih edilir.
		if n.Source == "kullanici" && !n.PozOnly {
			return n, true
		}
		if n.Source == "kullanici" {
			// Proje normu: keşif kodları farklı kalemlerde tekrar edebildiği için
			// ad da tutmalı; aynı kodda adı en yakın olan seçilir.
			if s := score(stems(it.Tanim), stems(n.Imalat)); s >= projeMinScore && s > projeScore && sameNumbers(it.Tanim, n.Imalat) {
				proje, projeScore = n, s
			}
			continue
		}
		if n.PozOnly {
			best, found = n, true
		}
	}
	if projeScore > 0 {
		return proje, true
	}
	return best, found
}

// ---------------------------------------------------------------------------
// Aşamalar ve bağımlılık kuralları
// ---------------------------------------------------------------------------

type rule struct {
	pred    string
	depType string
	lagPct  int // öncül süresinin yüzdesi
	lag     int
}

// stageOrder topolojik sıradadır: her kuralın öncülü daha önce gelir.
var stageOrder = []string{
	"toprak", "grobeton", "temel_yalitim", "temel_kalip", "temel_donati", "temel_beton",
	"perde_yalitim", "ust_kalip", "ust_donati", "ust_beton", "duvar", "cati", "cephe",
	"tesisat", "siva", "sap", "tavan", "kaplama", "dograma", "boya", "dis_saha", "diger",
}

var stageRules = map[string][]rule{
	"grobeton":      {{pred: "toprak", depType: "FS"}},
	"temel_yalitim": {{pred: "grobeton", depType: "FS"}},
	"temel_kalip":   {{pred: "temel_yalitim", depType: "FS"}},
	"temel_donati":  {{pred: "temel_kalip", depType: "SS", lagPct: 50}},
	"temel_beton":   {{pred: "temel_donati", depType: "FS"}},
	"perde_yalitim": {{pred: "temel_beton", depType: "FS"}},
	"ust_kalip":     {{pred: "temel_beton", depType: "FS"}},
	"ust_donati":    {{pred: "ust_kalip", depType: "SS", lagPct: 25}},
	"ust_beton":     {{pred: "ust_donati", depType: "SS", lagPct: 25}, {pred: "ust_donati", depType: "FF", lag: 1}},
	"duvar":         {{pred: "ust_beton", depType: "FS"}},
	"cati":          {{pred: "ust_beton", depType: "FS"}},
	"cephe":         {{pred: "duvar", depType: "FS"}},
	"tesisat":       {{pred: "duvar", depType: "SS", lagPct: 50}},
	"siva":          {{pred: "duvar", depType: "FS"}},
	"sap":           {{pred: "siva", depType: "FS"}, {pred: "tesisat", depType: "FS"}},
	"tavan":         {{pred: "sap", depType: "FS"}},
	"kaplama":       {{pred: "sap", depType: "FS"}},
	"dograma":       {{pred: "kaplama", depType: "FS"}},
	"boya":          {{pred: "tavan", depType: "FS"}, {pred: "kaplama", depType: "FS"}},
	"dis_saha":      {{pred: "cephe", depType: "FS"}},
	"diger":         {{pred: "ust_beton", depType: "FS"}},
}

// stageOf — metindeki anahtar köklerden imalat aşaması; bulunamazsa kategoriden.
func stageOf(tanim, normName, kategori string) string {
	s := fold(tanim + " " + normName)
	has := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(s, k) {
				return true
			}
		}
		return false
	}
	temel := has("temel") && !has("temel alti")
	switch {
	case has("kazi", "hafriyat", "dolgu", "tesviyesi", "iksa", "fore kazik", "drenaj") && !has("cakil ve seperator"):
		return "toprak"
	case has("grobeton", "gro beton"):
		return "grobeton"
	case has("perde") && has("yalit", "membran", "xps", "koruma"):
		return "perde_yalitim"
	case temel && has("yalit", "membran"), has("koruma betonu", "kece"):
		return "temel_yalitim"
	case temel && has("kalib", "kalip"):
		return "temel_kalip"
	case temel && has("donati", "demir"):
		return "temel_donati"
	case temel && has("beton"):
		return "temel_beton"
	case has("boya"):
		return "boya"
	case has("asmatavan", "asma tavan", "tavan"):
		return "tavan"
	case has("cati", "teras", "harpusta"):
		return "cati"
	case has("cephe", "mantolama", "dis siva"):
		return "cephe"
	case has("kalib", "kalip"):
		return "ust_kalip"
	case has("donati", "insaat demiri", "nervurlu"):
		return "ust_donati"
	case has("sap", "tesviye betonu", "egim betonu", "self level", "yuzey sert"):
		return "sap"
	case has("gazbeton", "duvar orul", "tugla", "lento", "alcipan duvar", "ic duvar", "dis duvar", "bims"):
		return "duvar"
	case has("siva"):
		return "siva"
	case has("seramik", "parke", "laminant", "pvc", "karo", "dogaltas", "hali", "epoksi", "yuk. doseme", "yukseltilmis"):
		return "kaplama"
	case has("kapi", "pencere", "dograma", "korkuluk", "denizlik", "supurgelik", "cam bolme"):
		return "dograma"
	case has("peyzaj", "asfalt", "bordur", "plentmiks", "binder", "asinma", "cimlendirme", "cevre duvari"):
		return "dis_saha"
	case has("beton"):
		return "ust_beton"
	}
	switch fold(kategori) {
	case "mekanik", "elektrik":
		return "tesisat"
	case "cephe":
		return "cephe"
	case "cati":
		return "cati"
	case "peyzaj":
		return "dis_saha"
	}
	return "diger"
}

// ---------------------------------------------------------------------------
// Hesap
// ---------------------------------------------------------------------------

// Build — satırları üretir, bağımlılıkları kurar ve tarihleri hesaplar.
// items çağıranın verdiği sırayı korur; kategori grupları ilk görülme sırasıdır.
func Build(items []Item, norms []Norm, ov map[string]Override, p Params) Result {
	if p.HoursPerDay <= 0 {
		p.HoursPerDay = 9
	}
	if p.DaysPerWeek < 5 || p.DaysPerWeek > 7 {
		p.DaysPerWeek = 6
	}
	normByID := map[string]Norm{}
	for _, n := range norms {
		normByID[n.ID] = n
	}

	res := Result{Rows: make([]Row, 0, len(items))}
	catNo := map[string]int{}
	catCount := map[string]int{}
	for _, it := range items {
		if _, ok := catNo[it.Kategori]; !ok {
			catNo[it.Kategori] = len(catNo) + 1
		}
		catCount[it.Kategori]++
		r := Row{
			ItemID: it.ID, Code: strconv.Itoa(catNo[it.Kategori]) + "." + strconv.Itoa(catCount[it.Kategori]),
			Kategori: it.Kategori, Name: it.Tanim, Birim: it.Birim, Miktar: it.Miktar,
			Tutar: it.Tutar, PozID: it.PozID, Links: []Link{},
		}
		o := ov[it.ID]
		var norm Norm
		var ok bool
		r.PozNo = it.PozNo
		switch {
		case o.UnitHours != nil && *o.UnitHours > 0:
			r.UnitHours = *o.UnitHours
			r.AdamSaat = it.Miktar * r.UnitHours
			r.MatchKind, r.Source, r.Score = "elle", "elle", 1
			res.Summary.Matched++
		case o.NormID != nil:
			norm, ok = normByID[*o.NormID]
			ok = ok && unitFactor(it.Birim, norm.Birim) > 0
			if ok {
				r.Score, r.MatchKind = 1, "secim"
			}
		case !p.NoNorms:
			if norm, ok = matchPoz(it, norms); ok {
				r.Score, r.MatchKind = 1, "poz"
			} else if norm, r.Score, ok = match(it, norms); ok {
				r.MatchKind = "ad"
			}
		}
		if ok {
			r.NormID, r.NormName, r.Source = norm.ID, norm.Imalat, norm.Source
			r.UnitHours = unitFactor(it.Birim, norm.Birim) * norm.AdamSaat
			r.AdamSaat = it.Miktar * r.UnitHours
			res.Summary.Matched++
		}
		r.Stage = stageOf(it.Tanim, r.NormName, it.Kategori)

		if o.Crew != nil && *o.Crew > 0 {
			r.Crew = *o.Crew
		} else if r.AdamSaat > 0 {
			c := int(math.Ceil(r.AdamSaat / (p.HoursPerDay * targetDays)))
			r.Crew = min(max(c, minCrew), maxCrew)
		}
		switch {
		case o.Days != nil && *o.Days > 0:
			r.Days = min(*o.Days, maxDays)
		case r.AdamSaat > 0 && r.Crew > 0:
			d := int(math.Ceil(r.AdamSaat/(float64(r.Crew)*p.HoursPerDay) - 1e-9))
			r.Days = min(max(d, 1), maxDays)
		default:
			res.Summary.NoDuration++
		}
		res.Rows = append(res.Rows, r)
	}
	res.Summary.Items = len(res.Rows)
	schedule(&res, p)
	return res
}

// reduce — başka bir öncülün zaten gerisinde kalan (dolaylı) öncülleri atar.
func reduce(rules []rule) []rule {
	var behind func(a, b string) bool
	behind = func(a, b string) bool {
		for _, r := range stageRules[b] {
			if r.pred == a || behind(a, r.pred) {
				return true
			}
		}
		return false
	}
	var out []rule
	for _, x := range rules {
		redundant := false
		for _, y := range rules {
			redundant = redundant || behind(x.pred, y.pred)
		}
		if !redundant {
			out = append(out, x)
		}
	}
	return out
}

// schedule — aşama kurallarını uygular ve iş günü bazında ileri geçiş yapar.
func schedule(res *Result, p Params) {
	byStage := map[string][]int{}
	for i, r := range res.Rows {
		if r.Days > 0 {
			byStage[r.Stage] = append(byStage[r.Stage], i)
		}
	}

	// Aşamada kalem yoksa onun öncülleri devralınır.
	var resolve func(ru rule, seen map[string]bool) []rule
	resolve = func(ru rule, seen map[string]bool) []rule {
		if len(byStage[ru.pred]) > 0 {
			return []rule{ru}
		}
		var out []rule
		for _, up := range stageRules[ru.pred] {
			if seen[up.pred] {
				continue
			}
			seen[up.pred] = true
			out = append(out, resolve(rule{pred: up.pred, depType: "FS"}, seen)...)
		}
		return out
	}

	es := make([]int, len(res.Rows))
	ef := make([]int, len(res.Rows)) // bitişten sonraki iş günü
	end := 0
	for _, stage := range stageOrder {
		rows := byStage[stage]
		if len(rows) == 0 {
			continue
		}
		var rules []rule
		seen := map[string]bool{}
		for _, ru := range stageRules[stage] {
			for _, x := range resolve(ru, seen) {
				dup := false
				for _, have := range rules {
					dup = dup || (have.pred == x.pred && have.depType == x.depType)
				}
				if !dup {
					rules = append(rules, x)
				}
			}
		}
		rules = reduce(rules)
		for _, i := range rows {
			r := &res.Rows[i]
			start := 0
			for _, ru := range rules {
				// Öncül aşamada birden çok kalem varsa en kritik (en geç) olan bağlanır.
				best, bestStart, bestLag := -1, 0, 0
				for _, j := range byStage[ru.pred] {
					lag := ru.lag + int(math.Round(float64(ru.lagPct)*float64(res.Rows[j].Days)/100))
					var s int
					switch ru.depType {
					case "SS":
						s = es[j] + lag
					case "FF":
						s = ef[j] + lag - r.Days
					default:
						s = ef[j] + lag
					}
					if best < 0 || s > bestStart {
						best, bestStart, bestLag = j, s, lag
					}
				}
				if best >= 0 {
					r.Links = append(r.Links, Link{Pred: res.Rows[best].Code, DepType: ru.depType, Lag: bestLag})
					start = max(start, bestStart)
				}
			}
			es[i], ef[i] = start, start+r.Days
			end = max(end, ef[i])
		}
	}

	dates := workDates(p, end)
	for i := range res.Rows {
		if res.Rows[i].Days > 0 {
			res.Rows[i].Start = dates[es[i]]
			res.Rows[i].Finish = dates[ef[i]-1]
		}
	}
	res.Summary.WorkDays = end
	if end > 0 {
		res.Summary.Finish = dates[end-1]
	}
	sort.SliceStable(res.Rows, func(i, j int) bool { return codeLess(res.Rows[i].Code, res.Rows[j].Code) })
}

func codeLess(a, b string) bool {
	pa, pb := strings.SplitN(a, ".", 2), strings.SplitN(b, ".", 2)
	for k := 0; k < 2; k++ {
		x, _ := strconv.Atoi(pa[k])
		y, _ := strconv.Atoi(pb[k])
		if x != y {
			return x < y
		}
	}
	return false
}

// workDates — Start'tan sonraki ilk n iş günü. 6 gün: Pazar tatil; 5 gün:
// hafta sonu tatil.
func workDates(p Params, n int) []string {
	out := make([]string, 0, n)
	d := p.Start
	for len(out) < n {
		d = d.AddDate(0, 0, 1)
		wd := d.Weekday()
		if p.DaysPerWeek < 7 && wd == time.Sunday || p.DaysPerWeek == 5 && wd == time.Saturday {
			continue
		}
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}
