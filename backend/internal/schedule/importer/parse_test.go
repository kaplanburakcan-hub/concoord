package importer

import (
	"os"
	"strings"
	"testing"

	"github.com/ipks/ipks/backend/internal/tabular"
)

func TestParseLinksDecodesR4Notation(t *testing.T) {
	links, problems := ParseLinks("FBA BB+2, [PDA1 BB]")
	if len(problems) != 0 || len(links) != 2 {
		t.Fatalf("beklenen 2 bağlantı, %d bağlantı ve %v sorun", len(links), problems)
	}
	if links[0].Pred != "FBA" || links[0].DepType != "FS" || links[0].Lag != 2 || links[0].Kind != KindLogic {
		t.Fatalf("mantık bağlantısı yanlış: %+v", links[0])
	}
	if links[1].Pred != "PDA1" || links[1].Kind != KindResource || links[1].DepType != "FS" || links[1].Lag != 0 {
		t.Fatalf("kaynak bağlantısı yanlış: %+v", links[1])
	}

	links, _ = ParseLinks("IZA BaBa+1")
	if len(links) != 1 || links[0].DepType != "SS" || links[0].Lag != 1 {
		t.Fatalf("BaBa+1 SS+1 olmalı: %+v", links)
	}

	links, _ = ParseLinks("H1 BB-3")
	if len(links) != 1 || links[0].DepType != "FS" || links[0].Lag != -3 {
		t.Fatalf("BB-3 FS-3 olmalı: %+v", links)
	}

	links, problems = ParseLinks("EZA BiBi+3")
	if len(problems) != 0 || len(links) != 1 || links[0].DepType != "FF" || links[0].Lag != 3 {
		t.Fatalf("BiBi+3 FF+3 olmalı: %+v %v", links, problems)
	}

	links, problems = ParseLinks("EZA BaBa+%35")
	if len(problems) != 0 || len(links) != 1 || links[0].LagPct == nil || *links[0].LagPct != 35 || links[0].Lag != 0 {
		t.Fatalf("BaBa+%%35 yüzde gecikme olmalı: %+v %v", links, problems)
	}

	_, problems = ParseLinks("SBA BB+söküm")
	if len(problems) != 1 || !strings.Contains(problems[0], "söküm") {
		t.Fatalf("metin gecikme hata olarak raporlanmalı: %v", problems)
	}
}

func row(cells ...string) []string { return cells }

// Başlık sütunları R4 ile aynı sırada: Kod, Faaliyet, Bölge, Miktar, Birim,
// Baz verim, Kişi, Süre, Başlama günü, Bitiş günü, Başlama tarihi, Bitiş tarihi,
// Öncüller, Ekip, Keşif bedeli, Tip.
var testHeader = row("Kod", "Faaliyet", "Bölge", "Miktar", "Birim", "Baz verim\n(birim/adam-gün)", "Kişi",
	"Süre\n(gün)", "Başlama\ngünü", "Bitiş\ngünü", "Başlama\ntarihi", "Bitiş\ntarihi",
	"Öncüller (mantık) ve [kaynak sırası]", "Ekip", "Keşif bedeli\n(TL)", "Tip")

func TestParseSyntheticPlan(t *testing.T) {
	rows := tabular.Rows{
		row("ASELSAN – başlık"),
		testHeader,
		row("1. Hazırlık"),
		row("H1", "Mobilizasyon", "Genel", "", "", "", "10", "8", "1", "8", "46392", "46399", "", "Genel", "", "H"),
		row("IZA", "Temel yalıtım", "1108-A", "1384", "m²", "30", "12", "3", "6", "8", "46397", "46399", "H1 BB-3", "Yalıtımcı", "1159861.2", "BA"),
		row("FDA", "Donatı", "1108-A", "63.3", "ton", "0.45", "32", "3", "7", "9", "46398", "46400", "IZA BaBa+1", "Demirci", "", "BA"),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Activities) != 3 {
		t.Fatalf("3 faaliyet bekleniyordu: %d", len(plan.Activities))
	}
	if plan.Activities[1].Phase != "1. Hazırlık" {
		t.Fatalf("faz ataması yanlış: %q", plan.Activities[1].Phase)
	}
	// 46392 Excel seri numarası = 2027-01-05
	if plan.Activities[0].PlannedStart != "2027-01-05" {
		t.Fatalf("tarih seri numarasından çevrilmeliydi: %q", plan.Activities[0].PlannedStart)
	}
	if plan.Summary.Errors != 0 || plan.Summary.Warnings != 0 {
		t.Fatalf("temiz girdide sorun olmamalı: %+v", plan.Issues)
	}
	if plan.Summary.LogicLinks != 2 || plan.Summary.Phases != 1 {
		t.Fatalf("özet yanlış: %+v", plan.Summary)
	}
}

func TestParseFlagsBadRows(t *testing.T) {
	rows := tabular.Rows{
		testHeader,
		row("A1", "Döngü 1", "", "", "", "", "1", "3", "1", "3", "", "", "B1 BB", "", "", ""),
		row("B1", "Döngü 2", "", "", "", "", "1", "5", "1", "3", "", "", "A1 BB", "", "", ""),
		row("C1", "Bilinmeyen öncül", "", "", "", "", "1", "2", "4", "5", "", "", "ZZZ BB", "", "", ""),
		row("A1", "Tekrar", "", "", "", "", "1", "1", "1", "1", "", "", "", "", "", ""),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	var hasCycle, hasUnknown, hasDup, hasMismatch bool
	for _, i := range plan.Issues {
		switch {
		case strings.Contains(i.Message, "döngüsel"):
			hasCycle = true
		case strings.Contains(i.Message, "bulunamadı: ZZZ"):
			hasUnknown = true
		case strings.Contains(i.Message, "birden fazla"):
			hasDup = true
		case strings.Contains(i.Message, "uyuşmuyor"):
			hasMismatch = true
		}
	}
	if !hasCycle || !hasUnknown || !hasDup || !hasMismatch {
		t.Fatalf("beklenen sorunlar raporlanmadı (döngü=%v bilinmeyen=%v tekrar=%v uyuşmazlık=%v): %+v",
			hasCycle, hasUnknown, hasDup, hasMismatch, plan.Issues)
	}
	if plan.Summary.Errors == 0 {
		t.Fatal("hatalar özette sayılmalı")
	}
}

// Yalnızca zorunlu sütunlar varsa eksik sütunlar boş okunmalı (A sütunu ile karışmamalı).
func TestParseMissingOptionalColumnsStayEmpty(t *testing.T) {
	rows := tabular.Rows{
		row("Kod", "Faaliyet", "Süre (gün)"),
		row("H1", "Mobilizasyon", "8"),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	a := plan.Activities[0]
	if a.Zone != "" || a.Unit != "" || a.Team != "" || a.Quantity != nil || a.CrewSize != nil {
		t.Fatalf("eksik sütunlar boş olmalı: %+v", a)
	}
	if a.DurationDays == nil || *a.DurationDays != 8 {
		t.Fatalf("süre okunmalı: %+v", a)
	}
}

func TestParseRequiresHeader(t *testing.T) {
	if _, err := Parse(tabular.Rows{row("merhaba", "dünya")}); err == nil {
		t.Fatal("başlık yoksa hata dönmeli")
	}
}

// Gerçek R4 dosyası (müşteri verisi) depoya konmaz. Çalıştırmak için:
// IPKS_R4_XLSX=<dosya yolu> go test ./internal/schedule/importer -run R4 -v
func TestParseRealR4File(t *testing.T) {
	path := os.Getenv("IPKS_R4_XLSX")
	if path == "" {
		t.Skip("IPKS_R4_XLSX tanımlı değil")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ReadRows(path, data)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("faaliyet=%d faz=%d mantık=%d kaynak=%d bitiş_gün=%d hata=%d uyarı=%d",
		plan.Summary.Activities, plan.Summary.Phases, plan.Summary.LogicLinks, plan.Summary.ResourceLinks,
		plan.Summary.ProjectFinishDay, plan.Summary.Errors, plan.Summary.Warnings)
	for _, i := range plan.Issues {
		t.Logf("[%s] %s: %s", i.Level, i.Code, i.Message)
	}
}

// Aynı çift ve tür için kaynak sırası mantıkla aynıysa atlanır; uyarı üretir, hata değil.
func TestRedundantResourceLinkIsSkippedNotError(t *testing.T) {
	rows := tabular.Rows{
		testHeader,
		row("A1", "Birinci", "", "", "", "", "1", "2", "1", "2", "", "", "", "", "", ""),
		row("B1", "İkinci", "", "", "", "", "1", "2", "3", "4", "", "", "A1 BB, [A1 BB]", "", "", ""),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Errors != 0 {
		t.Fatalf("mükerrer kaynak bağlantısı hata olmamalı: %+v", plan.Issues)
	}
	if plan.Summary.LogicLinks != 1 || plan.Summary.ResourceLinks != 0 {
		t.Fatalf("yalnızca mantık bağlantısı sayılmalı: %+v", plan.Summary)
	}
	if plan.Summary.Warnings != 1 {
		t.Fatalf("atlanan bağlantı için bir uyarı beklenir: %+v", plan.Issues)
	}
}

// Aynı çift ve aynı türde iki mantık bağlantısı belirsizdir: hata.
func TestSameTypeLogicTwiceIsError(t *testing.T) {
	rows := tabular.Rows{
		testHeader,
		row("A1", "Birinci", "", "", "", "", "1", "2", "1", "2", "", "", "", "", "", ""),
		row("B1", "İkinci", "", "", "", "", "1", "2", "3", "4", "", "", "A1 BB+1, A1 BB+3", "", "", ""),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Errors != 1 {
		t.Fatalf("aynı türde iki mantık bağlantısı tek hata olmalı: %+v", plan.Issues)
	}
}

// SS ve FF aynı çift için birlikte geçerlidir.
func TestDifferentTypesSamePairAllowed(t *testing.T) {
	rows := tabular.Rows{
		testHeader,
		row("A1", "Birinci", "", "", "", "", "1", "2", "1", "2", "", "", "", "", "", ""),
		row("B1", "İkinci", "", "", "", "", "1", "2", "1", "2", "", "", "A1 BaBa+%35, A1 BiBi+3", "", "", ""),
	}
	plan, err := Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Errors != 0 || plan.Summary.LogicLinks != 2 {
		t.Fatalf("SS ve FF birlikte kabul edilmeli: %+v %+v", plan.Summary, plan.Issues)
	}
}
