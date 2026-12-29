// Projeye atanmış kiralık makineler: gider yeri (direkt disiplin ya da endirekt
// kalem), kira anlaşması ve faturalar. Maliyet sunucuda hesaplanır.
import { useCallback, useEffect, useState } from "react";
import { api } from "../../api/client";
import DirektSecenekleri from "../../components/DirektSecenekleri";
import MoneyInput from "../../components/MoneyInput";
import { amountToInput, trToNumber } from "../../lib/money";
import { hataMetni, inp, para, type Kalem } from "./EndirektPage";

type Fatura = { id: string; donem_bas: string; donem_bit: string; tutar: number; fatura_no: string; odeme_tarihi: string };
type Satir = {
  atama_id: string; ad: string; plaka: string; tedarikci: string; baslangic: string; bitis: string;
  kalem_id: string; ucret_tipi: string; ucret: number; gecerli_tarih: string; toplam: number; faturalar: Fatura[];
};
type Istek = (yol: string, method: "PUT" | "POST" | "DELETE", body?: unknown) => Promise<boolean>;

const tarih = (s: string) => (s ? s.split("-").reverse().join(".") : "");
const bugun = () => new Date().toLocaleDateString("sv-SE");
const kucuk = (s: string) => s.toLocaleLowerCase("tr-TR").trim();
const dugme = "rounded-md bg-emniyet-500 px-2 py-1 text-xs font-medium text-white-solid disabled:opacity-50";

export default function MakineKiralari({ pid, kalemler, disiplinler, onDegisti }: { pid: string; kalemler: Kalem[]; disiplinler: string[]; onDegisti: () => void }) {
  const [acik, setAcik] = useState(false);
  const [liste, setListe] = useState<Satir[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const makineKalemleri = kalemler.filter((k) => k.kategori === "arac_makine");

  const yukle = useCallback(async () => {
    try {
      const r = await api<{ makineler: Satir[] }>(`/projects/${pid}/endirekt/kiralar`, { projectId: pid });
      setListe(r.makineler);
    } catch (e) {
      setErr(hataMetni(e));
    }
  }, [pid]);
  useEffect(() => { setListe([]); setErr(null); yukle(); }, [yukle]);

  const istek: Istek = async (yol, method, body) => {
    setErr(null);
    try {
      await api(`/projects/${pid}/endirekt${yol}`, { method, projectId: pid, body });
      await yukle();
      onDegisti();
      return true;
    } catch (e) {
      setErr(hataMetni(e));
      return false;
    }
  };

  const toplam = liste.reduce((s, m) => s + Math.round(m.toplam * 100), 0) / 100;

  return (
    <section className="rounded-lg border border-beton-800 bg-beton-900">
      <button type="button" aria-expanded={acik} onClick={() => setAcik(!acik)}
        className="flex w-full flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-left">
        <span className="flex-1 text-sm font-semibold text-beton-200">{acik ? "▾" : "▸"} Makine kiraları
          <span className="ml-2 text-xs font-normal text-beton-500">{liste.length} kiralık makine · direkt ya da endirekt gidere otomatik işler</span>
        </span>
        <span className="text-xs text-beton-400">Bugüne kadar <b className="tabular-nums text-beton-100">{para(toplam)} TL</b></span>
      </button>
      {acik && (
        <div className="border-t border-beton-800">
          {err && <p className="px-4 py-2 text-sm text-red-400">{err}</p>}
          {liste.length === 0 ? (
            <p className="px-4 py-3 text-sm text-beton-400">
              Bu projeye atanmış kiralık makine yok. Makine/Ekipman sayfasından "kiralık" makine ekleyin.
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-beton-800 text-xs uppercase tracking-wide text-beton-500 whitespace-nowrap">
                    {["Makine", "Kira dönemi", "Gider yeri", "Anlaşma", "Ücret (TL)", "Geçerlilik", "Bugüne kadar (TL)"].map((b, i) => (
                      <th key={b} className={`px-3 py-2 font-medium ${i === 4 || i === 6 ? "text-right" : "text-left"}`}>{b}</th>
                    ))}
                  </tr>
                </thead>
                {liste.map((m) => (
                  <KiraSatiri key={`${m.atama_id}:${m.kalem_id}:${m.ucret}:${m.ucret_tipi}:${m.gecerli_tarih}:${m.baslangic}:${m.bitis}`}
                    m={m} kalemler={makineKalemleri} disiplinler={disiplinler} istek={istek} />
                ))}
              </table>
            </div>
          )}
          <p className="border-t border-beton-800 px-4 py-2 text-xs text-beton-500">
            Fatura girilmese de kira işler; girilen faturanın dönemi hesaptan çıkar, yerine fatura tutarı yazılır. Makine iade
            edilince kira bitiş tarihini girin. Ücret KDV hariçtir. Aynı kirayı "Gider" ile ayrıca girmeyin.
          </p>
        </div>
      )}
    </section>
  );
}

function KiraSatiri({ m, kalemler, disiplinler, istek }: { m: Satir; kalemler: Kalem[]; disiplinler: string[]; istek: Istek }) {
  // Kalem seçilmemişse adı makine adında geçen kalem önerilir (en uzun eşleşme).
  const oneri = m.kalem_id || [...kalemler].sort((a, b) => b.ad.length - a.ad.length)
    .find((k) => kucuk(m.ad).includes(kucuk(k.ad)))?.id || "";
  const [kalem, setKalem] = useState(oneri);
  const [bas, setBas] = useState(m.baslangic);
  const [bit, setBit] = useState(m.bitis);
  const [tip, setTip] = useState(m.ucret_tipi || "aylik");
  const [ucret, setUcret] = useState(m.ucret ? amountToInput(m.ucret) : "");
  const [gecerli, setGecerli] = useState(m.gecerli_tarih || m.baslangic);
  const [faturaAcik, setFaturaAcik] = useState(false);

  const ucretDegisti = ucret !== "" && (trToNumber(ucret) !== m.ucret || tip !== m.ucret_tipi || (!!m.gecerli_tarih && gecerli !== m.gecerli_tarih));
  const degisti = kalem !== m.kalem_id || bas !== m.baslangic || bit !== m.bitis || ucretDegisti;

  function kaydet() {
    // Yalnız ücret değiştiyse yeni ücret bugünden geçerli sayılır; geçmiş korunur.
    const tarihi = m.gecerli_tarih && gecerli === m.gecerli_tarih ? bugun() : gecerli;
    istek(`/kiralar/${m.atama_id}`, "PUT", {
      kalem_id: kalem,
      baslangic: bas, bitis: bit,
      ...(ucretDegisti ? { tip, ucret: trToNumber(ucret), gecerli_tarih: tarihi } : {}),
    });
  }

  return (
    <tbody>
      <tr className="border-b border-beton-800/50">
        <td className="min-w-[180px] px-3 py-1.5 text-beton-200">
          {m.ad}
          <div className="text-xs text-beton-500">{[m.plaka, m.tedarikci].filter(Boolean).join(" · ")}</div>
          <button type="button" onClick={() => setFaturaAcik(!faturaAcik)} className="text-xs text-emniyet-400 hover:underline">
            Faturalar ({m.faturalar.length})
          </button>
        </td>
        <td className="space-y-1 px-3 py-1.5">
          <input type="date" className={inp + " block"} aria-label={`${m.ad} kira başlangıcı`} value={bas} onChange={(e) => setBas(e.target.value)} />
          <input type="date" className={inp + " block"} aria-label={`${m.ad} kira bitişi`} value={bit} onChange={(e) => setBit(e.target.value)} />
        </td>
        <td className="px-3">
          <select className={inp + " w-52"} aria-label={`${m.ad} gider yeri`} value={kalem} onChange={(e) => setKalem(e.target.value)}>
            <option value="">Seçilmedi</option>
            <DirektSecenekleri disiplinler={disiplinler} />
            {kalemler.map((k) => <option key={k.id} value={k.id}>{k.bolum ? `${k.bolum} · ` : ""}{k.ad}</option>)}
          </select>
        </td>
        <td className="px-3">
          <select className={inp} aria-label={`${m.ad} anlaşma tipi`} value={tip} onChange={(e) => setTip(e.target.value)}>
            <option value="aylik">Aylık</option>
            <option value="gunluk">Günlük</option>
          </select>
        </td>
        <td className="px-3">
          <div className="flex items-center justify-end gap-1.5">
            <MoneyInput className={inp + " w-28 text-right"} testId={`kira-${m.atama_id}`} value={ucret} onChange={setUcret} />
            <span className="whitespace-nowrap text-xs text-beton-500">TL/{tip === "aylik" ? "ay" : "gün"}</span>
          </div>
        </td>
        <td className="px-3">
          <input type="date" className={inp} aria-label={`${m.ad} ücret geçerlilik tarihi`} value={gecerli} onChange={(e) => setGecerli(e.target.value)} />
          {!m.gecerli_tarih && m.ucret > 0 && <div className="text-[11px] text-beton-500">makine kartındaki ücret</div>}
        </td>
        <td className="whitespace-nowrap px-3 text-right tabular-nums text-beton-100">
          {para(m.toplam)} TL
          {degisti && <button type="button" onClick={kaydet} className={dugme + " ml-3"}>Kaydet</button>}
        </td>
      </tr>
      {faturaAcik && (
        <tr>
          <td colSpan={7} className="bg-beton-950/40 px-4 py-3">
            <Faturalar m={m} istek={istek} />
          </td>
        </tr>
      )}
    </tbody>
  );
}

function Faturalar({ m, istek }: { m: Satir; istek: Istek }) {
  const bos = { donem_bas: "", donem_bit: "", fatura_no: "", odeme_tarihi: "" };
  const [f, setF] = useState(bos);
  const [tutar, setTutar] = useState("");
  const alan = (ad: keyof typeof bos, etiket: string, type = "date") => (
    <label className="text-xs text-beton-500">{etiket}
      <input type={type} className={inp + " mt-0.5 block"} data-testid={`fatura-${ad}`} value={f[ad]}
        onChange={(e) => setF({ ...f, [ad]: e.target.value })} />
    </label>
  );
  return (
    <div className="space-y-2">
      {m.faturalar.map((x) => (
        <div key={x.id} className="flex flex-wrap items-center gap-x-4 text-xs text-beton-300">
          <span>{tarih(x.donem_bas)} – {tarih(x.donem_bit)}</span>
          <b className="tabular-nums text-beton-100">{para(x.tutar)} TL</b>
          {x.fatura_no && <span>Fatura {x.fatura_no}</span>}
          <span>{x.odeme_tarihi ? `Ödeme ${tarih(x.odeme_tarihi)}` : "Ödeme tarihi yok"}</span>
          <button type="button" className="text-red-400 hover:underline"
            onClick={() => { if (window.confirm("Bu kira faturası silinsin mi?")) istek(`/kira-faturalari/${x.id}`, "DELETE"); }}>Sil</button>
        </div>
      ))}
      <form className="flex flex-wrap items-end gap-2" onSubmit={async (e) => {
        e.preventDefault();
        if (await istek(`/kiralar/${m.atama_id}/faturalar`, "POST", { ...f, tutar: trToNumber(tutar) })) { setF(bos); setTutar(""); }
      }}>
        {alan("donem_bas", "Dönem başı")}
        {alan("donem_bit", "Dönem sonu")}
        <label className="text-xs text-beton-500">Tutar (TL, KDV hariç)
          <MoneyInput className={inp + " mt-0.5 block w-32 text-right"} testId="fatura-tutar" value={tutar} onChange={setTutar} />
        </label>
        {alan("fatura_no", "Fatura no", "text")}
        {alan("odeme_tarihi", "Ödeme tarihi")}
        <button type="submit" disabled={!f.donem_bas || !f.donem_bit || !tutar} className={dugme}>Fatura ekle</button>
      </form>
    </div>
  );
}
