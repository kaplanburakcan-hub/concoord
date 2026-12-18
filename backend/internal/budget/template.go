package budget

// Şablon — PMP/FIDIC yapısına göre (Genel_Gider_Ozet_Aselsan_PMP_Guncel.xlsx).
// Tüm gruplar her zaman listelenir; kullanıcı boş bıraksa bile kalem atlanmaz.
// Varsayılan oranlar Excel'den alınmıştır.

type templateLine struct {
	group, code, name, kind string
	rate                    float64 // yalnızca kind=percent
}

var template = []templateLine{
	// A — Direkt maliyetler (disiplin bazında)
	{"A", "A1", "İnşaat / Yapısal (Kaba) İşler", "amount", 0},
	{"A", "A2", "Mimari ve Bitirme İşler", "amount", 0},
	{"A", "A3", "Çelik / Cephe (rezerv iş kalemi)", "amount", 0},
	{"A", "A4", "Zayıf Akım / Otomasyon (rezerv iş kalemi)", "amount", 0},
	{"A", "A5", "Mekanik İşler", "amount", 0},
	{"A", "A6", "Elektrik İşler", "amount", 0},
	{"A", "A7", "Çevre Düzenleme ve Peyzaj", "amount", 0},
	{"A", "A8", "Altyapı İşler", "amount", 0},
	// B — Şantiye endirekt giderleri
	{"B", "B1", "Şantiye kurulumu, mobilizasyon ve demobilizasyon", "amount", 0},
	{"B", "B2", "Proje teknik ve idari personel giderleri", "amount", 0},
	{"B", "B3", "Ortak araç, makine ve ekipman (akaryakıt hariç)", "amount", 0},
	{"B", "B4", "Ortak araç ve makine akaryakıt giderleri", "amount", 0},
	{"B", "B5", "Şantiye işletme ve sarf (güvenlik, kırtasiye, elektrik, su, internet)", "amount", 0},
	{"B", "B6", "Personel konaklama, yemek ve ulaşım", "amount", 0},
	{"B", "B7", "Test, numune, laboratuvar, süpervizör ve teknik rapor", "amount", 0},
	{"B", "B8", "Uygulama projesi, shop drawing, as-built ve ağırlama", "amount", 0},
	// C — Merkez ofis ve finansman
	{"C", "C1", "Merkez ofis genel gider payı", "amount", 0},
	{"C", "C2", "Finansman ve nakit akışı maliyeti", "amount", 0},
	// D — Kanuni, sözleşmesel ve sigorta giderleri
	{"D", "D1", "Noter ücretleri", "amount", 0},
	{"D", "D2", "Damga vergisi (sözleşme + hakediş)", "percent", 0.948},
	{"D", "D3", "Kamu ihale karar pulu", "amount", 0},
	{"D", "D4", "KİK payı", "amount", 0},
	{"D", "D5", "Ek SGK maliyeti", "amount", 0},
	{"D", "D6", "All-risk ve diğer sigorta giderleri", "percent", 0.15},
	{"D", "D7", "Teminat mektubu komisyon giderleri", "percent", 1},
	// E — Risk ve rezervler
	{"E", "E1", "Risk / beklenmeyen giderler rezervi", "amount", 0},
	{"E", "E2", "Fiyat farkı / eskalasyon etkisi", "amount", 0},
	// P — Provizyonel kalemler (ayrı satır; ad düzenlenebilir)
	{"P", "P1", "Provizyonel kalem 1", "amount", 0},
	{"P", "P2", "Provizyonel kalem 2", "amount", 0},
	{"P", "P3", "Provizyonel kalem 3", "amount", 0},
	// F — Yönetim rezervi
	{"F", "F1", "Yönetim rezervi (opsiyonel)", "amount", 0},
	// G — Müteahhit karı (ara toplam üzerinden)
	{"G", "G1", "Müteahhit karı", "percent", 5},
}

// TemplateLines — varsayılan (sıfır tutarlı) satırlar.
func TemplateLines() []Line {
	out := make([]Line, 0, len(template))
	for _, t := range template {
		l := Line{GroupCode: t.group, LineCode: t.code, Name: t.name, Kind: t.kind}
		if t.kind == "percent" {
			r := t.rate
			l.RatePct = &r
		}
		out = append(out, l)
	}
	return out
}

// Merge — kullanıcının gönderdiği değerleri şablona bindirir. Şablonda olmayan
// kod reddedilir (ok=false, bilinmeyen kodlar döner). Şablondaki tüm satırlar
// her zaman döner.
func Merge(submitted []Line) ([]Line, []string) {
	byCode := map[string]Line{}
	for _, l := range submitted {
		byCode[l.LineCode] = l
	}
	var unknown []string
	known := map[string]bool{}
	for _, t := range template {
		known[t.code] = true
	}
	for _, l := range submitted {
		if !known[l.LineCode] {
			unknown = append(unknown, l.LineCode)
		}
	}
	out := TemplateLines()
	for i := range out {
		in, ok := byCode[out[i].LineCode]
		if !ok {
			continue
		}
		if out[i].Kind == "percent" {
			if in.RatePct != nil {
				out[i].RatePct = in.RatePct
			}
		} else {
			out[i].Amount = in.Amount
		}
		if out[i].GroupCode == "P" && in.Name != "" {
			out[i].Name = in.Name
		}
		out[i].Note = in.Note
	}
	return out, unknown
}
