// Yüklenicinin kendi personelinin brüt maaşı ve gider yeri (endirekt kalem ya da direkt
// disiplin). Tahakkuk sunucuda hesaplanır.
import { useCallback, useEffect, useState } from "react";
import { api } from "../../api/client";
import DirektSecenekleri from "../../components/DirektSecenekleri";
import MoneyInput from "../../components/MoneyInput";
import { amountToInput, trToNumber } from "../../lib/money";
import { hataMetni, inp, para, type Kalem } from "./EndirektPage";

type Satir = {
  personel_id: string; ad_soyad: string; gorev: string; baslangic: string; bitis: string;
  kalem_id: string; brut: number; gecerli_tarih: string; toplam: number; uyari: string;
};

const tarih = (s: string) => (s ? s.split("-").reverse().join(".") : "");
const bugun = () => new Date().toLocaleDateString("sv-SE");
const kucuk = (s: string) => s.toLocaleLowerCase("tr-TR").trim();

export default function PersonelMaaslari({ pid, kalemler, disiplinler, onDegisti }: {
  pid: string; kalemler: Kalem[]; disiplinler: string[]; onDegisti: () => void;
}) {
  const [acik, setAcik] = useState(false);
  const [liste, setListe] = useState<Satir[]>([]);
  const [katsayi, setKatsayi] = useState("1");
  const [kayitliKatsayi, setKayitliKatsayi] = useState("1");
  const [err, setErr] = useState<string | null>(null);
  const personelKalemleri = kalemler.filter((k) => k.kategori === "proje_personel" || k.kategori === "dolayli_personel");

  const yukle = useCallback(async () => {
    try {
      const r = await api<{ katsayi: number; personel: Satir[] }>(`/projects/${pid}/endirekt/maaslar`, { projectId: pid });
      setListe(r.personel);
      setKatsayi(String(r.katsayi).replace(".", ","));
      setKayitliKatsayi(String(r.katsayi).replace(".", ","));
    } catch (e) {
      setErr(hataMetni(e));
    }
  }, [pid]);
  useEffect(() => { setListe([]); setErr(null); yukle(); }, [yukle]);

  async function yaz(yol: string, body: unknown) {
    setErr(null);
    try {
      await api(`/projects/${pid}/endirekt${yol}`, { method: "PUT", projectId: pid, body });
      await yukle();
      onDegisti();
    } catch (e) {
      setErr(hataMetni(e));
    }
  }

  const toplam = liste.reduce((s, m) => s + Math.round(m.toplam * 100), 0) / 100;

  return (
    <section className="rounded-lg border border-beton-800 bg-beton-900">
      <button type="button" aria-expanded={acik} onClick={() => setAcik(!acik)}
        className="flex w-full flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-left">
        <span className="flex-1 text-sm font-semibold text-beton-200">{acik ? "▾" : "▸"} Personel maaşları
          <span className="ml-2 text-xs font-normal text-beton-500">{liste.length} yüklenici personeli · direkt ya da endirekt gidere otomatik işler</span>
        </span>
        <span className="text-xs text-beton-400">Bugüne kadar <b className="tabular-nums text-beton-100">{para(toplam)} TL</b></span>
      </button>
      {acik && (
        <div className="border-t border-beton-800">
          <div className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm text-beton-300">
            <label className="flex items-center gap-2">İşveren maliyeti katsayısı
              <input className={inp + " w-20 text-right"} inputMode="decimal" data-testid="isveren-katsayisi" value={katsayi}
                onChange={(e) => setKatsayi(e.target.value.replace(/[^\d,]/g, ""))} />
            </label>
            {katsayi !== kayitliKatsayi && (
              <button type="button" onClick={() => yaz("/katsayi", { katsayi: trToNumber(katsayi) })}
                className="rounded-md bg-emniyet-500 px-2 py-1 text-xs font-medium text-white-solid">Kaydet</button>
            )}
            <span className="text-xs text-beton-500">Gider = brüt maaş × katsayı (ör. 1,225). Puantajdan bağımsızdır; taşeron personeli dahil değildir.</span>
          </div>
          {err && <p className="px-4 pb-2 text-sm text-red-400">{err}</p>}
          {liste.length === 0 ? (
            <p className="px-4 pb-3 text-sm text-beton-400">
              Yüklenici personeli yok. Personel Yönetimi'nden taşerona bağlı olmayan personel ekleyin.
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-y border-beton-800 text-xs uppercase tracking-wide text-beton-500 whitespace-nowrap">
                    {["Personel", "Başlangıç – çıkış", "Gider yeri", "Aylık brüt maaş (TL)", "Geçerlilik", "Bugüne kadar (TL)"].map((b, i) => (
                      <th key={b} className={`px-3 py-2 font-medium ${i >= 3 && i !== 4 ? "text-right" : "text-left"}`}>{b}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {liste.map((m) => (
                    <MaasSatiri key={`${m.personel_id}:${m.kalem_id}:${m.brut}:${m.gecerli_tarih}`} m={m}
                      kalemler={personelKalemleri} disiplinler={disiplinler} yaz={yaz} />
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className="border-t border-beton-800 px-4 py-2 text-xs text-beton-500">
            Zam girerken yeni tutarı ve geçerli olacağı tarihi yazın; önceki aylar eski maaşla kalır. Ayrılan personeli silmeyin,
            SGK çıkış tarihi girin: silinen kişinin geçmiş maaş gideri de düşer. Aynı maaşı "Gider" ile ayrıca girmeyin.
          </p>
        </div>
      )}
    </section>
  );
}

function MaasSatiri({ m, kalemler, disiplinler, yaz }: { m: Satir; kalemler: Kalem[]; disiplinler: string[]; yaz: (yol: string, body: unknown) => void }) {
  // Kalem seçilmemişse görevle aynı adlı kalem önerilir (kaydedilince yazılır).
  const oneri = m.kalem_id || kalemler.find((k) => kucuk(k.ad) === kucuk(m.gorev))?.id || "";
  const [kalem, setKalem] = useState(oneri);
  const [brut, setBrut] = useState(m.gecerli_tarih ? amountToInput(m.brut) : "");
  const [gecerli, setGecerli] = useState(m.gecerli_tarih || m.baslangic);
  const degisti = kalem !== m.kalem_id || (brut !== "" && (trToNumber(brut) !== m.brut || gecerli !== m.gecerli_tarih));

  function kaydet() {
    const tutarDegisti = brut !== "" && (!m.gecerli_tarih || trToNumber(brut) !== m.brut || gecerli !== m.gecerli_tarih);
    // Yalnız tutar değiştiyse zam bugünden geçerli sayılır; geçmiş korunur.
    const tarihi = tutarDegisti && m.gecerli_tarih && gecerli === m.gecerli_tarih ? bugun() : gecerli;
    yaz(`/maaslar/${m.personel_id}`, { kalem_id: kalem, ...(tutarDegisti ? { brut: trToNumber(brut), gecerli_tarih: tarihi } : {}) });
  }

  return (
    <tr className="border-b border-beton-800/50">
      <td className="px-3 py-1.5 text-beton-200">
        {m.ad_soyad}
        <div className="text-xs text-beton-500">{m.gorev}</div>
        {m.uyari && <div className="text-xs text-amber-400">{m.uyari}</div>}
      </td>
      <td className="whitespace-nowrap px-3 text-xs text-beton-400">{tarih(m.baslangic)} – {tarih(m.bitis) || "devam"}</td>
      <td className="px-3">
        <select className={inp + " w-56"} aria-label={`${m.ad_soyad} gider yeri`} value={kalem} onChange={(e) => setKalem(e.target.value)}>
          <option value="">Seçilmedi</option>
          <DirektSecenekleri disiplinler={disiplinler} />
          {kalemler.map((k) => <option key={k.id} value={k.id}>{k.bolum ? `${k.bolum} · ` : ""}{k.ad}</option>)}
        </select>
      </td>
      <td className="px-3">
        <div className="flex items-center justify-end gap-1.5">
          <MoneyInput className={inp + " w-28 text-right"} testId={`maas-${m.personel_id}`} value={brut} onChange={setBrut} />
          <span className="text-xs text-beton-500">TL</span>
        </div>
      </td>
      <td className="px-3">
        <input type="date" className={inp} aria-label={`${m.ad_soyad} maaş geçerlilik tarihi`} value={gecerli} onChange={(e) => setGecerli(e.target.value)} />
      </td>
      <td className="whitespace-nowrap px-3 text-right tabular-nums text-beton-100">
        {para(m.toplam)} TL
        {degisti && <button type="button" onClick={kaydet} className="ml-3 rounded-md bg-emniyet-500 px-2 py-1 text-xs font-medium text-white-solid">Kaydet</button>}
      </td>
    </tr>
  );
}
