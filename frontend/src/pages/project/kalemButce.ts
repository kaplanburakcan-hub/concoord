// Keşif kalemi bazında bütçe: kalem birim fiyatlarından disiplin (A) satırları
// türetilir. Kalemi olmayan disiplin satırları elle girilmeye devam eder.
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

// Kayıtlı fiyatı olmayan (sonradan eklenen) kalem keşif fiyatıyla gelir.
export function fiyatlariDoldur(kalemler: KesifKalemi[], kayitli: KayitliFiyatlar): Fiyatlar {
  return Object.fromEntries(kalemler.map((k) => [k.id, amountToInput(kayitli?.[k.id] ?? k.birim_fiyat)]));
}

// Türetilen disiplin satırının tutarı yazılır; alt kalemleri bu bütçede düşer.
export function turet<L extends Satir>(
  satirlar: L[], tutarlar: Record<string, string>,
  kalemler: KesifKalemi[], fiyat: (k: KesifKalemi) => number,
) {
  const toplam = new Map<string, { ad: string; t: number[] }>();
  for (const k of kalemler) {
    const [kod, ad] = DISIPLIN[k.kategori] ?? DIGER;
    const g = toplam.get(kod) ?? { ad, t: [] };
    g.t.push(lineTotal(k.miktar, fiyat(k)));
    toplam.set(kod, g);
  }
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
  return { satirlar: sonuc, tutarlar: yeni, turetilen: new Set(toplam.keys()), dusenAltKalem: dusen };
}
