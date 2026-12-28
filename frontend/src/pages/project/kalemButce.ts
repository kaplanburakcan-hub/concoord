// Keşif kalemi bazında bütçe. Bir disiplinin TÜM kalemleri fiyatlanınca tutarı
// kalemlerden gelir; o zamana kadar girilmiş disiplin tutarı aynen kalır. Keşif
// fiyatları satış fiyatı olabileceği için kutular keşifle doldurulmaz.
import { amountToInput, lineTotal, sumMoney } from "../../lib/money";

export type KesifKalemi = {
  id: string; kategori: string; poz_no: string; tanim: string; birim: string;
  miktar: number; birim_fiyat: number; para_birimi: string;
  agreed_unit_price?: number | null;
};

export type Fiyatlar = Record<string, string>; // kalem kimliği → giriş metni
export type KayitliFiyatlar = Record<string, number> | null | undefined;

type Satir = {
  group_code: string; line_code: string; parent_code: string; name: string;
  kind: "amount" | "percent"; rate_pct: number | null; amount: number; note: string;
};

const DISIPLIN: Record<string, [string, string]> = {
  "Betonarme": ["A1", "İnşaat / Yapısal (Kaba) İşler"],
  "Mimari": ["A2", "Mimari ve Bitirme İşler"],
  "Çatı": ["A2", "Mimari ve Bitirme İşler"],
  "Cephe": ["A3", "Çelik / Cephe"],
  "Mekanik": ["A5", "Mekanik İşler"],
  "Elektrik": ["A6", "Elektrik İşler"],
  "Peyzaj": ["A7", "Çevre Düzenleme ve Peyzaj"],
};
const DIGER: [string, string] = ["A9", "Diğer keşif kalemleri"];

// Yalnız kayıtlı fiyatlar; fiyatlanmamış kalem boş kalır.
export function fiyatlariDoldur(kalemler: KesifKalemi[], kayitli: KayitliFiyatlar): Fiyatlar {
  return Object.fromEntries(kalemler.flatMap((k) =>
    kayitli?.[k.id] == null ? [] : [[k.id, amountToInput(kayitli[k.id])]]));
}

// Türetilen disiplin satırının tutarı yazılır; alt kalemleri bu bütçede düşer.
export function turet<L extends Satir>(
  satirlar: L[], tutarlar: Record<string, string>,
  kalemler: KesifKalemi[], fiyat: (k: KesifKalemi) => number | null,
) {
  const hepsi = new Map<string, { ad: string; t: number[]; adet: number }>();
  for (const k of kalemler) {
    const [kod, ad] = DISIPLIN[k.kategori] ?? DIGER;
    const g = hepsi.get(kod) ?? { ad, t: [], adet: 0 };
    const f = fiyat(k);
    g.adet++;
    if (f != null) g.t.push(lineTotal(k.miktar, f));
    hepsi.set(kod, g);
  }
  const toplam = new Map([...hepsi].filter(([, g]) => g.t.length === g.adet));
  // Başlanmış ama tamamlanmamış disiplinler: kod → "fiyatlı/toplam".
  const eksik = new Map([...hepsi].filter(([, g]) => g.t.length > 0 && g.t.length < g.adet)
    .map(([kod, g]) => [kod, `${g.t.length}/${g.adet}`]));
  const sonuc: L[] = satirlar.filter((l) => !toplam.has(l.parent_code));
  const dusen = satirlar.length - sonuc.length;
  const yeni = { ...tutarlar };
  for (const [kod, g] of toplam) {
    yeni[kod] = amountToInput(sumMoney(g.t));
    if (sonuc.some((l) => l.line_code === kod)) continue;
    const satir = { group_code: "A", line_code: kod, parent_code: "", name: g.ad, kind: "amount", rate_pct: null, amount: 0, note: "" } as Satir as L;
    let son = -1;
    sonuc.forEach((l, i) => { if (l.group_code === "A") son = i; });
    sonuc.splice(son + 1, 0, satir);
  }
  return { satirlar: sonuc, tutarlar: yeni, turetilen: new Set(toplam.keys()), eksik, dusenAltKalem: dusen };
}
