// Package importer — dış kaynaklı (Excel) iş programını okur, doğrular ve
// kaydedilecek bir taslağa çevirir. Bu paket veritabanına YAZMAZ: önizleme
// ve doğrulama için saf fonksiyonlardan oluşur; kayıt ayrı bir adımdır.
//
// Girdi biçimi: "İş Programı" adlı sayfa; başlık satırında en az "Kod" ve
// "Faaliyet" sütunları bulunur. Kod'u olmayan, yalnızca A sütununda metin
// bulunan satırlar faz (bölüm) başlığı sayılır. Öncüller sütunu
// "FBA BB+2, [PDA1 BB]" biçimindedir: BB = bitiş→başlama (FS), BaBa =
// başlama→başlama (SS), +n/-n gün gecikme; köşeli parantez ise ekip/kalıp
// sırası (kaynak bağlantısı) anlamına gelir.
package importer

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ipks/ipks/backend/internal/tabular"
)

// SheetName — önce bu sayfa aranır; bulunamazsa dosyanın ilk sayfası okunur.
const SheetName = "İş Programı"

const (
	LevelError   = "error"
	LevelWarning = "warning"
)

// Bağlantı türleri (kind).
const (
	KindLogic    = "logic"
	KindResource = "resource"
)

var codeRe = regexp.MustCompile(`^[\p{L}\p{N}._-]{1,20}$`)

// linkRe — "FBA BB+2" / "PKA6 BaBa-1" / "H1 BB". Gecikme sayı ya da metin olabilir;
// metin gecikmeler (ör. "söküm") doğrulamada hata olarak raporlanır.
var linkRe = regexp.MustCompile(`^([^\s\[\]]+)\s+(BB|BaBa|BiBi)\s*(?:([+-])\s*(\S+))?$`)

type Link struct {
	Pred    string   `json:"pred"`
	DepType string   `json:"dep_type"` // FS | SS | FF
	Lag     int      `json:"lag_days"`
	LagPct  *float64 `json:"lag_percent,omitempty"` // öncül süresinin yüzdesi (ör. %35); lag_days yerine hesaplanır
	Kind    string   `json:"kind"`                  // logic | resource
	Raw     string   `json:"raw"`
	// Redundant — aynı çiftte mantık bağlantısıyla aynı olan kaynak bağlantısı; kaydedilmez.
	Redundant bool `json:"redundant,omitempty"`
}

type Activity struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Phase         string   `json:"phase"`
	Zone          string   `json:"zone,omitempty"`
	Quantity      *float64 `json:"quantity,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	Productivity  *float64 `json:"base_productivity,omitempty"`
	CrewSize      *int     `json:"crew_size,omitempty"`
	DurationDays  *int     `json:"duration_days,omitempty"`
	StartDay      *int     `json:"start_day,omitempty"`
	FinishDay     *int     `json:"finish_day,omitempty"`
	PlannedStart  string   `json:"planned_start,omitempty"`
	PlannedFinish string   `json:"planned_finish,omitempty"`
	Team          string   `json:"team,omitempty"`
	Type          string   `json:"type,omitempty"`
	Cost          *float64 `json:"cost,omitempty"`
	Links         []Link   `json:"links"`
	// PozID — keşiften üretilen faaliyet bir poza bağlıysa (ilerleme hakedişten).
	PozID string `json:"-"`
}

type Issue struct {
	Code    string `json:"code,omitempty"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type Summary struct {
	Activities       int    `json:"activities"`
	Phases           int    `json:"phases"`
	LogicLinks       int    `json:"logic_links"`
	ResourceLinks    int    `json:"resource_links"`
	ProjectFinishDay int    `json:"project_finish_day"`
	ProjectFinish    string `json:"project_finish,omitempty"`
	Errors           int    `json:"errors"`
	Warnings         int    `json:"warnings"`
}

type Plan struct {
	// Replace — mevcut iş programı aynı işlemde silinip yerine yazılır.
	Replace bool `json:"-"`
	// Source — audit kaydındaki kaynak; boşsa Excel içe aktarma.
	Source     string     `json:"-"`
	Activities []Activity `json:"activities"`
	Issues     []Issue    `json:"issues"`
	Summary    Summary    `json:"summary"`
}

// header — başlık adı (boşluk normalize edilmiş, küçük harf) → sütun indeksi.
type columns map[string]int

// fieldPrefixes — iç alan adı → başlığın başladığı metinler. Başlıklar Excel'de
// "Süre\n(gün)" gibi satır sonu içerdiği için önek eşleşmesi kullanılır.
var fieldPrefixes = map[string][]string{
	"faaliyet": {"faaliyet"},
	"bolge":    {"bölge"},
	"miktar":   {"miktar"},
	"birim":    {"birim"},
	"verim":    {"baz verim"},
	"kisi":     {"kişi"},
	"sure":     {"süre"},
	"bas_gun":  {"başlama günü"},
	"bit_gun":  {"bitiş günü"},
	"bas_tar":  {"başlama tarihi"},
	"bit_tar":  {"bitiş tarihi"},
	"oncul":    {"öncüller"},
	"ekip":     {"ekip"},
	"kesif":    {"keşif bedeli"},
	"tip":      {"tip"},
}

func norm(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func cellAt(cells []string, idx int) string {
	if idx < 0 || idx >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[idx])
}

// findHeader — "Kod" ve "Faaliyet" sütunlarını içeren ilk satırı bulur.
func findHeader(rows tabular.Rows) (int, columns, error) {
	for i, cells := range rows {
		kod, fa := -1, -1
		for j, c := range cells {
			n := norm(c)
			if n == "kod" {
				kod = j
			}
			if strings.HasPrefix(n, "faaliyet") {
				fa = j
			}
		}
		if kod < 0 || fa < 0 {
			continue
		}
		// Eksik isteğe bağlı sütunlar -1 kalır; aksi halde sıfır değeri (A sütunu) okunur.
		cols := columns{"kod": kod}
		for field := range fieldPrefixes {
			cols[field] = -1
		}
		for field, prefixes := range fieldPrefixes {
			for j, c := range cells {
				n := norm(c)
				matched := false
				for _, p := range prefixes {
					if strings.HasPrefix(n, p) {
						matched = true
						break
					}
				}
				if matched {
					if cols[field] < 0 {
						cols[field] = j
					}
					break
				}
			}
		}
		return i, cols, nil
	}
	return -1, nil, fmt.Errorf("başlık satırı bulunamadı: \"Kod\" ve \"Faaliyet\" sütunları olmalı")
}

// excelEpoch — Excel tarih seri numaraları 1899-12-30'dan itibaren sayılır.
var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

func serialToDate(serial float64) string {
	days := int(math.Round(serial))
	if days <= 0 {
		return ""
	}
	return excelEpoch.AddDate(0, 0, days).Format("2006-01-02")
}

func optNum(s string) (*float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	f, ok := tabular.ParseNum(s)
	if !ok {
		return nil, false
	}
	return &f, true
}

func optInt(s string) (*int, bool, bool) {
	f, ok := optNum(s)
	if !ok {
		return nil, false, false
	}
	if f == nil {
		return nil, true, true
	}
	whole := math.Abs(*f-math.Round(*f)) < 1e-9
	v := int(math.Round(*f))
	return &v, whole, true
}

// ParseLinks — "FBA BB+2, [PDA1 BB]" → bağlantılar ve sorunlar. Metin gecikme
// ("söküm") sayıya çevrilmediği için sorun olarak raporlanır.
func ParseLinks(raw string) ([]Link, []string) {
	return parseLinks(raw, nil)
}

// parseLinks — sokumGun verilirse "söküm" metin gecikmesi bu gün sayısı olur.
func parseLinks(raw string, sokumGun *int) ([]Link, []string) {
	var links []Link
	var problems []string
	raw = strings.ReplaceAll(raw, "\n", ",")
	for _, part := range strings.Split(raw, ",") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		kind := KindLogic
		if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
			kind = KindResource
			tok = strings.TrimSpace(tok[1 : len(tok)-1])
		}
		m := linkRe.FindStringSubmatch(tok)
		if m == nil {
			problems = append(problems, fmt.Sprintf("bağlantı çözümlenemedi: %q", strings.TrimSpace(part)))
			continue
		}
		depType := map[string]string{"BB": "FS", "BaBa": "SS", "BiBi": "FF"}[m[2]]
		sign := 1
		if m[3] == "-" {
			sign = -1
		}
		lag := 0
		var lagPct *float64
		if strings.HasPrefix(m[4], "%") {
			// Yüzde gecikme: öncül süresinin yüzdesi (ör. BaBa+%35).
			pct, err := strconv.ParseFloat(strings.TrimPrefix(m[4], "%"), 64)
			if err != nil {
				problems = append(problems, fmt.Sprintf("yüzde gecikme okunamadı: %q (%s)", m[4], strings.TrimSpace(part)))
				continue
			}
			v := float64(sign) * pct
			lagPct = &v
		} else if strings.EqualFold(m[4], "söküm") && sokumGun != nil {
			lag = sign * *sokumGun
		} else if m[4] != "" {
			n, err := strconv.Atoi(m[4])
			if err != nil {
				problems = append(problems, fmt.Sprintf("gecikme sayı değil: %q (%s)", m[4], strings.TrimSpace(part)))
				continue
			}
			lag = sign * n
		}
		links = append(links, Link{Pred: m[1], DepType: depType, Lag: lag, LagPct: lagPct, Kind: kind, Raw: strings.TrimSpace(part)})
	}
	return links, problems
}

// Options — içe aktarma seçenekleri.
type Options struct {
	// SokumGun — "söküm" metin gecikmesinin gün sayısı (R4: döşeme dökümü → iskele sökümü).
	SokumGun *int
	// YerTeslimi — "YYYY-AA-GG". Verilirse planlanan tarihler gün indeksine göre
	// bu tarihten hesaplanır (gün 1 = yer teslimini izleyen gün).
	YerTeslimi *string
}

// Parse — açılmış bir sayfanın satırlarını iş programı taslağına çevirir.
// Başlık bulunamazsa hata döner; diğer sorunlar Plan.Issues içinde raporlanır.
func Parse(rows tabular.Rows) (*Plan, error) {
	return ParseWithOptions(rows, Options{})
}

// ParseWithOptions — Parse ile aynı, ek seçeneklerle.
func ParseWithOptions(rows tabular.Rows, opts Options) (*Plan, error) {
	hdr, cols, err := findHeader(rows)
	if err != nil {
		return nil, err
	}
	plan := &Plan{Activities: []Activity{}, Issues: []Issue{}}
	seen := map[string]bool{}
	phase := ""
	phases := map[string]bool{}

	for _, cells := range rows[hdr+1:] {
		code := cellAt(cells, cols["kod"])
		name := cellAt(cells, cols["faaliyet"])
		if code == "" && name == "" {
			continue
		}
		if name == "" {
			// Faz başlığı: yalnızca A sütununda metin (ör. "1. Hazırlık ve onaylar").
			if !codeRe.MatchString(code) {
				phase = code
			}
			continue
		}
		if code == "" && strings.HasPrefix(strings.ToUpper(name), "TOPLAM") {
			// Keşif toplam satırı (ör. "TOPLAM (kapsam içi)") faaliyet değildir.
			continue
		}
		if code == "" {
			plan.Issues = append(plan.Issues, Issue{Level: LevelError, Message: fmt.Sprintf("kod boş (faaliyet: %s)", name)})
			continue
		}
		if !codeRe.MatchString(code) {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelError, Message: "kod biçimi geçersiz (harf, rakam, . _ - ; en çok 20 karakter)"})
			continue
		}
		if seen[code] {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelError, Message: "aynı kod birden fazla kez var"})
			continue
		}
		seen[code] = true

		a := Activity{Code: code, Name: name, Phase: phase, Zone: cellAt(cells, cols["bolge"]),
			Unit: cellAt(cells, cols["birim"]), Team: cellAt(cells, cols["ekip"]), Type: cellAt(cells, cols["tip"]), Links: []Link{}}
		if phase != "" {
			phases[phase] = true
		}

		numErr := func(label string, ok bool) {
			if !ok {
				plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelError, Message: label + " sayısal değil"})
			}
		}
		var ok bool
		a.Quantity, ok = optNum(cellAt(cells, cols["miktar"]))
		numErr("miktar", ok)
		a.Productivity, ok = optNum(cellAt(cells, cols["verim"]))
		numErr("baz verim", ok)
		a.Cost, ok = optNum(cellAt(cells, cols["kesif"]))
		numErr("keşif bedeli", ok)

		var whole bool
		a.CrewSize, whole, ok = optInt(cellAt(cells, cols["kisi"]))
		numErr("kişi", ok)
		if ok && !whole {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelWarning, Message: "kişi sayısı tam sayı değil"})
		}
		a.DurationDays, whole, ok = optInt(cellAt(cells, cols["sure"]))
		numErr("süre", ok)
		if ok && !whole {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelWarning, Message: "süre tam gün değil"})
		}
		a.StartDay, _, ok = optInt(cellAt(cells, cols["bas_gun"]))
		numErr("başlama günü", ok)
		a.FinishDay, _, ok = optInt(cellAt(cells, cols["bit_gun"]))
		numErr("bitiş günü", ok)
		a.PlannedStart = dateCell(cells, cols["bas_tar"])
		a.PlannedFinish = dateCell(cells, cols["bit_tar"])

		if a.DurationDays == nil {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelWarning, Message: "süre yok"})
		}
		if a.StartDay != nil && a.FinishDay != nil && a.DurationDays != nil {
			if want := *a.FinishDay - *a.StartDay + 1; want != *a.DurationDays {
				plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelWarning,
					Message: fmt.Sprintf("süre (%d) ile başlama-bitiş günleri (%d-%d → %d gün) uyuşmuyor", *a.DurationDays, *a.StartDay, *a.FinishDay, want)})
			}
		}

		links, problems := parseLinks(cellAt(cells, cols["oncul"]), opts.SokumGun)
		a.Links = links
		for _, p := range problems {
			plan.Issues = append(plan.Issues, Issue{Code: code, Level: LevelError, Message: p})
		}
		plan.Activities = append(plan.Activities, a)
	}

	resolvePercentLags(plan)
	if opts.YerTeslimi != nil {
		if err := shiftDates(plan, *opts.YerTeslimi); err != nil {
			return nil, err
		}
	}
	plan.Issues = append(plan.Issues, validateLinks(plan)...)
	plan.Summary = summarize(plan, len(phases))
	return plan, nil
}

func dateCell(cells []string, idx int) string {
	f, ok := optNum(cellAt(cells, idx))
	if !ok || f == nil {
		return ""
	}
	return serialToDate(*f)
}

// validateLinks — bağlantıların hedefi, kendine bağlantı ve döngü kontrolü.
func validateLinks(plan *Plan) []Issue {
	var out []Issue
	known := map[string]bool{}
	for _, a := range plan.Activities {
		known[a.Code] = true
	}
	// 1. geçiş: aynı (öncül, ardıl, bağlantı türü) yalnızca bir kez saklanabilir.
	// Mantık + kaynak sırası aynıysa kaynak bağlantısı gereksizdir (atlanır).
	// Aynı türde iki mantık (ya da iki kaynak) bağlantısı belirsizdir: hata.
	// SS ve FF gibi farklı türler aynı çift için birlikte geçerlidir.
	type seenLink struct {
		act, idx int
		kind     string
	}
	seen := map[string]seenLink{}
	for ai := range plan.Activities {
		a := &plan.Activities[ai]
		for li := range a.Links {
			l := &a.Links[li]
			if !known[l.Pred] {
				out = append(out, Issue{Code: a.Code, Level: LevelError, Message: fmt.Sprintf("öncül kodu bulunamadı: %s", l.Pred)})
				continue
			}
			if l.Pred == a.Code {
				out = append(out, Issue{Code: a.Code, Level: LevelError, Message: "faaliyet kendisine bağlı olamaz"})
				continue
			}
			key := l.Pred + "→" + a.Code + "/" + l.DepType
			prev, dup := seen[key]
			if !dup {
				seen[key] = seenLink{ai, li, l.Kind}
				continue
			}
			switch {
			case prev.kind == KindLogic && l.Kind == KindResource:
				l.Redundant = true
				out = append(out, Issue{Code: a.Code, Level: LevelWarning,
					Message: fmt.Sprintf("kaynak sırası bağlantısı (%s) mantık bağlantısıyla aynı; atlanır", l.Raw)})
			case prev.kind == KindResource && l.Kind == KindLogic:
				p := &plan.Activities[prev.act].Links[prev.idx]
				p.Redundant = true
				out = append(out, Issue{Code: a.Code, Level: LevelWarning,
					Message: fmt.Sprintf("kaynak sırası bağlantısı (%s) mantık bağlantısıyla aynı; atlanır", p.Raw)})
				seen[key] = seenLink{ai, li, l.Kind}
			default:
				out = append(out, Issue{Code: a.Code, Level: LevelError,
					Message: fmt.Sprintf("öncül %s için aynı türde birden fazla bağlantı var (%s)", l.Pred, l.DepType)})
			}
		}
	}

	// 2. geçiş: döngü kontrolü için yalnızca kaydedilecek bağlantılar.
	indeg := map[string]int{}
	succ := map[string][]string{}
	for _, a := range plan.Activities {
		indeg[a.Code] += 0
		for _, l := range a.Links {
			if l.Redundant || !known[l.Pred] || l.Pred == a.Code {
				continue
			}
			indeg[a.Code]++
			succ[l.Pred] = append(succ[l.Pred], a.Code)
		}
	}
	// Kahn: sıfır girişli düğümleri çıkar; kalanlar döngü içinde veya ondan etkilenen.
	var queue []string
	for c, d := range indeg {
		if d == 0 {
			queue = append(queue, c)
		}
	}
	removed := 0
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		removed++
		for _, s := range succ[c] {
			indeg[s]--
			if indeg[s] == 0 {
				queue = append(queue, s)
			}
		}
	}
	if removed < len(indeg) {
		var stuck []string
		for _, a := range plan.Activities {
			if indeg[a.Code] > 0 {
				stuck = append(stuck, a.Code)
			}
		}
		shown := stuck
		if len(shown) > 10 {
			shown = shown[:10]
		}
		out = append(out, Issue{Level: LevelError,
			Message: fmt.Sprintf("döngüsel bağlantı var; etkilenen faaliyetler: %s", strings.Join(shown, ", "))})
	}
	return out
}

func summarize(plan *Plan, phases int) Summary {
	s := Summary{Activities: len(plan.Activities), Phases: phases}
	for _, a := range plan.Activities {
		for _, l := range a.Links {
			if l.Redundant {
				continue
			}
			if l.Kind == KindResource {
				s.ResourceLinks++
			} else {
				s.LogicLinks++
			}
		}
		if a.FinishDay != nil && *a.FinishDay > s.ProjectFinishDay {
			s.ProjectFinishDay = *a.FinishDay
		}
		if a.PlannedFinish != "" && a.PlannedFinish > s.ProjectFinish {
			s.ProjectFinish = a.PlannedFinish
		}
	}
	for _, i := range plan.Issues {
		if i.Level == LevelError {
			s.Errors++
		} else {
			s.Warnings++
		}
	}
	return s
}

// ReadRows — .xlsx ise "İş Programı" sayfasını okur; sayfa yoksa ilk sayfaya
// düşer. .csv dosyaları tabular.Read ile okunur.
func ReadRows(filename string, data []byte) (tabular.Rows, error) {
	if strings.HasSuffix(strings.ToLower(filename), ".xlsx") || (len(data) >= 2 && data[0] == 'P' && data[1] == 'K') {
		if rows, err := tabular.ReadSheet(data, SheetName); err == nil {
			return rows, nil
		}
	}
	return tabular.Read(filename, data)
}

// resolvePercentLags — "BaBa+%35" gibi yüzde gecikmeleri öncülün planlanan süresinin
// yüzdesiyle gün sayısına çevirir (yuvarlama: en yakın tam gün). Öncülün süresi
// yoksa yüzde çevrilemez ve hata olur.
func resolvePercentLags(plan *Plan) {
	dur := map[string]*int{}
	for _, a := range plan.Activities {
		dur[a.Code] = a.DurationDays
	}
	for ai := range plan.Activities {
		a := &plan.Activities[ai]
		for li := range a.Links {
			l := &a.Links[li]
			if l.LagPct == nil {
				continue
			}
			pd := dur[l.Pred]
			if pd == nil {
				plan.Issues = append(plan.Issues, Issue{Code: a.Code, Level: LevelError,
					Message: fmt.Sprintf("yüzde gecikme (%s) için öncül süresi yok", l.Raw)})
				continue
			}
			days := int(math.Round(*l.LagPct / 100 * float64(*pd)))
			plan.Issues = append(plan.Issues, Issue{Code: a.Code, Level: LevelWarning,
				Message: fmt.Sprintf("yüzde gecikme (%s): öncül süresi %d gün → %d gün", l.Raw, *pd, days)})
			l.Lag = days
			l.LagPct = nil
		}
	}
}

// shiftDates — planlanan tarihleri yer teslimi tarihine göre yeniden hesaplar.
// Gün indeksi kaynağı olmayan faaliyetlerin tarihi boşaltılır (yer tutucu tarih kalmasın).
func shiftDates(plan *Plan, yerTeslimi string) error {
	base, err := time.Parse("2006-01-02", yerTeslimi)
	if err != nil {
		return fmt.Errorf("yer teslimi tarihi geçersiz (YYYY-AA-GG bekleniyor): %s", yerTeslimi)
	}
	for i := range plan.Activities {
		a := &plan.Activities[i]
		a.PlannedStart, a.PlannedFinish = "", ""
		if a.StartDay != nil {
			a.PlannedStart = base.AddDate(0, 0, *a.StartDay).Format("2006-01-02")
		}
		if a.FinishDay != nil {
			a.PlannedFinish = base.AddDate(0, 0, *a.FinishDay).Format("2006-01-02")
		}
	}
	return nil
}
