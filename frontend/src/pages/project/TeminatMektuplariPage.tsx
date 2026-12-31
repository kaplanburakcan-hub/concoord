import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, apiFetchBlob, apiUpload, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../ProjectContext";
import TeminatYeterlilikUyari from "../../components/TeminatYeterlilikUyari";

// Teminat Mektupları — idareye verilen banka teminat mektuplarının proje
// bazlı takibi (Avans, Kesin, Kesin-Fiyat Farkı). Kayıt doğrudan girilir;
// PDF'ler polimorfik documents motorunda entity_type="teminat_mektubu",
// entity_id=<mektup id> olarak tutulur (yükleme, sürüm, görüntüleme).

type Tur = "avans" | "kesin" | "fiyat_farki";
type Durum = "aktif" | "iade_edildi" | "nakde_cevrildi" | "iptal";

type Letter = {
  id?: string;
  tur: Tur;
  banka: string;
  mektup_no: string;
  tutar?: number;
  para_birimi: string;
  verilis_tarihi?: string;
  vade_tarihi?: string;
  durum: Durum;
  iade_tarihi?: string;
  aciklama: string;
  created_by_name?: string;
  row_version: number;
};

type DocItem = {
  id: string;
  entity_id?: string | null;
  latest_version?: number | null;
};

const ENTITY = "teminat_mektubu";
const CATEGORY = "Other";

const TUR_LABEL: Record<Tur, string> = {
  avans: "Avans",
  kesin: "Kesin",
  fiyat_farki: "Kesin-Fiyat Farkı",
};

const DURUM_META: Record<Durum, { label: string; cls: string }> = {
  aktif: { label: "Aktif", cls: "bg-green-500/15 text-green-300 border-green-500/40" },
  iade_edildi: { label: "İade Edildi", cls: "bg-sky-500/15 text-sky-300 border-sky-500/40" },
  nakde_cevrildi: { label: "Nakde Çevrildi", cls: "bg-yellow-500/15 text-yellow-300 border-yellow-500/40" },
  iptal: { label: "İptal", cls: "bg-beton-800 text-beton-500 border-beton-700 line-through" },
};

const PARA_BIRIMLERI = ["TRY", "USD", "EUR", "GBP", "CHF"];

const inpBase =
  "rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-200 " +
  "outline-none focus:border-emniyet-500 disabled:opacity-50";

function fmt(n: number): string {
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}
function parseFmt(s: string): number {
  return parseFloat(s.replace(/\./g, "").replace(",", ".")) || 0;
}
function isoToDisplay(iso?: string): string {
  if (!iso) return "";
  const [y, m, d] = iso.split("-");
  return `${d}/${m}/${y}`;
}
function displayToISO(s: string): string {
  const p = s.split("/");
  if (p.length !== 3 || p[2].length !== 4) return "";
  return `${p[2]}-${p[1].padStart(2, "0")}-${p[0].padStart(2, "0")}`;
}
function maskDate(raw: string): string {
  const d = raw.replace(/\D/g, "").slice(0, 8);
  let o = d;
  if (d.length > 2) o = d.slice(0, 2) + "/" + d.slice(2);
  if (d.length > 4) o = o.slice(0, 5) + "/" + o.slice(5);
  return o;
}
function todayISO() {
  return new Date().toISOString().slice(0, 10);
}
function daysUntil(iso?: string): number | null {
  if (!iso) return null;
  const ms = new Date(iso + "T00:00:00").getTime() - new Date(todayISO() + "T00:00:00").getTime();
  return Math.round(ms / 86400000);
}

function emptyLetter(): Letter {
  return {
    tur: "kesin", banka: "", mektup_no: "",
    tutar: undefined, para_birimi: "TRY",
    verilis_tarihi: "", vade_tarihi: "",
    durum: "aktif", iade_tarihi: "", aciklama: "",
    row_version: 0,
  };
}

// ── Form ─────────────────────────────────────────────────────────────────────
function LetterForm({
  initial, canUpload, onSave, onCancel,
}: {
  initial: Letter;
  canUpload: boolean;
  onSave: (t: Letter, file: File | null) => Promise<void>;
  onCancel: () => void;
}) {
  const [t, setT] = useState<Letter>(initial);
  const [file, setFile] = useState<File | null>(null);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const pdfRef = useRef<HTMLInputElement>(null);

  function set<K extends keyof Letter>(k: K, v: Letter[K]) {
    setT((prev) => ({ ...prev, [k]: v }));
  }

  async function submit() {
    setSaving(true);
    setErr(null);
    try {
      await onSave(t, file);
    } catch (e) {
      setErr(e instanceof RequestError ? e.message : "Kaydedilemedi.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="p-4 border border-beton-700 rounded-lg bg-beton-900/60 mb-4">
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
        <div>
          <label className="text-xs text-beton-500 block mb-1">Teminat Türü *</label>
          <select className={`${inpBase} w-full`} value={t.tur}
            onChange={(e) => set("tur", e.target.value as Tur)}>
            {(Object.keys(TUR_LABEL) as Tur[]).map((k) => (
              <option key={k} value={k}>{TUR_LABEL[k]}</option>
            ))}
          </select>
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Banka *</label>
          <input className={`${inpBase} w-full`} value={t.banka}
            onChange={(e) => set("banka", e.target.value)} />
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Mektup No *</label>
          <input className={`${inpBase} w-full`} value={t.mektup_no}
            onChange={(e) => set("mektup_no", e.target.value)} />
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Durum</label>
          <select className={`${inpBase} w-full`} value={t.durum}
            onChange={(e) => set("durum", e.target.value as Durum)}>
            {(Object.keys(DURUM_META) as Durum[]).map((d) => (
              <option key={d} value={d}>{DURUM_META[d].label}</option>
            ))}
          </select>
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Tutar</label>
          <div className="flex gap-1">
            <input className={`${inpBase} w-full text-right`}
              value={t.tutar ? fmt(t.tutar) : ""}
              onChange={(e) => set("tutar", parseFmt(e.target.value))} />
            <select className={`${inpBase} w-20`} value={t.para_birimi}
              onChange={(e) => set("para_birimi", e.target.value)}>
              {PARA_BIRIMLERI.map((c) => <option key={c}>{c}</option>)}
            </select>
          </div>
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Veriliş Tarihi</label>
          <input className={`${inpBase} w-full`} placeholder="gg/aa/yyyy" maxLength={10}
            value={isoToDisplay(t.verilis_tarihi)}
            onChange={(e) => set("verilis_tarihi", displayToISO(maskDate(e.target.value)))} />
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">Vade (Son Geçerlilik)</label>
          <input className={`${inpBase} w-full`} placeholder="gg/aa/yyyy" maxLength={10}
            value={isoToDisplay(t.vade_tarihi)}
            onChange={(e) => set("vade_tarihi", displayToISO(maskDate(e.target.value)))} />
        </div>
        <div>
          <label className="text-xs text-beton-500 block mb-1">İade / Çevrim Tarihi</label>
          <input className={`${inpBase} w-full`} placeholder="gg/aa/yyyy" maxLength={10}
            value={isoToDisplay(t.iade_tarihi)}
            onChange={(e) => set("iade_tarihi", displayToISO(maskDate(e.target.value)))} />
        </div>
        <div className="col-span-2 lg:col-span-2">
          <label className="text-xs text-beton-500 block mb-1">Açıklama</label>
          <input className={`${inpBase} w-full`} value={t.aciklama}
            onChange={(e) => set("aciklama", e.target.value)} />
        </div>
        {canUpload && (
          <div className="col-span-2 lg:col-span-4">
            <label className="text-xs text-beton-500 block mb-1">Mektup PDF'i</label>
            <div className="flex items-center gap-2">
              <input type="file" accept=".pdf" ref={pdfRef} className="hidden"
                onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
              <button type="button" onClick={() => pdfRef.current?.click()}
                className="px-3 py-1.5 rounded border border-beton-700 text-xs text-beton-300 hover:border-emniyet-500">
                PDF Seç…
              </button>
              {file && <span className="text-xs text-beton-400">📄 {file.name}</span>}
            </div>
          </div>
        )}
      </div>
      {err && <p className="text-xs text-red-400 mt-2">{err}</p>}
      <div className="flex gap-2 mt-3">
        <button
          onClick={submit}
          disabled={saving || !t.banka.trim() || !t.mektup_no.trim()}
          className="px-3 py-1.5 bg-emniyet-500 hover:bg-emniyet-600 text-white-solid text-sm rounded-md disabled:opacity-40"
        >
          {saving ? "Kaydediliyor…" : "Kaydet"}
        </button>
        <button onClick={onCancel} className="px-3 py-1.5 text-beton-400 hover:text-beton-200 text-sm">
          İptal
        </button>
      </div>
    </div>
  );
}

// ── Ana Bileşen ───────────────────────────────────────────────────────────────
export default function TeminatMektuplariPage() {
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const canEdit = can("projects.edit");
  const canDocUpload = can("documents.upload");
  const canDocDelete = can("documents.delete");

  const [letters, setLetters] = useState<Letter[]>([]);
  const [docs, setDocs] = useState<Record<string, DocItem>>({});
  const [loading, setLoading] = useState(true);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Letter | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [filterTur, setFilterTur] = useState<"" | Tur>("");
  const [filterDurum, setFilterDurum] = useState<"" | Durum>("");
  const [busyId, setBusyId] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [kontrolSayac, setKontrolSayac] = useState(0);
  const rowPdfRef = useRef<HTMLInputElement>(null);
  const [rowPdfTarget, setRowPdfTarget] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!pid) return;
    setLoading(true);
    try {
      const [l, d] = await Promise.all([
        api<{ letters: Letter[] }>(`/projects/${pid}/guarantee-letters`, { projectId: pid }),
        api<{ documents: DocItem[] }>(`/projects/${pid}/documents?entity_type=${ENTITY}`, { projectId: pid }),
      ]);
      setLetters(l.letters ?? []);
      const map: Record<string, DocItem> = {};
      for (const doc of d.documents ?? []) {
        if (doc.entity_id) map[doc.entity_id] = doc;
      }
      setDocs(map);
      setErr(null);
      setKontrolSayac((n) => n + 1);
    } catch {
      setErr("Teminat mektupları yüklenemedi.");
    } finally {
      setLoading(false);
    }
  }, [pid]);

  useEffect(() => { load(); }, [load]);

  // Mektup için PDF belgesi oluşturup sürüm yükler (ilk yükleme).
  async function pdfEkle(letterId: string, file: File) {
    if (!pid) return;
    const created = await api<{ document: { id: string } }>(`/projects/${pid}/documents`, {
      method: "POST", projectId: pid,
      body: { title: "Teminat Mektubu", doc_category: CATEGORY, entity_type: ENTITY, entity_id: letterId },
    });
    const fd = new FormData();
    fd.append("file", file);
    await apiUpload(`/projects/${pid}/documents/${created.document.id}/versions`, fd);
  }

  // Mevcut belgeye yeni sürüm ekler.
  async function surumEkle(docId: string, file: File) {
    if (!pid) return;
    const fd = new FormData();
    fd.append("file", file);
    await apiUpload(`/projects/${pid}/documents/${docId}/versions`, fd);
  }

  async function handleSave(t: Letter, file: File | null) {
    if (!pid) return;
    let letterId = t.id;
    if (t.id) {
      await api(`/projects/${pid}/guarantee-letters/${t.id}`, { method: "PATCH", body: t, projectId: pid });
    } else {
      const created = await api<{ id: string }>(`/projects/${pid}/guarantee-letters`, { method: "POST", body: t, projectId: pid });
      letterId = created.id;
    }
    if (file && letterId) {
      const mevcut = docs[letterId];
      if (mevcut) await surumEkle(mevcut.id, file);
      else await pdfEkle(letterId, file);
    }
    setAdding(false);
    setEditing(null);
    await load();
  }

  async function handleRowPdf(letterId: string, file: File) {
    setBusyId(letterId);
    setErr(null);
    try {
      const mevcut = docs[letterId];
      if (mevcut) await surumEkle(mevcut.id, file);
      else await pdfEkle(letterId, file);
      await load();
    } catch (e) {
      setErr(e instanceof RequestError ? e.message : "PDF yüklenemedi.");
    } finally {
      setBusyId(null);
    }
  }

  async function pdfGoster(letterId: string) {
    if (!pid) return;
    const doc = docs[letterId];
    if (!doc?.latest_version) return;
    try {
      const url = await apiFetchBlob(`/projects/${pid}/documents/${doc.id}/versions/${doc.latest_version}/download`);
      window.open(url, "_blank", "noopener");
    } catch {
      setErr("PDF açılamadı.");
    }
  }

  async function handleDelete(id: string) {
    if (!pid) return;
    const doc = docs[id];
    if (doc && canDocDelete) {
      await api(`/projects/${pid}/documents/${doc.id}`, { method: "DELETE", projectId: pid });
    }
    await api(`/projects/${pid}/guarantee-letters/${id}`, { method: "DELETE", projectId: pid });
    setConfirmDeleteId(null);
    await load();
  }

  const filtered = useMemo(() => {
    return letters.filter((t) =>
      (!filterTur || t.tur === filterTur) && (!filterDurum || t.durum === filterDurum));
  }, [letters, filterTur, filterDurum]);

  const stats = useMemo(() => {
    const toplam = letters.length;
    const aktif = letters.filter((t) => t.durum === "aktif").length;
    const vadeYaklasan = letters.filter((t) => {
      if (t.durum !== "aktif") return false;
      const d = daysUntil(t.vade_tarihi);
      return d !== null && d >= 0 && d <= 30;
    }).length;
    const vadeGecmis = letters.filter((t) => {
      const d = daysUntil(t.vade_tarihi);
      return t.durum === "aktif" && d !== null && d < 0;
    }).length;
    return { toplam, aktif, vadeYaklasan, vadeGecmis };
  }, [letters]);

  if (!current) {
    return <p className="p-6 text-beton-400 text-sm">Önce üst bardan bir proje seçin.</p>;
  }

  return (
    <div className="p-6 mx-auto">
      <div className="flex items-start justify-between mb-5">
        <div>
          <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Teminat Mektupları</h1>
          <p className="mt-1 text-sm text-beton-400">{current.name}</p>
        </div>
        {canEdit && (
          <button
            onClick={() => { setAdding(true); setEditing(null); }}
            className="px-3 py-1.5 bg-emniyet-500 hover:bg-emniyet-600 text-white-solid text-sm rounded-md"
          >
            + Teminat Ekle
          </button>
        )}
      </div>

      {err && <p className="text-red-400 text-sm mb-3">{err}</p>}

      {pid && <TeminatYeterlilikUyari projectId={pid} refreshKey={kontrolSayac} />}

      {/* Özet kartları */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 mb-5">
        <div className="rounded-lg border border-beton-800 bg-beton-950 px-3 py-2.5 text-center">
          <div className="text-lg font-bold tabular-nums text-beton-100">{stats.toplam}</div>
          <div className="text-[10px] uppercase tracking-wider text-beton-500 mt-0.5">Toplam</div>
        </div>
        <div className="rounded-lg border border-beton-800 bg-beton-950 px-3 py-2.5 text-center">
          <div className="text-lg font-bold tabular-nums text-green-400">{stats.aktif}</div>
          <div className="text-[10px] uppercase tracking-wider text-beton-500 mt-0.5">Aktif</div>
        </div>
        <div className={`rounded-lg border px-3 py-2.5 text-center ${stats.vadeYaklasan > 0 ? "border-yellow-500/40 bg-yellow-500/5" : "border-beton-800 bg-beton-950"}`}>
          <div className={`text-lg font-bold tabular-nums ${stats.vadeYaklasan > 0 ? "text-yellow-400" : "text-beton-100"}`}>{stats.vadeYaklasan}</div>
          <div className="text-[10px] uppercase tracking-wider text-beton-500 mt-0.5">30 Gün İçinde Vade</div>
        </div>
        <div className={`rounded-lg border px-3 py-2.5 text-center ${stats.vadeGecmis > 0 ? "border-red-500/40 bg-red-500/5" : "border-beton-800 bg-beton-950"}`}>
          <div className={`text-lg font-bold tabular-nums ${stats.vadeGecmis > 0 ? "text-red-400" : "text-beton-100"}`}>{stats.vadeGecmis}</div>
          <div className="text-[10px] uppercase tracking-wider text-beton-500 mt-0.5">Vadesi Geçmiş (Aktif)</div>
        </div>
      </div>

      {adding && <LetterForm initial={emptyLetter()} canUpload={canDocUpload} onSave={handleSave} onCancel={() => setAdding(false)} />}
      {editing && <LetterForm initial={editing} canUpload={canDocUpload} onSave={handleSave} onCancel={() => setEditing(null)} />}

      {letters.length > 0 && (
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3 mb-3 flex gap-2 flex-wrap items-center">
          <span className="text-[10px] font-bold uppercase tracking-wider text-beton-500 mr-1">Tür</span>
          <button onClick={() => setFilterTur("")}
            className={`rounded-full border px-2.5 py-1 text-[11px] font-semibold ${filterTur === "" ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-400 hover:border-beton-500"}`}>
            Tümü
          </button>
          {(Object.keys(TUR_LABEL) as Tur[]).map((k) => (
            <button key={k} onClick={() => setFilterTur(filterTur === k ? "" : k)}
              className={`rounded-full border px-2.5 py-1 text-[11px] font-semibold ${filterTur === k ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-500 hover:border-beton-500"}`}>
              {TUR_LABEL[k]}
            </button>
          ))}
          <span className="text-[10px] font-bold uppercase tracking-wider text-beton-500 mx-1 ml-3">Durum</span>
          {(Object.keys(DURUM_META) as Durum[]).map((d) => (
            <button key={d} onClick={() => setFilterDurum(filterDurum === d ? "" : d)}
              className={`rounded-full border px-2.5 py-1 text-[11px] font-semibold transition-colors ${filterDurum === d ? DURUM_META[d].cls : "border-beton-700 text-beton-500 hover:border-beton-500"}`}>
              {DURUM_META[d].label}
            </button>
          ))}
        </div>
      )}

      {loading ? (
        <p className="text-beton-500 text-sm">Yükleniyor…</p>
      ) : filtered.length === 0 ? (
        <p className="text-beton-500 text-sm text-center py-10">
          {letters.length === 0 ? "Henüz teminat mektubu eklenmemiş." : "Filtreyle eşleşen kayıt yok."}
        </p>
      ) : (
        <div className="border border-beton-800 rounded-lg overflow-hidden overflow-x-auto">
          <table className="w-full text-sm min-w-[960px]">
            <thead>
              <tr className="bg-beton-900 border-b border-beton-800">
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Tür</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Banka</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Mektup No</th>
                <th className="py-2 px-3 text-right text-xs text-beton-500 font-medium">Tutar</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Veriliş</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Vade</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">Durum</th>
                <th className="py-2 px-3 text-left text-xs text-beton-500 font-medium">PDF</th>
                <th className="w-28" />
              </tr>
            </thead>
            <tbody>
              {filtered.map((t) => {
                const d = daysUntil(t.vade_tarihi);
                const yaklasiyor = t.durum === "aktif" && d !== null && d >= 0 && d <= 30;
                const gecmis = t.durum === "aktif" && d !== null && d < 0;
                const doc = t.id ? docs[t.id] : undefined;
                const busy = busyId === t.id;
                return (
                  <tr key={t.id} className="border-b border-beton-800/50 hover:bg-beton-900/30 group">
                    <td className="py-2 px-3 text-beton-200 text-sm">{TUR_LABEL[t.tur]}</td>
                    <td className="py-2 px-3 text-beton-200 text-sm">{t.banka}</td>
                    <td className="py-2 px-3 text-beton-400 text-xs font-mono">{t.mektup_no}</td>
                    <td className="py-2 px-3 text-right text-beton-200 text-xs font-mono">
                      {t.tutar ? `${fmt(t.tutar)} ${t.para_birimi}` : "—"}
                    </td>
                    <td className="py-2 px-3 text-beton-400 text-xs">{isoToDisplay(t.verilis_tarihi) || "—"}</td>
                    <td className="py-2 px-3 text-xs">
                      <span className={gecmis ? "text-red-400 font-semibold" : yaklasiyor ? "text-yellow-400 font-semibold" : "text-beton-400"}>
                        {isoToDisplay(t.vade_tarihi) || "—"}
                      </span>
                    </td>
                    <td className="py-2 px-3">
                      <span className={`inline-block rounded-full border px-2 py-0.5 text-[10.5px] font-semibold ${DURUM_META[t.durum].cls}`}>
                        {DURUM_META[t.durum].label}
                      </span>
                      {gecmis && (
                        <span className="ml-1.5 rounded-full border border-red-500/40 bg-red-500/15 px-2 py-0.5 text-[10.5px] font-semibold text-red-400">
                          ⚠ Vadesi Geçti
                        </span>
                      )}
                    </td>
                    <td className="py-2 px-3 text-xs">
                      {doc?.latest_version ? (
                        <div className="flex gap-2 items-center">
                          <button onClick={() => t.id && pdfGoster(t.id)}
                            className="text-emniyet-400 hover:text-emniyet-300">Görüntüle</button>
                          {canDocUpload && (
                            <button disabled={busy} onClick={() => { setRowPdfTarget(t.id ?? null); rowPdfRef.current?.click(); }}
                              className="text-beton-500 hover:text-beton-300 disabled:opacity-40">
                              {busy ? "Yükleniyor…" : "Yeni sürüm"}
                            </button>
                          )}
                        </div>
                      ) : canDocUpload ? (
                        <button disabled={busy} onClick={() => { setRowPdfTarget(t.id ?? null); rowPdfRef.current?.click(); }}
                          className="text-emniyet-400 hover:text-emniyet-300 disabled:opacity-40">
                          {busy ? "Yükleniyor…" : "PDF yükle"}
                        </button>
                      ) : (
                        <span className="text-beton-600">—</span>
                      )}
                    </td>
                    <td className="py-2 px-3">
                      {canEdit && (
                        <div className="flex gap-2 opacity-0 group-hover:opacity-100 transition-opacity">
                          <button onClick={() => { setEditing(t); setAdding(false); }}
                            className="text-xs text-emniyet-400 hover:text-emniyet-300">Düzenle</button>
                          <button onClick={() => t.id && setConfirmDeleteId(t.id)}
                            className="text-xs text-red-500 hover:text-red-400">Sil</button>
                        </div>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {/* Satırdan PDF yükleme (gizli girdi) */}
      <input type="file" accept=".pdf" ref={rowPdfRef} className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f && rowPdfTarget) handleRowPdf(rowPdfTarget, f);
        }} />

      {confirmDeleteId && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="bg-beton-900 border border-beton-700 rounded-xl shadow-2xl p-6 w-full max-w-sm space-y-4">
            <p className="text-sm text-beton-200">Bu teminat mektubu kaydı ve bağlı PDF silinsin mi? Bu işlem geri alınamaz.</p>
            <div className="flex justify-end gap-2">
              <button onClick={() => setConfirmDeleteId(null)}
                className="rounded-md border border-beton-700 px-4 py-2 text-sm text-beton-300 hover:border-beton-500">
                Vazgeç
              </button>
              <button onClick={() => handleDelete(confirmDeleteId)}
                className="rounded-md bg-red-500 px-4 py-2 text-sm font-medium text-white-solid hover:brightness-110">
                Sil
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
