import { ilMerkezi } from "./trGeo";
import { turkiyeMi, ulkeKodu } from "./countries";

export type ProjeKonumu = {
  ulke?: string | null; il?: string | null; ilce?: string | null;
  enlem?: number | null; boylam?: number | null; location?: string | null;
};

export type Nokta = { lat: number; lon: number };

// Listelerde / raporlarda gösterilen tek satırlık konum metni.
export function konumMetni(ulke: string, il: string, ilce: string): string {
  if (turkiyeMi(ulke)) return [ilce, il].filter(Boolean).join(", ");
  return [il, ulke].filter(Boolean).join(", ");
}

type Sonuc = { latitude: number; longitude: number; admin1?: string; country_code?: string };

async function ara(ad: string, ulke: string | null): Promise<Sonuc[]> {
  try {
    const res = await fetch(
      `https://geocoding-api.open-meteo.com/v1/search?name=${encodeURIComponent(ad)}&count=20&language=tr&format=json` +
        (ulke ? `&countryCode=${ulke}` : "")
    );
    const j = await res.json();
    const liste: Sonuc[] = j?.results ?? [];
    return ulke ? liste.filter((r) => r.country_code === ulke) : liste;
  } catch {
    return [];
  }
}

const sade = (s?: string) => (s || "").toLocaleLowerCase("tr").replace(/ı/g, "i").normalize("NFD").replace(/[\u0300-\u036f]/g, "");

// Projenin koordinatı. Sırasıyla: elle girilen koordinat → Türkiye'de ilçe
// (yalnızca seçili ildeki eşleşme), bulunamazsa il merkezi → yurt dışında
// ülke içinde şehir → eski kayıtlarda serbest lokasyon metni.
export async function projeNoktasi(p: ProjeKonumu): Promise<Nokta | null> {
  if (p.enlem != null && p.boylam != null) return { lat: p.enlem, lon: p.boylam };
  const il = p.il?.trim();
  if (il) {
    if (turkiyeMi(p.ulke)) {
      const ilce = p.ilce?.trim();
      if (ilce && ilce !== "Merkez") {
        const r = (await ara(ilce, "TR")).find((x) => sade(x.admin1).includes(sade(il)));
        if (r) return { lat: r.latitude, lon: r.longitude };
      }
      const m = ilMerkezi(il);
      if (m) return m;
    }
    const r = (await ara(il, ulkeKodu(p.ulke) ?? (turkiyeMi(p.ulke) ? "TR" : null)))[0];
    return r ? { lat: r.latitude, lon: r.longitude } : null;
  }
  const metin = p.location?.split(/[/,]/)[0].trim();
  if (!metin) return null;
  const m = ilMerkezi(metin);
  if (m) return m;
  const r = (await ara(metin, "TR"))[0];
  return r ? { lat: r.latitude, lon: r.longitude } : null;
}

// Google Haritalar / OpenStreetMap bağlantısından ya da "39.92, 32.85"
// metninden koordinat ayıklar.
export function koordinatAyikla(metin: string): Nokta | null {
  let s = metin.trim();
  try { s = decodeURIComponent(s); } catch { /* ham metinle devam */ }
  const sayi = "(-?\\d{1,3}(?:\\.\\d+)?)";
  const desenler = [
    new RegExp(`!3d${sayi}!4d${sayi}`),                         // Google: yer işareti
    new RegExp(`[?&](?:q|query|ll|destination)=${sayi},\\s*\\+?${sayi}`),
    new RegExp(`/(?:search|place|dir)/${sayi},\\s*\\+?${sayi}`),
    new RegExp(`@${sayi},${sayi}`),                             // Google: ekran merkezi
    new RegExp(`mlat=${sayi}&mlon=${sayi}`),                    // OSM işaretçi
    new RegExp(`#map=\\d+/${sayi}/${sayi}`),                    // OSM ekran merkezi
    /^\(?\s*(-?\d{1,2}\.\d+)\s*[,; ]\s*(-?\d{1,3}\.\d+)\s*\)?$/, // düz koordinat
  ];
  for (const d of desenler) {
    const m = s.match(d);
    if (!m) continue;
    const lat = Number(m[1]), lon = Number(m[2]);
    if (Math.abs(lat) <= 90 && Math.abs(lon) <= 180) return { lat, lon };
  }
  return null;
}
