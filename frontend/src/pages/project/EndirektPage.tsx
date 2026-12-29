import { useCallback, useEffect, useState } from "react";
import { api, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../../projects/ProjectContext";
import MoneyInput from "../../components/MoneyInput";
import { amountToInput, trToNumber } from "../../lib/money";
import EndirektGiderler from "./EndirektGiderler";
import PersonelMaaslari from "./PersonelMaaslari";
import MakineKiralari from "./MakineKiralari";

// Endirekt giderler: kalem listesi, planlanan (adet × süre × birim fiyat) ve
// gerçekleşen. Kalem eklenip çıkarılabilir; gider yalnız listedeki kaleme girilir.

type Kategori = { kod: string; ad: string; butce_kodu: string };
export type Kalem = {
  id: string; kategori: string; bolum: string; ad: string; birim: string;
  miktar: number | null; sure: number | null; is_suresince: boolean; birim_fiyat: number | null;
  planlanan: number; gerceklesen: number; maas_gideri?: number; kira_gideri?: number; fatura_gideri?: number;
  hakedis_gideri?: number; taseron?: string;
};

export const inp = "rounded-md border border-beton-800 bg-beton-950 px-2 py-1 text-sm text-beton-200 outline-none focus:border-emniyet-500";
export const para = (v: number) => v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export function hataMetni(e: unknown): string {
  const d = e instanceof RequestError ? Object.values(e.api?.details ?? {}) : [];
  return d.length ? d.join("; ") : e instanceof Error ? e.message : "İşlem başarısız.";
}
type IsSuresi = { ay: number | null; gun: number; kaynak: string };
const toplam = (ks: Kalem[], alan: "planlanan" | "gerceklesen") => ks.reduce((s, k) => s + Math.round(k[alan] * 100), 0) / 100;
// Proje personeli (bütçe B2): birim fiyat aylık brüt maaştır.
const PERSONEL_BUTCE_KODU = "B2";
const metin = (v: number | null) => (v == null ? "" : String(v).replace(".", ","));
const sayi = (s: string) => (s.trim() === "" ? null : trToNumber(s));

export default function EndirektPage() {
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const duzenler = can("budget.edit");
  const [kategoriler, setKategoriler] = useState<Kategori[]>([]);
  const [disiplinler, setDisiplinler] = useState<string[]>([]);
  const [kalemler, setKalemler] = useState<Kalem[]>([]);
  const [isSuresi, setIsSuresi] = useState<IsSuresi | null>(null);
  const [baglanmamis, setBaglanmamis] = useState(0);
  const [baglanmamisKira, setBaglanmamisKira] = useState(0);
  const [yuklendi, setYuklendi] = useState(false);
  const [acik, setAcik] = useState<Set<string>>(new Set());
  const [sadeceGirilen, setSadeceGirilen] = useState(false);
  const [ara, setAra] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const yukle = useCallback(async () => {
    if (!pid) return;
    try {
      const r = await api<{ kategoriler: Kategori[]; kalemler: Kalem[]; is_suresi?: IsSuresi; baglanmamis_maas?: number; baglanmamis_kira?: number; disiplinler?: string[] }>(`/projects/${pid}/endirekt`, { projectId: pid });
      setKategoriler(r.kategoriler);
      setDisiplinler(r.disiplinler ?? []);
      setKalemler(r.kalemler);
      setIsSuresi(r.is_suresi ?? null);
      setBaglanmamis(r.baglanmamis_maas ?? 0);
      setBaglanmamisKira(r.baglanmamis_kira ?? 0);
    } catch (e) {
      setErr(hataMetni(e));
    } finally {
      setYuklendi(true);
    }
  }, [pid]);
  useEffect(() => { setYuklendi(false); setErr(null); yukle(); }, [yukle]);

  if (!pid) return <p className="p-6 text-beton-400">Önce bir proje seçin.</p>;
  if (!yuklendi) return <p className="p-6 text-beton-400">Yükleniyor…</p>;

  async function istek(yol: string, method: "POST" | "DELETE", body?: unknown): Promise<boolean> {
    setErr(null);
    try {
      await api(`/projects/${pid}/endirekt${yol}`, { method, projectId: pid, body });
      await yukle();
      return true;
    } catch (e) {
      setErr(hataMetni(e));
      return false;
    }
  }

  async function sablonYukle() {
    setBusy(true);
    await istek("/sablon", "POST");
    setBusy(false);
  }

  const q = ara.toLocaleLowerCase("tr-TR");
  const suzulen = kalemler.filter((k) =>
    (!sadeceGirilen || k.planlanan > 0 || k.gerceklesen > 0) && (!q || k.ad.toLocaleLowerCase("tr-TR").includes(q)));
  const plan = toplam(kalemler, "planlanan");
  const gercek = toplam(kalemler, "gerceklesen");

  const kart = (ad: string, v: number, cls = "text-beton-100") => (
    <div className="rounded-xl border border-beton-800 bg-beton-900 p-4">
      <div className="text-xs text-beton-400">{ad}</div>
      <div className={`mt-1 text-xl font-semibold tabular-nums ${cls}`}>{para(v)} TL</div>
    </div>
  );

  return (
    <div className="space-y-4 p-4 xl:p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Endirekt Giderler</h1>
          <p className="mt-1 text-sm text-beton-400">Tutarlar KDV hariç. Süre boş bırakılırsa kalem tek sefer sayılır.</p>
        </div>
        {duzenler && (
          <button type="button" onClick={sablonYukle} disabled={busy}
            className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-300 hover:text-beton-100 disabled:opacity-50">
            {kalemler.length === 0 ? "Standart kalem listesini yükle" : "Eksik standart kalemleri ekle"}
          </button>
        )}
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        {kart("Planlanan", plan)}
        {kart("Gerçekleşen", gercek)}
        {kart("Kalan", plan - gercek, plan - gercek < 0 ? "text-red-500" : "text-green-600")}
      </div>

      {isSuresi?.ay ? (
        <p className="rounded-lg border border-beton-800 bg-beton-900 px-4 py-2 text-sm text-beton-300">
          İşin süresi: <b className="text-beton-100">{isSuresi.ay} ay</b> ({isSuresi.gun} gün, {isSuresi.kaynak}).
          “İş süresince” işaretli kalemler bu süreyle çarpılır.
        </p>
      ) : (
        <p className="rounded-lg border border-emniyet-500/40 bg-emniyet-500/10 px-4 py-2 text-sm text-beton-200">
          İşin süresi tanımlı değil. Proje Bilgileri'ne başlangıç ve bitiş tarihi ya da Ana Sözleşme'ye iş süresi girin;
          o zamana kadar süre elle girilen değerdir (boşsa 1).
        </p>
      )}

      {duzenler && <PersonelMaaslari key={`maas-${pid}`} pid={pid} kalemler={kalemler} disiplinler={disiplinler} onDegisti={yukle} />}
      {duzenler && <MakineKiralari key={`kira-${pid}`} pid={pid} kalemler={kalemler} disiplinler={disiplinler} onDegisti={yukle} />}
      {baglanmamisKira > 0 && (
        <p className="text-sm text-amber-400">
          {para(baglanmamisKira)} TL makine kirasının gider yeri seçilmemiş; toplamlara dahil edilmedi.
        </p>
      )}
      {baglanmamis > 0 && (
        <p className="text-sm text-amber-400">
          {para(baglanmamis)} TL maaş giderinin yeri seçilmemiş; toplamlara dahil edilmedi.
        </p>
      )}

      <div className="flex flex-wrap items-center gap-3">
        <input className={inp + " w-56"} placeholder="Kalem ara…" value={ara} onChange={(e) => setAra(e.target.value)} />
        <label className="flex items-center gap-2 text-sm text-beton-300">
          <input type="checkbox" checked={sadeceGirilen} onChange={(e) => setSadeceGirilen(e.target.checked)} /> Yalnız tutar girilenler
        </label>
      </div>
      {err && <p className="text-sm text-red-400">{err}</p>}

      {kategoriler.map((c) => {
        const tum = kalemler.filter((k) => k.kategori === c.kod);
        const gorunen = suzulen.filter((k) => k.kategori === c.kod);
        const ac = acik.has(c.kod) || (!!q && gorunen.length > 0);
        const bolumler = [...new Set(gorunen.map((k) => k.bolum))];
        const p = toplam(tum, "planlanan");
        const g = toplam(tum, "gerceklesen");
        return (
          <section key={c.kod} className="rounded-lg border border-beton-800 bg-beton-900">
            <button type="button" aria-expanded={ac} className="flex w-full flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-left"
              onClick={() => setAcik((s) => { const n = new Set(s); if (!n.delete(c.kod)) n.add(c.kod); return n; })}>
              <span className="flex-1 text-sm font-semibold text-beton-200">{ac ? "▾" : "▸"} {c.ad}
                <span className="ml-2 text-xs font-normal text-beton-500">{tum.length} kalem · bütçe {c.butce_kodu}</span>
              </span>
              <span className="text-xs text-beton-400">Planlanan <b className="tabular-nums text-beton-100">{para(p)} TL</b></span>
              <span className="text-xs text-beton-400">Gerçekleşen <b className={`tabular-nums ${g > p ? "text-red-500" : "text-beton-100"}`}>{para(g)} TL</b></span>
            </button>
            {ac && (
              <div className="overflow-x-auto border-t border-beton-800">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-xs uppercase tracking-wide text-beton-500 whitespace-nowrap">
                      {["Kalem", "Birim", "Miktar", "Süre (ay)",
                        c.butce_kodu === PERSONEL_BUTCE_KODU ? "Brüt maaş (TL/ay)" : "Birim fiyat (TL)",
                        "Planlanan (TL)", "Gerçekleşen (TL)", ""].map((b, i) => (
                        <th key={i} className={`px-2 py-2 font-medium ${i < 2 ? "text-left" : "text-right"}`}>{b}</th>
                      ))}
                    </tr>
                  </thead>
                  {bolumler.map((b) => (
                    <tbody key={b}>
                      {b && <tr><td colSpan={8} className="bg-beton-950/40 px-4 py-1 text-xs font-semibold text-beton-400">{b}</td></tr>}
                      {gorunen.filter((k) => k.bolum === b).map((k) => (
                        <KalemSatiri key={`${k.id}:${k.miktar}:${k.sure}:${k.is_suresince}:${k.birim_fiyat}:${k.ad}`} isAy={isSuresi?.ay ?? null} k={k} pid={pid} duzenler={duzenler}
                          istek={istek} yukle={yukle} fiyatAdi={c.butce_kodu === PERSONEL_BUTCE_KODU ? "brüt maaş" : "birim fiyat"} />
                      ))}
                    </tbody>
                  ))}
                </table>
                {gorunen.length === 0 && (
                  <p className="px-4 py-3 text-sm text-beton-400">{tum.length === 0 ? "Bu başlıkta henüz kalem yok." : "Süzgece uyan kalem yok."}</p>
                )}
                {duzenler && <KalemEkle kategori={c.kod} bolumler={[...new Set(tum.map((k) => k.bolum).filter(Boolean))]} istek={istek} />}
              </div>
            )}
          </section>
        );
      })}
    </div>
  );
}

type Istek = (yol: string, method: "POST" | "DELETE", body?: unknown) => Promise<boolean>;

function KalemSatiri({ k, pid, duzenler, istek, yukle, fiyatAdi, isAy }: {
  k: Kalem; pid: string; duzenler: boolean; istek: Istek; yukle: () => Promise<void>; fiyatAdi: string; isAy: number | null;
}) {
  const [ad, setAd] = useState(k.ad);
  const [miktar, setMiktar] = useState(metin(k.miktar));
  const [sure, setSure] = useState(metin(k.sure));
  const [fiyat, setFiyat] = useState(k.birim_fiyat == null ? "" : amountToInput(k.birim_fiyat));
  const [giderAcik, setGiderAcik] = useState(false);
  const [adDuzenle, setAdDuzenle] = useState(false);

  // İş süresince kalemde süre işten gelir; birimi "ay" olanda miktar da sorulmaz.
  const suresince = k.is_suresince && isAy != null;
  const miktarSorulmaz = suresince && k.birim === "ay";
  const govde = () => ({ id: k.id, kategori: k.kategori, bolum: k.bolum, ad, birim: k.birim,
    miktar: sayi(miktar), sure: sayi(sure), birim_fiyat: sayi(fiyat), is_suresince: k.is_suresince });

  // Odak satırdan çıkınca, değişiklik varsa kaydedilir.
  function kaydet(e: React.FocusEvent<HTMLTableRowElement>) {
    if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
    const yeni = { miktar: sayi(miktar), sure: sayi(sure), birim_fiyat: sayi(fiyat) };
    if (ad.trim() === k.ad && yeni.miktar === k.miktar && yeni.sure === k.sure && yeni.birim_fiyat === k.birim_fiyat) return;
    istek("/kalemler", "POST", govde());
  }

  const sayiKutusu = (v: string, set: (s: string) => void, etiket: string) => (
    <input className={inp + " w-16 text-right"} inputMode="decimal" aria-label={`${k.ad} ${etiket}`} value={v} disabled={!duzenler}
      onChange={(e) => set(e.target.value.replace(/[^\d,]/g, ""))} />
  );

  return (
    <>
      <tr className="border-t border-beton-800" onBlur={kaydet}>
        <td className="w-full min-w-[220px] py-1 px-3">
          {adDuzenle ? (
            <input className={inp + " w-full min-w-[150px]"} aria-label="Kalem adı" autoFocus value={ad}
              onChange={(e) => setAd(e.target.value)} />
          ) : duzenler ? (
            <button type="button" title="Adı düzenle" onClick={() => setAdDuzenle(true)} className="text-left text-beton-200 hover:underline">{ad}</button>
          ) : (
            <span className="text-beton-200">{k.ad}</span>
          )}
          {k.taseron && <div className="text-[11px] text-beton-500">Taşeron: {k.taseron}</div>}
        </td>
        <td className="whitespace-nowrap px-3 text-left text-beton-400">{k.birim}</td>
        <td className="px-2 text-right">{miktarSorulmaz ? <span className="text-beton-500">—</span> : sayiKutusu(miktar, setMiktar, "miktar")}</td>
        <td className="px-2 text-right">
          <div className="flex items-center justify-end gap-2 whitespace-nowrap">
            <label className="flex items-center gap-1 text-xs text-beton-400">
              <input type="checkbox" checked={k.is_suresince} disabled={!duzenler} aria-label={`${k.ad} iş süresince`}
                onChange={(e) => istek("/kalemler", "POST", { ...govde(), is_suresince: e.target.checked })} />
              İş süresince
            </label>
            {suresince
              ? <span className="inline-block w-16 pr-2 text-right tabular-nums text-beton-100">{isAy}</span>
              : sayiKutusu(sure, setSure, "süre")}
          </div>
        </td>
        <td className="px-3">
          <div className="flex items-center justify-end gap-1.5" aria-label={fiyatAdi}>
            <MoneyInput className={inp + " w-28 text-right"} testId={`fiyat-${k.id}`} value={fiyat} disabled={!duzenler} onChange={setFiyat} />
            <span className="text-xs text-beton-500">TL</span>
          </div>
        </td>
        <td className="whitespace-nowrap px-3 text-right tabular-nums text-beton-100">{para(k.planlanan)} TL</td>
        <td className="whitespace-nowrap px-3 text-right tabular-nums text-beton-300">
          {para(k.gerceklesen)} TL
          {!!k.maas_gideri && <div className="text-[11px] text-beton-500">{para(k.maas_gideri)} maaş</div>}
          {!!k.fatura_gideri && <div className="text-[11px] text-beton-500">{para(k.fatura_gideri)} sipariş faturası</div>}
          {!!k.hakedis_gideri && <div className="text-[11px] text-beton-500">{para(k.hakedis_gideri)} taşeron hakedişi</div>}
          {!!k.kira_gideri && <div className="text-[11px] text-beton-500">{para(k.kira_gideri)} kira</div>}
        </td>
        <td className="whitespace-nowrap py-1 pl-1 pr-3 text-right text-xs leading-5">
          <button type="button" onClick={() => setGiderAcik(!giderAcik)} className="text-emniyet-400 hover:underline">
            {duzenler ? "Gider / Taşeron" : "Giderler"}
          </button>
          {duzenler && (
            <button type="button" className="block w-full text-right text-red-400 hover:underline"
              onClick={() => { if (window.confirm(`"${k.ad}" kalemi silinsin mi?`)) istek(`/kalemler/${k.id}`, "DELETE"); }}>Sil</button>
          )}
        </td>
      </tr>
      {giderAcik && (
        <tr>
          <td colSpan={8} className="bg-beton-950/40 px-4 py-3">
            <EndirektGiderler projectId={pid} kalem={k} duzenler={duzenler} onDegisti={yukle} />
          </td>
        </tr>
      )}
    </>
  );
}

function KalemEkle({ kategori, bolumler, istek }: { kategori: string; bolumler: string[]; istek: Istek }) {
  const [f, setF] = useState<{ ad: string; bolum: string; birim: string } | null>(null);
  if (!f) {
    return (
      <div className="border-t border-beton-800 px-4 py-2">
        <button type="button" onClick={() => setF({ ad: "", bolum: bolumler[0] ?? "", birim: "adet" })} className="text-xs text-emniyet-400 hover:underline">+ Kalem ekle</button>
      </div>
    );
  }
  return (
    <form className="flex flex-wrap items-center gap-2 border-t border-beton-800 px-4 py-2"
      onSubmit={async (e) => { e.preventDefault(); if (await istek("/kalemler", "POST", { kategori, ...f })) setF(null); }}>
      <input className={inp + " min-w-[220px] flex-1"} placeholder="Kalem adı *" autoFocus value={f.ad} onChange={(e) => setF({ ...f, ad: e.target.value })} />
      <input className={inp} placeholder="Bölüm" list={`bolum-${kategori}`} value={f.bolum} onChange={(e) => setF({ ...f, bolum: e.target.value })} />
      <datalist id={`bolum-${kategori}`}>{bolumler.map((b) => <option key={b} value={b} />)}</datalist>
      <input className={inp + " w-24"} placeholder="Birim" value={f.birim} onChange={(e) => setF({ ...f, birim: e.target.value })} />
      <button type="submit" disabled={!f.ad.trim()} className="rounded-md bg-emniyet-500 px-3 py-1 text-xs font-medium text-white-solid disabled:opacity-50">Ekle</button>
      <button type="button" onClick={() => setF(null)} className="text-xs text-beton-400">Vazgeç</button>
    </form>
  );
}
