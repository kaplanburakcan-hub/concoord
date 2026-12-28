package endirekt

// Standart endirekt kalem listesi (şantiye maliyet çalışmasındaki kalemler;
// tutar içermez). Projeye kopyalanır; kalem eklenip çıkarılabilir.

type Kategori struct {
	Kod string `json:"kod"`
	Ad  string `json:"ad"`
	// ButceKodu: bütçede bu kategorinin toplamının yazıldığı endirekt satır.
	ButceKodu string `json:"butce_kodu"`
}

var Kategoriler = []Kategori{
	{"mobilizasyon", "Şantiye kurulumu, mobilizasyon ve demobilizasyon", "B1"},
	{"proje_personel", "Proje personeli", "B2"},
	{"dolayli_personel", "Dolaylı personel", "B2"},
	{"arac_makine", "Araç, makine ve ekipman (akaryakıt hariç)", "B3"},
	{"akaryakit", "Akaryakıt", "B4"},
	{"santiye_genel", "Şantiye genel giderleri", "B5"},
	{"konaklama", "Teknik personel konaklama", "B6"},
	{"merkez", "Merkez genel gider yansıtma", "C1"},
}

// aylikKategoriler: kalemleri iş boyunca her ay tekrarlanan başlıklar; yeni
// kalemlerde "iş süresince" varsayılan açıktır.
var aylikKategoriler = []string{"proje_personel", "dolayli_personel", "arac_makine", "santiye_genel", "konaklama", "merkez"}

type sablonBolum struct {
	kategori, bolum, birim string
	adlar                  []string
}

var binek = []string{
	"Binek oto", "Binek panelvan (Courier vb.)", "Panelvan (Transit vb. kapalı kasa)",
	"Kamyonet (açık kasa)", "Minibüs 14+1 (personel taşıma)", "Pick-up 4x4",
	"Midibüs (27+1)", "Otobüs (40+1+1)",
}

var isMakineleri = []string{
	"Kule vinç", "Kepçe (backhoe loader)", "Traktör", "Ekskavatör 20 ton", "Ekskavatör 35 ton",
	"Ekskavatör 50 ton", "Loder / yükleyici", "Kamyon 8x4 (damperli)", "Lowbed (çekici + dorse)",
	"Su tankeri / arazöz", "Mobil vinç (Hi-ab) 20 ton", "Mobil vinç (Hi-ab) 35 ton",
	"Sepetli vinç (kamyonet üzeri)", "Teleskopik yükleyici (Manitou)", "Forklift (elektrikli)",
	"Forklift (benzinli)", "Mini ekskavatör (peyzaj tipi)", "Akaryakıt tankeri 15.000 lt",
	"Akaryakıt tankeri 26.000 lt", "Manlift (elektrikli)", "Manlift (mazotlu)", "Bobcat",
}

var santiyeEkipman = []string{
	"Jeneratör", "Kompresör", "Işık kulesi", "Kantar", "Platform iskele",
	"Cephe asansörü (Alimak)", "Mazot tankı", "Su deposu (plastik) 10 ton", "Drone", "Time lapse kamera",
}

var sablon = []sablonBolum{
	{"mobilizasyon", "Şantiye alt yapısı", "adet", []string{
		"İnşaat sahası kaba temizlik (kepçeyle)", "Reglaj ve çakıl serilmesi", "Grobeton (kamp alanı)",
		"Elektrik tesisatı ve ana şantiye panosu (kurulum)", "Elektrik tesisatı (söküm)", "Elektrik tesisatı (nakliye)",
		"Su ve kanalizasyon tesisatı (kurulum)", "Su ve kanalizasyon tesisatı (söküm)", "Su ve kanalizasyon tesisatı (nakliye)",
		"Tali ve mobil panolar", "Su deposu (PE / plastik) 10 ton", "Su deposu (galvaniz) 5 ton", "Hidrofor",
		"Isıtma tesisatı ve kazan dairesi (kurulum)", "Isıtma tesisatı (söküm)", "Isıtma tesisatı (nakliye)",
		"Yangın söndürme tüpü 6 kg", "Yangın söndürme tüpü 50 kg (tekerlekli)", "Saha aydınlatma direkleri",
		"Saha kamera direkleri", "Dış mekân IP kamera", "IP kamera kayıt sistemi ve devreye alma",
		"Klima 12000 BTU", "Klima 18000 BTU", "Klima 24000 BTU", "Klima 32000 BTU",
		"Elektrikli ısıtıcı (UFO tipi)", "Elektrikli ısıtıcı (fanlı, masa altı)", "Yağlı radyatör",
	}},
	{"mobilizasyon", "Binalar", "m²", []string{
		"Ofis binaları", "Yatakhane (işçi)", "Yatakhane (mühendis)", "Konteyner", "Mutfak ve yemekhane",
		"Laboratuvar", "Revir odası", "Kazan dairesi", "Kapalı depo", "Açık depo", "Kademe binası",
		"Bekçi kulübesi", "Cami", "Lokal", "Halı saha", "Sıcak su için elektrikli kazan", "Çamaşırhane",
		"İşveren / müşavir ofis binası",
	}},
	{"mobilizasyon", "Söküm (demobilizasyon)", "götürü", []string{
		"Tüm binalar söküm", "Tüm binalar dönüş nakliyesi",
	}},
	{"mobilizasyon", "Ofis mobilyaları", "adet", []string{
		"Yönetici masa", "Yönetici koltuğu", "Keson / çekmece", "Sehpa", "Misafir koltuğu", "Ofis masası",
		"Ofis çalışma koltuğu", "Toplantı masası", "Toplantı sandalyesi", "Dosya dolabı ahşap 80x150",
		"Dosya dolabı metal 90x200", "Çöp kovası", "Su sebili", "Çay kazanı", "Kettle",
	}},
	{"mobilizasyon", "Koğuş mobilyaları", "adet", []string{
		"Tekli çelik karyola", "Çiftli çelik ranza", "Yatak", "Tek kapak metal dolap", "Çiftli metal dolap",
		"Battaniye", "Yastık ve çarşaf takımı", "Çay kazanı (koğuş)", "Kettle (koğuş)",
	}},
	{"mobilizasyon", "Yemekhane ekipmanı", "adet", []string{
		"4'lü benmari", "Endüstriyel buzdolabı", "Servis tezgâhı", "Endüstriyel su sebili",
		"Yemekhane masası", "Yemekhane sandalyesi", "Tabak, çatal vb.", "Mutfak ekipmanı",
	}},
	{"mobilizasyon", "Bilgisayar ve ofis ekipmanı", "adet", []string{
		"Masaüstü bilgisayar (standart)", "Masaüstü bilgisayar (çizim)", "Laptop (standart)", "Laptop (mühendis / çizim)",
		"Monitör", "Klavye", "Mouse", "Yazılımlar (Office, AutoCAD, Adobe)", "Kablosuz modem", "Fotokopi makinesi",
		"DECT telefon", "Cep telefonu", "Telsiz santrali", "El telsizi", "Mobil internet modemi",
		"Lazer S/B yazıcı", "Renkli yazıcı", "A3 / A4 çok fonksiyonlu yazıcı",
	}},
	{"proje_personel", "Sözleşmeye göre personel", "kişi", []string{
		"Şantiye şefi", "Planlama mühendisi", "Teknik ofis mühendisi", "İnce işler sorumlusu",
		"İnşaat işleri sorumlusu", "Mekanik işleri sorumlusu", "Elektrik işleri sorumlusu",
		"Harita işleri sorumlusu", "İş sağlığı ve güvenliği uzmanı",
	}},
	{"proje_personel", "Teknik ofis", "kişi", []string{
		"Teknik ofis yöneticisi", "Sözleşme mühendisi", "Kesin hesap mühendisi", "Planlama mühendisi",
		"Teknik ofis mühendisi", "Teknik ressam", "Tekniker", "Ofis elemanı",
	}},
	{"proje_personel", "Kalite kontrol", "kişi", []string{"İSG uzmanı"}},
	{"dolayli_personel", "İdari personel", "kişi", []string{
		"Muhasebe şefi", "Muhasebe sorumlusu", "Personel sorumlusu", "Puantör", "Satınalma şefi",
		"Satınalma sorumlusu", "Lojistik", "Ambar şefi", "Ambar elemanı", "Kamp amiri",
	}},
	{"dolayli_personel", "Destek personeli", "kişi", []string{
		"Aşçı", "Aşçı yardımcısı", "Sekreter", "Tercüman", "Doktor", "Sağlık elemanı", "Güvenlik elemanı",
		"Çaycı", "Temizlikçi", "Şoför", "Beden işçisi", "Trafik aracı işçisi",
	}},
	{"dolayli_personel", "Kademe", "kişi", []string{
		"Motorcu", "Mekanik", "Kaynakçı", "Makasçı", "Lastikçi", "Elektrikçi", "Hidrolikçi", "Düz işçi",
		"Yağcı", "Kademe formeni",
	}},
	{"arac_makine", "Binek ve ticari araçlar", "adet", binek},
	{"arac_makine", "İş makineleri", "adet", isMakineleri},
	{"arac_makine", "Şantiye ekipmanları", "adet", santiyeEkipman},
	{"arac_makine", "Santral / plent", "adet", []string{
		"Mobil beton santrali 60 m³/saat", "Mobil konkasör 150 ton/saat", "Mobil asfalt plenti 200 ton/saat",
	}},
	{"arac_makine", "Harita ve ölçüm aletleri", "adet", []string{"Total station (full set)", "Nivo ve jalon", "GNSS / GPS"}},
	{"akaryakit", "Binek ve ticari araçlar", "lt", binek},
	{"akaryakit", "İş makineleri", "lt", isMakineleri},
	{"akaryakit", "Şantiye ekipmanları", "lt", santiyeEkipman},
	{"santiye_genel", "Abonelikler ve faturalar", "ay", []string{
		"Elektrik faturaları", "Su faturaları", "Doğalgaz faturaları", "İnternet faturaları",
	}},
	{"santiye_genel", "İdari ve teknik ofis sarf", "ay", []string{"Su, çay, kahve vb.", "Temizlik malzemeleri"}},
	{"santiye_genel", "Koğuş sarf", "ay", []string{"Su, çay, kahve vb.", "Temizlik malzemeleri"}},
	{"santiye_genel", "Kırtasiye", "ay", []string{"Kâğıt, kalem vb. sarf", "Baskı ve toner"}},
	{"konaklama", "Kiralar", "ev", []string{
		"Proje müdürü evi", "Şantiye şefi evi", "Ortak teknik ekip evi", "Ortak idari ekip evi",
	}},
	{"konaklama", "Aidat ve faturalar", "ev", []string{
		"Proje müdürü evi", "Şantiye şefi evi", "Ortak teknik ekip evi", "Ortak idari ekip evi",
	}},
	{"merkez", "", "ay", []string{"Merkez genel gider yansıtma"}},
}
