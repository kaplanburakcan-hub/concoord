import { useEffect, useMemo, useState } from "react";
import { api } from "../../api/client";
import NormExcelYukle from "./NormExcelYukle";

// Verimlilik Normları — firma çapında referans veri: kullanıcının kendi
// normları (düzenlenebilir), yüklenen firma verisi, ÇŞB / NAVFAC kütüphanesi
// ve poz bazlı ÇŞB analizleri.

type Norm = {
  id: string; kategori: string; imalat_aciklamasi: string;
  birim: string | null; araligi: string | null; ortalama_adam_saat: number;
  source: string; poz_no: string | null;
};
type PozNorm = { poz_no: string; tanim: string; birim: string; adam_saat: number };
type Form = { id: string | null; kategori: string; imalat: string; birim: string; adamSaat: string; pozNo: string };
const SOURCE_LABEL: Record<string, string> = { kullanici: "Benim", firma: "Firma", csb: "ÇŞB", navfac: "NAVFAC" };
const emptyForm: Form = { id: null, kategori: "", imalat: "", birim: "", adamSaat: "", pozNo: "" };
const field = "rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500";
type HistoryRow = {
  id: string; kategori: string | null; poz_no: string; imalat: string;
  adana: number | null; yozgat: number | null; elazig: number | null;
  ikitelli: number | null; bursa: number | null; ortalama: number | null;
};

const th = "text-left text-[10px] font-bold uppercase tracking-wider text-beton-400 pb-2 pr-3 whitespace-nowrap";
const td = "py-2 pr-3 text-[12.5px] text-beton-100 border-b border-beton-800/60 align-middle";
const tdNum = "py-2 pr-3 text-[12.5px] text-beton-300 border-b border-beton-800/60 align-middle text-right tabular-nums";

function fmt(n: number | null): string {
  if (n == null) return "—";
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

export default function VerimlilikNormlariPage() {
  const [tab, setTab] = useState<"normlar" | "poz" | "kiyaslama">("normlar");
  const [norms, setNorms] = useState<Norm[]>([]);
  const [history, setHistory] = useState<HistoryRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [source, setSource] = useState("");
  const [form, setForm] = useState<Form | null>(null);
  const [formErr, setFormErr] = useState<string | null>(null);
  const [poz, setPoz] = useState<{ items: PozNorm[]; total: number }>({ items: [], total: 0 });

  async function loadNorms() {
    const n = await api<{ norms: Norm[] }>("/manhour/norms");
    setNorms(n.norms ?? []);
  }

  useEffect(() => {
    if (tab !== "poz") return;
    const t = setTimeout(() => {
      api<{ items: PozNorm[]; total: number }>(`/manhour/poz-norms?q=${encodeURIComponent(search.trim())}`)
        .then(setPoz)
        .catch(() => setErr("Poz analizleri yüklenemedi."));
    }, 250);
    return () => clearTimeout(t);
  }, [tab, search]);

  function apiError(e: any) {
    const details = e?.api?.details ? Object.values(e.api.details).join(", ") : "";
    return details || e?.api?.message || "İşlem başarısız.";
  }

  async function saveForm() {
    if (!form) return;
    setFormErr(null);
    try {
      await api(form.id ? `/manhour/norms/${form.id}` : "/manhour/norms", {
        method: form.id ? "PUT" : "POST",
        body: {
          kategori: form.kategori, imalat_aciklamasi: form.imalat, birim: form.birim,
          ortalama_adam_saat: Number(form.adamSaat.replace(",", ".")) || 0, poz_no: form.pozNo,
        },
      });
      setForm(null);
      await loadNorms();
    } catch (e) {
      setFormErr(apiError(e));
    }
  }

  async function removeNorm(n: Norm) {
    if (!window.confirm(`"${n.imalat_aciklamasi}" normu silinsin mi?`)) return;
    try {
      await api(`/manhour/norms/${n.id}`, { method: "DELETE" });
      await loadNorms();
    } catch (e) {
      setErr(apiError(e));
    }
  }

  useEffect(() => {
    setLoading(true);
    setErr(null);
    Promise.all([
      api<{ norms: Norm[] }>("/manhour/norms"),
      api<{ history: HistoryRow[] }>("/manhour/project-history"),
    ])
      .then(([n, h]) => { setNorms(n.norms ?? []); setHistory(h.history ?? []); })
      .catch(() => setErr("Veriler yüklenemedi."))
      .finally(() => setLoading(false));
  }, []);

  const filteredNorms = useMemo(() => {
    const q = search.trim().toLowerCase();
    return norms.filter(n =>
      (!source || n.source === source) &&
      (!q || n.imalat_aciklamasi.toLowerCase().includes(q) || n.kategori.toLowerCase().includes(q) || (n.poz_no ?? "").includes(q))
    );
  }, [norms, search, source]);

  const filteredHistory = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return history;
    return history.filter(h =>
      h.imalat.toLowerCase().includes(q) || h.poz_no.includes(q) || (h.kategori ?? "").toLowerCase().includes(q)
    );
  }, [history, search]);

  let lastKategoriNorm = "";
  let lastKategoriHist = "";

  return (
    <div className="max-w-5xl mx-auto space-y-4">
      <div>
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Verimlilik Normları</h1>
        <p className="mt-1 text-sm text-beton-400">
          Birim adam-saat referansları. Süreli öngörüde önce kendi normlarınız, sonra firma verisi, sonra hazır kütüphane kullanılır.
          Hazır değerler resmî analizlerdir (ÇŞB 2024 inşaat ve 2026 mekanik/elektrik analizleri; birkaç kalemde NAVFAC P-405); saha verimliliğiniz farklıysa kendi değerinizi ekleyin.
        </p>
      </div>

      {err && <p className="text-red-400 text-sm">{err}</p>}

      <div className="flex items-center gap-2">
        <button
          onClick={() => setTab("normlar")}
          className={`rounded-full border px-3 py-1.5 text-xs font-semibold transition-colors ${tab === "normlar" ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-400 hover:border-beton-500"}`}
        >
          Genel Normlar
        </button>
        <button
          onClick={() => setTab("kiyaslama")}
          className={`rounded-full border px-3 py-1.5 text-xs font-semibold transition-colors ${tab === "kiyaslama" ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-400 hover:border-beton-500"}`}
        >
          Proje Kıyaslaması (İcmal)
        </button>
        <button
          onClick={() => setTab("poz")}
          className={`rounded-full border px-3 py-1.5 text-xs font-semibold transition-colors ${tab === "poz" ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-400 hover:border-beton-500"}`}
        >
          Poz Analizleri
        </button>
        <input
          className="ml-auto w-64 rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500"
          placeholder="İmalat veya poz ara…"
          value={search}
          onChange={e => setSearch(e.target.value)}
        />
      </div>

      {tab === "normlar" && (
        <div className="flex flex-wrap items-center gap-2">
          <select value={source} onChange={e => setSource(e.target.value)} className={field}>
            <option value="">Tüm kaynaklar</option>
            {Object.entries(SOURCE_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
          <NormExcelYukle onYuklendi={loadNorms} />
          <button
            onClick={() => { setForm(emptyForm); setFormErr(null); }}
            className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold px-3 py-1.5 text-xs"
          >
            + Kendi Normumu Ekle
          </button>
        </div>
      )}

      {form && tab === "normlar" && (
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-4 space-y-2">
          <div className="grid gap-2 sm:grid-cols-2">
            <input className={field} placeholder="İmalat açıklaması" value={form.imalat} onChange={e => setForm({ ...form, imalat: e.target.value })} />
            <input className={field} placeholder="Kategori (isteğe bağlı)" value={form.kategori} onChange={e => setForm({ ...form, kategori: e.target.value })} />
            <input className={field} placeholder="Birim (m2, m3, m, t, adet…)" value={form.birim} onChange={e => setForm({ ...form, birim: e.target.value })} />
            <input className={field} inputMode="decimal" placeholder="Birim adam-saat" value={form.adamSaat} onChange={e => setForm({ ...form, adamSaat: e.target.value })} />
            <input className={field} placeholder="Poz no (isteğe bağlı)" value={form.pozNo} onChange={e => setForm({ ...form, pozNo: e.target.value })} />
          </div>
          {formErr && <p className="text-xs text-red-400">{formErr}</p>}
          <div className="flex justify-end gap-2">
            <button onClick={() => setForm(null)} className="rounded-md border border-beton-700 text-beton-300 px-3 py-1.5 text-xs">Vazgeç</button>
            <button onClick={saveForm} className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold px-3 py-1.5 text-xs">Kaydet</button>
          </div>
        </div>
      )}

      <div className="rounded-lg border border-beton-800 bg-beton-900 overflow-hidden">
        {loading ? (
          <p className="px-4 py-6 text-sm text-beton-500 text-center">Yükleniyor…</p>
        ) : tab === "poz" ? (
          <div className="overflow-x-auto">
            <p className="px-4 py-2 text-xs text-beton-500">
              {poz.total} poz bulundu{poz.total > poz.items.length ? `, ilk ${poz.items.length} gösteriliyor` : ""}. Keşif kaleminde bu poz numarası varsa değer doğrudan uygulanır.
            </p>
            <table className="w-full min-w-[600px]">
              <thead>
                <tr>
                  <th className={`${th} pl-4`}>Poz No</th>
                  <th className={th}>Tanım</th>
                  <th className={th}>Birim</th>
                  <th className={`${th} text-right pr-4`}>Br. Ad.Sa</th>
                </tr>
              </thead>
              <tbody>
                {poz.items.map(p => (
                  <tr key={p.poz_no} className="hover:bg-beton-800/30">
                    <td className={`${td} pl-4 font-mono whitespace-nowrap`}>{p.poz_no}</td>
                    <td className={td}>{p.tanim}</td>
                    <td className={td}>{p.birim}</td>
                    <td className={`${tdNum} pr-4`}>{fmt(p.adam_saat)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : tab === "normlar" ? (
          filteredNorms.length === 0 ? (
            <p className="px-4 py-6 text-sm text-beton-500 text-center">Eşleşen kayıt yok.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[600px]">
                <thead>
                  <tr>
                    <th className={`${th} pl-4`}>İmalat</th>
                    <th className={th}>Birim</th>
                    <th className={th}>Aralık</th>
                    <th className={`${th} text-right pr-4`}>Ortalama Br. Ad.Sa</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredNorms.map(n => {
                    const showKategori = n.kategori !== lastKategoriNorm;
                    lastKategoriNorm = n.kategori;
                    return (
                      <>
                        {showKategori && (
                          <tr key={`${n.id}-kat`}>
                            <td colSpan={4} className="pl-4 pt-3 pb-1 text-[10px] font-bold uppercase tracking-wider text-emniyet-500">
                              {n.kategori}
                            </td>
                          </tr>
                        )}
                        <tr key={n.id} className="hover:bg-beton-800/30 transition-colors">
                          <td className={`${td} pl-4`}>
                            {n.imalat_aciklamasi}
                            <span className="ml-2 rounded px-1.5 py-0.5 text-[10px] font-semibold bg-beton-800 text-beton-300">
                              {SOURCE_LABEL[n.source] ?? n.source}
                            </span>
                            {n.poz_no && <span className="ml-2 text-[10px] text-beton-500 font-mono">{n.poz_no}</span>}
                            {n.source === "kullanici" && (
                              <span className="ml-2 text-xs">
                                <button
                                  onClick={() => { setFormErr(null); setForm({ id: n.id, kategori: n.kategori, imalat: n.imalat_aciklamasi, birim: n.birim ?? "", adamSaat: String(n.ortalama_adam_saat), pozNo: n.poz_no ?? "" }); }}
                                  className="text-beton-400 underline mr-2"
                                >
                                  Düzenle
                                </button>
                                <button onClick={() => removeNorm(n)} className="text-red-400 underline">Sil</button>
                              </span>
                            )}
                          </td>
                          <td className={td}>{n.birim ?? "—"}</td>
                          <td className={td}>{n.araligi ?? "—"}</td>
                          <td className={`${tdNum} pr-4 font-semibold text-beton-100`}>{fmt(n.ortalama_adam_saat)}</td>
                        </tr>
                      </>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )
        ) : filteredHistory.length === 0 ? (
          <p className="px-4 py-6 text-sm text-beton-500 text-center">Eşleşen kayıt yok.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px]">
              <thead>
                <tr>
                  <th className={`${th} pl-4`}>Poz No</th>
                  <th className={th}>İmalat</th>
                  <th className={`${th} text-right`}>Adana</th>
                  <th className={`${th} text-right`}>Yozgat</th>
                  <th className={`${th} text-right`}>Elazığ</th>
                  <th className={`${th} text-right`}>İkitelli</th>
                  <th className={`${th} text-right`}>Bursa</th>
                  <th className={`${th} text-right pr-4`}>Ortalama</th>
                </tr>
              </thead>
              <tbody>
                {filteredHistory.map(h => {
                  const showKategori = (h.kategori ?? "") !== lastKategoriHist;
                  lastKategoriHist = h.kategori ?? "";
                  return (
                    <>
                      {showKategori && h.kategori && (
                        <tr key={`${h.id}-kat`}>
                          <td colSpan={8} className="pl-4 pt-3 pb-1 text-[10px] font-bold uppercase tracking-wider text-emniyet-500">
                            {h.kategori}
                          </td>
                        </tr>
                      )}
                      <tr key={h.id} className="hover:bg-beton-800/30 transition-colors">
                        <td className={`${td} pl-4 font-mono whitespace-nowrap`}>{h.poz_no}</td>
                        <td className={td}>{h.imalat}</td>
                        <td className={tdNum}>{fmt(h.adana)}</td>
                        <td className={tdNum}>{fmt(h.yozgat)}</td>
                        <td className={tdNum}>{fmt(h.elazig)}</td>
                        <td className={tdNum}>{fmt(h.ikitelli)}</td>
                        <td className={tdNum}>{fmt(h.bursa)}</td>
                        <td className={`${tdNum} pr-4 font-semibold text-beton-100`}>{fmt(h.ortalama)}</td>
                      </tr>
                    </>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
