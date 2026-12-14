// Türkiye il / ilçe listesi ve il merkez koordinatları.
// İller plaka sırasındadır; dizideki sıra + 1 = plaka kodu.
const HAM: [il: string, lat: number, lon: number, ilceler: string][] = [
  ["Adana", 37.00, 35.32, "Aladağ,Ceyhan,Çukurova,Feke,İmamoğlu,Karaisalı,Karataş,Kozan,Pozantı,Saimbeyli,Sarıçam,Seyhan,Tufanbeyli,Yumurtalık,Yüreğir"],
  ["Adıyaman", 37.76, 38.28, "Merkez,Besni,Çelikhan,Gerger,Gölbaşı,Kahta,Samsat,Sincik,Tut"],
  ["Afyonkarahisar", 38.76, 30.54, "Merkez,Başmakçı,Bayat,Bolvadin,Çay,Çobanlar,Dazkırı,Dinar,Emirdağ,Evciler,Hocalar,İhsaniye,İscehisar,Kızılören,Sandıklı,Sinanpaşa,Sultandağı,Şuhut"],
  ["Ağrı", 39.72, 43.05, "Merkez,Diyadin,Doğubayazıt,Eleşkirt,Hamur,Patnos,Taşlıçay,Tutak"],
  ["Amasya", 40.65, 35.83, "Merkez,Göynücek,Gümüşhacıköy,Hamamözü,Merzifon,Suluova,Taşova"],
  ["Ankara", 39.93, 32.86, "Akyurt,Altındağ,Ayaş,Balâ,Beypazarı,Çamlıdere,Çankaya,Çubuk,Elmadağ,Etimesgut,Evren,Gölbaşı,Güdül,Haymana,Kahramankazan,Kalecik,Keçiören,Kızılcahamam,Mamak,Nallıhan,Polatlı,Pursaklar,Sincan,Şereflikoçhisar,Yenimahalle"],
  ["Antalya", 36.90, 30.71, "Akseki,Aksu,Alanya,Demre,Döşemealtı,Elmalı,Finike,Gazipaşa,Gündoğmuş,İbradı,Kaş,Kemer,Kepez,Konyaaltı,Korkuteli,Kumluca,Manavgat,Muratpaşa,Serik"],
  ["Artvin", 41.18, 41.82, "Merkez,Ardanuç,Arhavi,Borçka,Hopa,Kemalpaşa,Murgul,Şavşat,Yusufeli"],
  ["Aydın", 37.85, 27.85, "Bozdoğan,Buharkent,Çine,Didim,Efeler,Germencik,İncirliova,Karacasu,Karpuzlu,Koçarlı,Köşk,Kuşadası,Kuyucak,Nazilli,Söke,Sultanhisar,Yenipazar"],
  ["Balıkesir", 39.65, 27.89, "Altıeylül,Ayvalık,Balya,Bandırma,Bigadiç,Burhaniye,Dursunbey,Edremit,Erdek,Gömeç,Gönen,Havran,İvrindi,Karesi,Kepsut,Manyas,Marmara,Savaştepe,Sındırgı,Susurluk"],
  ["Bilecik", 40.15, 29.98, "Merkez,Bozüyük,Gölpazarı,İnhisar,Osmaneli,Pazaryeri,Söğüt,Yenipazar"],
  ["Bingöl", 38.89, 40.50, "Merkez,Adaklı,Genç,Karlıova,Kiğı,Solhan,Yayladere,Yedisu"],
  ["Bitlis", 38.40, 42.11, "Merkez,Adilcevaz,Ahlat,Güroymak,Hizan,Mutki,Tatvan"],
  ["Bolu", 40.74, 31.61, "Merkez,Dörtdivan,Gerede,Göynük,Kıbrıscık,Mengen,Mudurnu,Seben,Yeniçağa"],
  ["Burdur", 37.72, 30.29, "Merkez,Ağlasun,Altınyayla,Bucak,Çavdır,Çeltikçi,Gölhisar,Karamanlı,Kemer,Tefenni,Yeşilova"],
  ["Bursa", 40.18, 29.06, "Büyükorhan,Gemlik,Gürsu,Harmancık,İnegöl,İznik,Karacabey,Keles,Kestel,Mudanya,Mustafakemalpaşa,Nilüfer,Orhaneli,Orhangazi,Osmangazi,Yenişehir,Yıldırım"],
  ["Çanakkale", 40.15, 26.41, "Merkez,Ayvacık,Bayramiç,Biga,Bozcaada,Çan,Eceabat,Ezine,Gelibolu,Gökçeada,Lapseki,Yenice"],
  ["Çankırı", 40.60, 33.62, "Merkez,Atkaracalar,Bayramören,Çerkeş,Eldivan,Ilgaz,Kızılırmak,Korgun,Kurşunlu,Orta,Şabanözü,Yapraklı"],
  ["Çorum", 40.55, 34.95, "Merkez,Alaca,Bayat,Boğazkale,Dodurga,İskilip,Kargı,Laçin,Mecitözü,Oğuzlar,Ortaköy,Osmancık,Sungurlu,Uğurludağ"],
  ["Denizli", 37.77, 29.09, "Acıpayam,Babadağ,Baklan,Bekilli,Beyağaç,Bozkurt,Buldan,Çal,Çameli,Çardak,Çivril,Güney,Honaz,Kale,Merkezefendi,Pamukkale,Sarayköy,Serinhisar,Tavas"],
  ["Diyarbakır", 37.91, 40.24, "Bağlar,Bismil,Çermik,Çınar,Çüngüş,Dicle,Eğil,Ergani,Hani,Hazro,Kayapınar,Kocaköy,Kulp,Lice,Silvan,Sur,Yenişehir"],
  ["Edirne", 41.68, 26.56, "Merkez,Enez,Havsa,İpsala,Keşan,Lalapaşa,Meriç,Süloğlu,Uzunköprü"],
  ["Elazığ", 38.68, 39.22, "Merkez,Ağın,Alacakaya,Arıcak,Baskil,Karakoçan,Keban,Kovancılar,Maden,Palu,Sivrice"],
  ["Erzincan", 39.75, 39.49, "Merkez,Çayırlı,İliç,Kemah,Kemaliye,Otlukbeli,Refahiye,Tercan,Üzümlü"],
  ["Erzurum", 39.90, 41.27, "Aşkale,Aziziye,Çat,Hınıs,Horasan,İspir,Karaçoban,Karayazı,Köprüköy,Narman,Oltu,Olur,Palandöken,Pasinler,Pazaryolu,Şenkaya,Tekman,Tortum,Uzundere,Yakutiye"],
  ["Eskişehir", 39.78, 30.52, "Alpu,Beylikova,Çifteler,Günyüzü,Han,İnönü,Mahmudiye,Mihalgazi,Mihalıççık,Odunpazarı,Sarıcakaya,Seyitgazi,Sivrihisar,Tepebaşı"],
  ["Gaziantep", 37.07, 37.38, "Araban,İslahiye,Karkamış,Nizip,Nurdağı,Oğuzeli,Şahinbey,Şehitkamil,Yavuzeli"],
  ["Giresun", 40.92, 38.39, "Merkez,Alucra,Bulancak,Çamoluk,Çanakçı,Dereli,Doğankent,Espiye,Eynesil,Görele,Güce,Keşap,Piraziz,Şebinkarahisar,Tirebolu,Yağlıdere"],
  ["Gümüşhane", 40.46, 39.48, "Merkez,Kelkit,Köse,Kürtün,Şiran,Torul"],
  ["Hakkari", 37.58, 43.74, "Merkez,Çukurca,Derecik,Şemdinli,Yüksekova"],
  ["Hatay", 36.20, 36.16, "Altınözü,Antakya,Arsuz,Belen,Defne,Dörtyol,Erzin,Hassa,İskenderun,Kırıkhan,Kumlu,Payas,Reyhanlı,Samandağ,Yayladağı"],
  ["Isparta", 37.77, 30.55, "Merkez,Aksu,Atabey,Eğirdir,Gelendost,Gönen,Keçiborlu,Senirkent,Sütçüler,Şarkikaraağaç,Uluborlu,Yalvaç,Yenişarbademli"],
  ["Mersin", 36.81, 34.64, "Akdeniz,Anamur,Aydıncık,Bozyazı,Çamlıyayla,Erdemli,Gülnar,Mezitli,Mut,Silifke,Tarsus,Toroslar,Yenişehir"],
  ["İstanbul", 41.01, 28.98, "Adalar,Arnavutköy,Ataşehir,Avcılar,Bağcılar,Bahçelievler,Bakırköy,Başakşehir,Bayrampaşa,Beşiktaş,Beykoz,Beylikdüzü,Beyoğlu,Büyükçekmece,Çatalca,Çekmeköy,Esenler,Esenyurt,Eyüpsultan,Fatih,Gaziosmanpaşa,Güngören,Kadıköy,Kağıthane,Kartal,Küçükçekmece,Maltepe,Pendik,Sancaktepe,Sarıyer,Silivri,Sultanbeyli,Sultangazi,Şile,Şişli,Tuzla,Ümraniye,Üsküdar,Zeytinburnu"],
  ["İzmir", 38.42, 27.14, "Aliağa,Balçova,Bayındır,Bayraklı,Bergama,Beydağ,Bornova,Buca,Çeşme,Çiğli,Dikili,Foça,Gaziemir,Güzelbahçe,Karabağlar,Karaburun,Karşıyaka,Kemalpaşa,Kınık,Kiraz,Konak,Menderes,Menemen,Narlıdere,Ödemiş,Seferihisar,Selçuk,Tire,Torbalı,Urla"],
  ["Kars", 40.60, 43.09, "Merkez,Akyaka,Arpaçay,Digor,Kağızman,Sarıkamış,Selim,Susuz"],
  ["Kastamonu", 41.38, 33.78, "Merkez,Abana,Ağlı,Araç,Azdavay,Bozkurt,Cide,Çatalzeytin,Daday,Devrekani,Doğanyurt,Hanönü,İhsangazi,İnebolu,Küre,Pınarbaşı,Seydiler,Şenpazar,Taşköprü,Tosya"],
  ["Kayseri", 38.73, 35.49, "Akkışla,Bünyan,Develi,Felahiye,Hacılar,İncesu,Kocasinan,Melikgazi,Özvatan,Pınarbaşı,Sarıoğlan,Sarız,Talas,Tomarza,Yahyalı,Yeşilhisar"],
  ["Kırklareli", 41.73, 27.22, "Merkez,Babaeski,Demirköy,Kofçaz,Lüleburgaz,Pehlivanköy,Pınarhisar,Vize"],
  ["Kırşehir", 39.15, 34.16, "Merkez,Akçakent,Akpınar,Boztepe,Çiçekdağı,Kaman,Mucur"],
  ["Kocaeli", 40.85, 29.88, "Başiskele,Çayırova,Darıca,Derince,Dilovası,Gebze,Gölcük,İzmit,Kandıra,Karamürsel,Kartepe,Körfez"],
  ["Konya", 37.87, 32.48, "Ahırlı,Akören,Akşehir,Altınekin,Beyşehir,Bozkır,Cihanbeyli,Çeltik,Çumra,Derbent,Derebucak,Doğanhisar,Emirgazi,Ereğli,Güneysınır,Hadim,Halkapınar,Hüyük,Ilgın,Kadınhanı,Karapınar,Karatay,Kulu,Meram,Sarayönü,Selçuklu,Seydişehir,Taşkent,Tuzlukçu,Yalıhüyük,Yunak"],
  ["Kütahya", 39.42, 29.99, "Merkez,Altıntaş,Aslanapa,Çavdarhisar,Domaniç,Dumlupınar,Emet,Gediz,Hisarcık,Pazarlar,Simav,Şaphane,Tavşanlı"],
  ["Malatya", 38.36, 38.31, "Akçadağ,Arapgir,Arguvan,Battalgazi,Darende,Doğanşehir,Doğanyol,Hekimhan,Kale,Kuluncak,Pütürge,Yazıhan,Yeşilyurt"],
  ["Manisa", 38.61, 27.43, "Ahmetli,Akhisar,Alaşehir,Demirci,Gölmarmara,Gördes,Kırkağaç,Köprübaşı,Kula,Salihli,Sarıgöl,Saruhanlı,Selendi,Soma,Şehzadeler,Turgutlu,Yunusemre"],
  ["Kahramanmaraş", 37.58, 36.92, "Afşin,Andırın,Çağlayancerit,Dulkadiroğlu,Ekinözü,Elbistan,Göksun,Nurhak,Onikişubat,Pazarcık,Türkoğlu"],
  ["Mardin", 37.31, 40.74, "Artuklu,Dargeçit,Derik,Kızıltepe,Mazıdağı,Midyat,Nusaybin,Ömerli,Savur,Yeşilli"],
  ["Muğla", 37.22, 28.36, "Bodrum,Dalaman,Datça,Fethiye,Kavaklıdere,Köyceğiz,Marmaris,Menteşe,Milas,Ortaca,Seydikemer,Ula,Yatağan"],
  ["Muş", 38.74, 41.49, "Merkez,Bulanık,Hasköy,Korkut,Malazgirt,Varto"],
  ["Nevşehir", 38.62, 34.72, "Merkez,Acıgöl,Avanos,Derinkuyu,Gülşehir,Hacıbektaş,Kozaklı,Ürgüp"],
  ["Niğde", 37.97, 34.68, "Merkez,Altunhisar,Bor,Çamardı,Çiftlik,Ulukışla"],
  ["Ordu", 40.98, 37.88, "Akkuş,Altınordu,Aybastı,Çamaş,Çatalpınar,Çaybaşı,Fatsa,Gölköy,Gülyalı,Gürgentepe,İkizce,Kabadüz,Kabataş,Korgan,Kumru,Mesudiye,Perşembe,Ulubey,Ünye"],
  ["Rize", 41.02, 40.52, "Merkez,Ardeşen,Çamlıhemşin,Çayeli,Derepazarı,Fındıklı,Güneysu,Hemşin,İkizdere,İyidere,Kalkandere,Pazar"],
  ["Sakarya", 40.78, 30.40, "Adapazarı,Akyazı,Arifiye,Erenler,Ferizli,Geyve,Hendek,Karapürçek,Karasu,Kaynarca,Kocaali,Pamukova,Sapanca,Serdivan,Söğütlü,Taraklı"],
  ["Samsun", 41.29, 36.33, "Alaçam,Asarcık,Atakum,Ayvacık,Bafra,Canik,Çarşamba,Havza,İlkadım,Kavak,Ladik,Ondokuzmayıs,Salıpazarı,Tekkeköy,Terme,Vezirköprü,Yakakent"],
  ["Siirt", 37.93, 41.94, "Merkez,Baykan,Eruh,Kurtalan,Pervari,Şirvan,Tillo"],
  ["Sinop", 42.03, 35.16, "Merkez,Ayancık,Boyabat,Dikmen,Durağan,Erfelek,Gerze,Saraydüzü,Türkeli"],
  ["Sivas", 39.75, 37.02, "Merkez,Akıncılar,Altınyayla,Divriği,Doğanşar,Gemerek,Gölova,Gürün,Hafik,İmranlı,Kangal,Koyulhisar,Suşehri,Şarkışla,Ulaş,Yıldızeli,Zara"],
  ["Tekirdağ", 40.98, 27.51, "Çerkezköy,Çorlu,Ergene,Hayrabolu,Kapaklı,Malkara,Marmaraereğlisi,Muratlı,Saray,Süleymanpaşa,Şarköy"],
  ["Tokat", 40.31, 36.55, "Merkez,Almus,Artova,Başçiftlik,Erbaa,Niksar,Pazar,Reşadiye,Sulusaray,Turhal,Yeşilyurt,Zile"],
  ["Trabzon", 41.00, 39.72, "Akçaabat,Araklı,Arsin,Beşikdüzü,Çarşıbaşı,Çaykara,Dernekpazarı,Düzköy,Hayrat,Köprübaşı,Maçka,Of,Ortahisar,Sürmene,Şalpazarı,Tonya,Vakfıkebir,Yomra"],
  ["Tunceli", 39.11, 39.54, "Merkez,Çemişgezek,Hozat,Mazgirt,Nazımiye,Ovacık,Pertek,Pülümür"],
  ["Şanlıurfa", 37.16, 38.79, "Akçakale,Birecik,Bozova,Ceylanpınar,Eyyübiye,Halfeti,Haliliye,Harran,Hilvan,Karaköprü,Siverek,Suruç,Viranşehir"],
  ["Uşak", 38.68, 29.41, "Merkez,Banaz,Eşme,Karahallı,Sivaslı,Ulubey"],
  ["Van", 38.49, 43.38, "Bahçesaray,Başkale,Çaldıran,Çatak,Edremit,Erciş,Gevaş,Gürpınar,İpekyolu,Muradiye,Özalp,Saray,Tuşba"],
  ["Yozgat", 39.82, 34.80, "Merkez,Akdağmadeni,Aydıncık,Boğazlıyan,Çandır,Çayıralan,Çekerek,Kadışehri,Saraykent,Sarıkaya,Sorgun,Şefaatli,Yenifakılı,Yerköy"],
  ["Zonguldak", 41.46, 31.79, "Merkez,Alaplı,Çaycuma,Devrek,Gökçebey,Kilimli,Kozlu,Ereğli"],
  ["Aksaray", 38.37, 34.03, "Merkez,Ağaçören,Eskil,Gülağaç,Güzelyurt,Ortaköy,Sarıyahşi,Sultanhanı"],
  ["Bayburt", 40.26, 40.22, "Merkez,Aydıntepe,Demirözü"],
  ["Karaman", 37.18, 33.22, "Merkez,Ayrancı,Başyayla,Ermenek,Kazımkarabekir,Sarıveliler"],
  ["Kırıkkale", 39.85, 33.51, "Merkez,Bahşılı,Balışeyh,Çelebi,Delice,Karakeçili,Keskin,Sulakyurt,Yahşihan"],
  ["Batman", 37.88, 41.13, "Merkez,Beşiri,Gercüş,Hasankeyf,Kozluk,Sason"],
  ["Şırnak", 37.52, 42.46, "Merkez,Beytüşşebap,Cizre,Güçlükonak,İdil,Silopi,Uludere"],
  ["Bartın", 41.63, 32.34, "Merkez,Amasra,Kurucaşile,Ulus"],
  ["Ardahan", 41.11, 42.70, "Merkez,Çıldır,Damal,Göle,Hanak,Posof"],
  ["Iğdır", 39.92, 44.04, "Merkez,Aralık,Karakoyunlu,Tuzluca"],
  ["Yalova", 40.65, 29.28, "Merkez,Altınova,Armutlu,Çınarcık,Çiftlikköy,Termal"],
  ["Karabük", 41.20, 32.63, "Merkez,Eflani,Eskipazar,Ovacık,Safranbolu,Yenice"],
  ["Kilis", 36.72, 37.12, "Merkez,Elbeyli,Musabeyli,Polateli"],
  ["Osmaniye", 37.07, 36.25, "Merkez,Bahçe,Düziçi,Hasanbeyli,Kadirli,Sumbas,Toprakkale"],
  ["Düzce", 40.84, 31.16, "Merkez,Akçakoca,Cumayeri,Çilimli,Gölyaka,Gümüşova,Kaynaşlı,Yığılca"],
];

// Listede en üstte sabit duran iller; kalanlar plaka sırasıyla gelir.
const ONCELIKLI = ["Ankara", "İstanbul", "İzmir"];

export const ILLER: string[] = [
  ...ONCELIKLI,
  ...HAM.map((h) => h[0]).filter((ad) => !ONCELIKLI.includes(ad)),
];

const BY_IL = new Map(HAM.map((h) => [h[0], h]));

export function ilceler(il: string): string[] {
  const h = BY_IL.get(il);
  if (!h) return [];
  return h[3].split(",").sort((a, b) =>
    a === "Merkez" ? -1 : b === "Merkez" ? 1 : a.localeCompare(b, "tr"));
}

export function ilMerkezi(il: string): { lat: number; lon: number } | null {
  const h = BY_IL.get(il);
  return h ? { lat: h[1], lon: h[2] } : null;
}
