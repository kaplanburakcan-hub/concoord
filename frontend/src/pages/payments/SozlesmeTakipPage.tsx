import { Fragment, useEffect, useMemo, useState } from "react";
import { api, describeLoadError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { lineTotal, sumMoney } from "../../lib/money";
import { useProjects } from "../ProjectContext";

// Sözleşme Takip — Proje Keşfi kalemlerinin karşısında, o imalat için
// sözleşme yapılmış taşeron(lar)ı ve sözleşme bilgilerini gösterir.
// İki katmanlı eşleştirme: Proje Keşfi'nde "Taşeron Ata" ile bağlanmış
// kalemler (work_item_id doluysa) KESİN sayılır; bağlanmamışlar için eski
// davranışa (poz_no birebir eşleşmesi, tahmini) düşülür — hiçbir yeni veri
// girişi/yazma yok, salt okunur çapraz rapor
// (bkz. backend internal/payments/sozlesme_takip.go).

type Eslesme = {
  taseron_adi: string;
  sozlesme_no?: string;
  sozlesme_turu?: string;
  sozlesme_tarihi?: string;
  kesin: boolean;
  birim_fiyat?: number;
};
type Atama = { component: "malzeme" | "iscilik"; source: string; name: string; unit_price?: number; contract_no?: string };
type Item = {
  id: string;
  kategori: string;
  poz_no: string;
  tanim: string;
  birim: string;
  miktar: number;
  eslesmeler: Eslesme[];
  atamalar?: Atama[] | null;
  birim_fiyat?: number;
  malzeme_birim_fiyat?: number;
  iscilik_birim_fiyat?: number;
};

const KAYNAK: Record<string, string> = { taseron: "Taşeron", tedarikci: "Tedarikçi", stok: "Stoktan", ekip: "Ekip" };
const atama = (it: Item, c: Atama["component"]) => it.atamalar?.find((a) => a.component === c);
// Birlikte (tek anlaşma) atama her iki bileşeni de kapsar.
const malzemeVar = (it: Item) => it.eslesmeler.length > 0 || !!atama(it, "malzeme");
const iscilikVar = (it: Item) => it.eslesmeler.length > 0 || !!atama(it, "iscilik");

const DURUMLAR = [
  ["tumu", "Tümü", () => true],
  ["tam", "Tamamı anlaşılmış", (it: Item) => malzemeVar(it) && iscilikVar(it)],
  ["malzeme-eksik", "Malzemesi anlaşılmamış", (it: Item) => !malzemeVar(it)],
  ["iscilik-eksik", "İşçiliği anlaşılmamış", (it: Item) => !iscilikVar(it)],
  ["hic", "Hiç anlaşılmamış", (it: Item) => !malzemeVar(it) && !iscilikVar(it)],
] as const;

// Anlaşılan tutar, keşif metrajı üzerinden; fiyatın tamamı bilinmiyorsa null.
function anlasilanTutar(it: Item): number | null {
  if (it.eslesmeler.length > 0) {
    const f = it.eslesmeler.length === 1 ? it.eslesmeler[0].birim_fiyat : undefined;
    return f == null ? null : lineTotal(it.miktar, f);
  }
  const m = atama(it, "malzeme")?.unit_price, i = atama(it, "iscilik")?.unit_price;
  return m == null || i == null ? null : lineTotal(it.miktar, sumMoney([m, i]));
}

const para = (n: number) => n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function Fark({ kesif, anlasilan }: { kesif: number; anlasilan: number }) {
  const f = sumMoney([kesif, -anlasilan]);
  if (f === 0) return <span className="text-beton-400">aynı</span>;
  return f > 0
    ? <span className="text-green-500">{para(f)} altında</span>
    : <span className="text-red-400">{para(-f)} üstünde</span>;
}

function Bilesen({ a, kesifFiyat }: { a?: Atama; kesifFiyat?: number }) {
  if (!a) return <span className="text-xs text-amber-500 italic">anlaşılmadı</span>;
  const pahali = a.unit_price != null && kesifFiyat != null && a.unit_price > kesifFiyat;
  return (
    <div className="text-xs">
      <div className="font-medium text-beton-100">{a.name || "Stoktan"}</div>
      <div className="text-beton-500">
        {KAYNAK[a.source]}{a.contract_no ? ` · ${a.contract_no}` : ""}
        {a.unit_price != null && <span className={pahali ? "text-red-400" : ""}> · {para(a.unit_price)}</span>}
      </div>
    </div>
  );
}

const TUR_LABEL: Record<string, string> = { Main: "Ana Sözleşme", Sub: "Taşeron Sözleşmesi", Addendum: "Zeyilname" };

function fmtDate(s?: string) {
  if (!s) return null;
  const [y, m, d] = s.split("-");
  return `${d}.${m}.${y}`;
}
function fmtMiktar(n: number) {
  return n.toLocaleString("tr-TR", { maximumFractionDigits: 2 });
}

export default function SozlesmeTakipPage() {
  const { current } = useProjects();
  const pid = current?.id;
  const { can } = useAuth();

  const [items, setItems] = useState<Item[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [durum, setDurum] = useState<string>("tumu");

  useEffect(() => {
    if (!pid) return;
    setLoading(true);
    setErr(null);
    api<{ items: Item[] }>(`/projects/${pid}/sozlesme-takip`, { projectId: pid })
      .then((r) => setItems(r.items ?? []))
      .catch((e) => setErr(describeLoadError(e, "Sözleşme takip verisi")))
      .finally(() => setLoading(false));
  }, [pid]);

  const filtered = useMemo(() => {
    const term = q.trim().toLowerCase();
    const uyar = DURUMLAR.find(([k]) => k === durum)![2];
    return items.filter((it) => {
      if (!uyar(it)) return false;
      if (!term) return true;
      return (
        it.tanim.toLowerCase().includes(term) ||
        it.poz_no.toLowerCase().includes(term) ||
        it.kategori.toLowerCase().includes(term) ||
        it.eslesmeler.some((e) => e.taseron_adi.toLowerCase().includes(term)) ||
        (it.atamalar ?? []).some((a) => a.name.toLowerCase().includes(term))
      );
    });
  }, [items, q, durum]);

  const fiyatGorur = can("budget.view_summary");
  const toplam = useMemo(() => {
    const t = filtered.map((it) => ({ k: lineTotal(it.miktar, it.birim_fiyat ?? 0), a: anlasilanTutar(it) }))
      .filter((x): x is { k: number; a: number } => x.a != null);
    return { adet: t.length, kesif: sumMoney(t.map((x) => x.k)), anlasilan: sumMoney(t.map((x) => x.a)) };
  }, [filtered]);

  if (!current) return <p className="text-beton-400 text-sm">Önce üst bardan bir proje seçin.</p>;

  return (
    <div className="max-w-6xl mx-auto space-y-4">
      <div>
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Sözleşme Takip</h1>
        <p className="mt-1 text-sm text-beton-400">
          Proje Keşfi kalemleri × malzeme ve işçilik anlaşmaları, keşif tutarıyla kıyas — {current.name}
        </p>
      </div>

      {err && <p className="text-sm text-red-400">{err}</p>}

      {!loading && items.length > 0 && (
        <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
          {DURUMLAR.map(([k, ad, uyar]) => (
            <button key={k} onClick={() => setDurum(k)}
              className={`rounded-lg border bg-beton-900 p-3 text-left ${durum === k ? "border-emniyet-500" : "border-beton-800"}`}>
              <p className="text-xs text-beton-500 mb-1">{k === "tumu" ? "Toplam keşif kalemi" : ad}</p>
              <p className="text-lg font-bold text-beton-100">{items.filter(uyar).length}</p>
            </button>
          ))}
        </div>
      )}

      {items.length > 0 && (
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3 flex flex-wrap items-center gap-3">
          <input
            className="flex-1 min-w-[200px] rounded-md bg-beton-950 border border-beton-800 px-3 py-2 text-sm text-beton-100 outline-none focus:border-emniyet-500"
            placeholder="Poz no, imalat adı, kategori ya da taşeron ara…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />

        </div>
      )}

      {loading ? (
        <p className="text-beton-500 text-sm">Yükleniyor…</p>
      ) : items.length === 0 ? (
        <p className="text-beton-500 text-sm text-center py-10">
          Bu projede henüz Proje Keşfi kalemi girilmemiş.
        </p>
      ) : filtered.length === 0 ? (
        <p className="text-beton-500 text-sm text-center py-10">Filtreyle eşleşen kayıt yok.</p>
      ) : (
        <div className="border border-beton-800 rounded-lg overflow-hidden overflow-x-auto">
          <table className="w-full text-sm min-w-[700px]">
            <thead>
              <tr className="bg-beton-900 border-b border-beton-800 text-xs text-beton-500">
                <th className="py-2 px-3 text-left font-medium w-20">Poz No</th>
                <th className="py-2 px-3 text-left font-medium">İmalat</th>
                <th className="py-2 px-3 text-right font-medium w-24">Metraj</th>
                <th className="py-2 px-3 text-left font-medium w-40">Malzeme</th>
                <th className="py-2 px-3 text-left font-medium w-40">İşçilik</th>
                {fiyatGorur && <th className="py-2 px-3 text-right font-medium w-40">Keşif / Anlaşılan</th>}
              </tr>
            </thead>
            <tbody>
              {filtered.map((it, i) => {
                const prevKategori = i > 0 ? filtered[i - 1].kategori : null;
                const kesif = lineTotal(it.miktar, it.birim_fiyat ?? 0);
                const anlasilan = anlasilanTutar(it);
                return (
                  <Fragment key={it.id}>
                    {it.kategori !== prevKategori && (
                      <tr className="bg-beton-950/60">
                        <td colSpan={fiyatGorur ? 6 : 5} className="py-1.5 px-3 text-[11px] font-bold uppercase tracking-wider text-beton-500">
                          {it.kategori}
                        </td>
                      </tr>
                    )}
                    <tr className="border-b border-beton-800/50 hover:bg-beton-900/30 align-top">
                      <td className="py-2 px-3 text-beton-400 text-xs font-mono">{it.poz_no || "—"}</td>
                      <td className="py-2 px-3 text-beton-200">{it.tanim}</td>
                      <td className="py-2 px-3 text-right text-beton-300 text-xs font-mono">
                        {fmtMiktar(it.miktar)} {it.birim}
                      </td>
                      {it.eslesmeler.length > 0 ? (
                        <td colSpan={2} className="py-2 px-3">
                          <div className="flex flex-col gap-1">
                            {it.eslesmeler.map((e, idx) => (
                              <div key={idx} className="flex flex-wrap items-center gap-1.5">
                                <span
                                  title={e.kesin ? "Doğrudan atanmış" : "Poz no eşleşmesiyle tahmini bulundu"}
                                  className={`w-1.5 h-1.5 rounded-full shrink-0 ${e.kesin ? "bg-green-500" : "bg-amber-500"}`}
                                />
                                <span className="text-xs font-medium text-beton-100">{e.taseron_adi}</span>
                                <span className="text-[10px] text-beton-500">malzeme + işçilik</span>
                                {!e.kesin && <span className="text-[10px] text-beton-500 italic">(poz no ile, doğrulanmamış)</span>}
                                {e.sozlesme_no ? (
                                  <span className="rounded-full border border-emniyet-500/40 bg-emniyet-500/10 px-2 py-0.5 text-[10.5px] text-emniyet-400">
                                    {e.sozlesme_no}
                                    {e.sozlesme_tarihi && ` · ${fmtDate(e.sozlesme_tarihi)}`}
                                  </span>
                                ) : (
                                  <span className="text-[10.5px] text-beton-500">sözleşme no girilmemiş</span>
                                )}
                                {e.sozlesme_turu && e.sozlesme_turu !== "Sub" && (
                                  <span className="text-[10px] text-beton-500">({TUR_LABEL[e.sozlesme_turu] ?? e.sozlesme_turu})</span>
                                )}
                                {e.birim_fiyat != null && <span className="text-[10.5px] text-beton-400 font-mono">{para(e.birim_fiyat)}</span>}
                              </div>
                            ))}
                          </div>
                        </td>
                      ) : (
                        <>
                          <td className="py-2 px-3"><Bilesen a={atama(it, "malzeme")} kesifFiyat={it.malzeme_birim_fiyat} /></td>
                          <td className="py-2 px-3"><Bilesen a={atama(it, "iscilik")} kesifFiyat={it.iscilik_birim_fiyat} /></td>
                        </>
                      )}
                      {fiyatGorur && (
                        <td className="py-2 px-3 text-right text-xs font-mono">
                          <div className="text-beton-500">{para(kesif)}</div>
                          {anlasilan != null && (
                            <>
                              <div className="text-beton-100">{para(anlasilan)}</div>
                              <Fark kesif={kesif} anlasilan={anlasilan} />
                            </>
                          )}
                        </td>
                      )}
                    </tr>
                  </Fragment>
                );
              })}
            </tbody>
            {fiyatGorur && toplam.adet > 0 && (
              <tfoot>
                <tr className="bg-beton-900 text-xs font-semibold">
                  <td colSpan={5} className="py-2 px-3 text-beton-200">
                    Fiyatı tamamen belli {toplam.adet} kalem
                  </td>
                  <td className="py-2 px-3 text-right font-mono">
                    <div className="text-beton-500">{para(toplam.kesif)}</div>
                    <div className="text-beton-100">{para(toplam.anlasilan)}</div>
                    <Fark kesif={toplam.kesif} anlasilan={toplam.anlasilan} />
                  </td>
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
    </div>
  );
}
