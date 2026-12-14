import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, apiDownload, apiUpload, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../ProjectContext";
import { lineTotal, sumMoney } from "../../lib/money";

const KATEGORILER = [
  "Mimari",
  "Betonarme",
  "Cephe",
  "Çatı",
  "Mekanik",
  "Elektrik",
  "Peyzaj",
  "Diğer",
];

// Disiplin/kategori bazlı ayırt edici renkler — her kategori kendi dolgu
// tonunu taşır, başlık gövdeden biraz daha koyu (daha yüksek opak) olur.
const KATEGORI_RENK: Record<string, { wrap: string; header: string; accent: string }> = {
  "Mimari":    { wrap: "border-blue-500/20 bg-blue-500/[0.06]",    header: "bg-blue-500/[0.14] border-blue-500/25",    accent: "bg-blue-500" },
  "Betonarme": { wrap: "border-orange-500/20 bg-orange-500/[0.06]", header: "bg-orange-500/[0.14] border-orange-500/25", accent: "bg-orange-500" },
  "Cephe":     { wrap: "border-cyan-500/20 bg-cyan-500/[0.06]",    header: "bg-cyan-500/[0.14] border-cyan-500/25",    accent: "bg-cyan-500" },
  "Çatı":      { wrap: "border-rose-500/20 bg-rose-500/[0.06]",    header: "bg-rose-500/[0.14] border-rose-500/25",    accent: "bg-rose-500" },
  "Mekanik":   { wrap: "border-emerald-500/20 bg-emerald-500/[0.06]", header: "bg-emerald-500/[0.14] border-emerald-500/25", accent: "bg-emerald-500" },
  "Elektrik":  { wrap: "border-yellow-500/20 bg-yellow-500/[0.06]", header: "bg-yellow-500/[0.14] border-yellow-500/25", accent: "bg-yellow-500" },
  "Peyzaj":    { wrap: "border-green-500/20 bg-green-500/[0.06]",  header: "bg-green-500/[0.14] border-green-500/25",  accent: "bg-green-500" },
  "Diğer":     { wrap: "border-violet-500/20 bg-violet-500/[0.06]", header: "bg-violet-500/[0.14] border-violet-500/25", accent: "bg-violet-500" },
};
// Listede olmayan kategoriler gizlenmez, "Diğer" altında gösterilir.
// Kayıttaki özgün kategori değeri değiştirilmez.
function grupKategori(kat: string) {
  return KATEGORILER.includes(kat) ? kat : "Diğer";
}
function katRenk(kat: string) {
  return KATEGORI_RENK[kat] ?? { wrap: "border-beton-800 bg-beton-900", header: "bg-beton-900 border-beton-800", accent: "bg-emniyet-500" };
}

const inpBase =
  "rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-200 " +
  "outline-none focus:border-emniyet-500 disabled:opacity-50";

type Item = {
  id?: string;
  kategori: string;
  poz_no: string;
  tanim: string;
  birim: string;
  miktar: number;
  birim_fiyat: number;
  para_birimi: string;
  aciklama: string;
  sira: number;
  work_item_id?: string | null;
  subcontractor_adi?: string | null;
  // editing state
  _dirty?: boolean;
  _new?: boolean;
};

type Sub = { id: string; company_name: string };
type Contract = { id: string; contract_no: string; subcontractor_id?: string };

function fmt(n: number): string {
  if (!n) return "—";
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function parseFmt(s: string): number {
  const clean = s.replace(/\./g, "").replace(",", ".");
  return parseFloat(clean) || 0;
}

function newItem(kategori: string, sira: number): Item {
  return {
    kategori, poz_no: "", tanim: "", birim: "m²",
    miktar: 0, birim_fiyat: 0, para_birimi: "TRY",
    aciklama: "", sira, _new: true, _dirty: true,
  };
}

const PARA_BIRIMLERI = ["TRY", "USD", "EUR"];

export default function ProjeKesfiPage() {
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const canEdit = can("projects.edit");
  const canAssign = can("contracts.upload");

  const [items, setItems] = useState<Item[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [saving, setSaving] = useState<Set<string>>(new Set());
  const [openKats, setOpenKats] = useState<Set<string>>(new Set(KATEGORILER));
  const [editingId, setEditingId] = useState<string | null>(null);
  const [assignItem, setAssignItem] = useState<Item | null>(null);
  const [importing, setImporting] = useState(false);
  const [importMsg, setImportMsg] = useState<string | null>(null);
  const importRef = useRef<HTMLInputElement>(null);
  const [pendingFile, setPendingFile] = useState<File | null>(null);
  const [clearing, setClearing] = useState(false);

  const load = useCallback(async () => {
    if (!pid) return;
    setLoading(true);
    setErr(null);
    try {
      const res = await api<{ items: Item[] }>(`/projects/${pid}/survey-items`, { projectId: pid });
      setItems(res.items ?? []);
    } catch (e) {
      if (!(e instanceof RequestError && e.status === 404)) {
        setErr("Keşif kalemleri yüklenemedi.");
      }
    } finally {
      setLoading(false);
    }
  }, [pid]);

  useEffect(() => { load(); }, [load]);

  // Kategori bazlı gruplama
  const grouped = useMemo(() => {
    const map = new Map<string, Item[]>();
    for (const kat of KATEGORILER) map.set(kat, []);
    for (const it of items) {
      map.get(grupKategori(it.kategori))!.push(it);
    }
    return map;
  }, [items]);

  // Kategori toplamları
  const katTotal = useMemo(() => {
    const t = new Map<string, number>();
    for (const [kat, its] of grouped) {
      t.set(kat, sumMoney(its.map(i => lineTotal(i.miktar, i.birim_fiyat))));
    }
    return t;
  }, [grouped]);

  const grandTotal = useMemo(
    () => sumMoney(Array.from(katTotal.values())),
    [katTotal]
  );

  function toggleKat(kat: string) {
    setOpenKats(prev => {
      const next = new Set(prev);
      if (next.has(kat)) next.delete(kat); else next.add(kat);
      return next;
    });
  }

  function addItem(kat: string) {
    const katItems = grouped.get(kat) ?? [];
    const sira = katItems.length;
    const it = newItem(kat, sira);
    const tempId = `_new_${Date.now()}`;
    const withId = { ...it, id: tempId };
    setItems(prev => [...prev, withId]);
    setEditingId(tempId);
    if (!openKats.has(kat)) setOpenKats(prev => new Set([...prev, kat]));
  }

  function updateLocal(id: string, field: string, value: string | number) {
    setItems(prev =>
      prev.map(it => it.id === id ? { ...it, [field]: value, _dirty: true } : it)
    );
  }

  async function saveItem(it: Item) {
    if (!pid || !it.id) return;
    const tempId = it.id;
    setSaving(prev => new Set([...prev, tempId]));
    try {
      if (it._new) {
        const res = await api<{ id: string }>(`/projects/${pid}/survey-items`, {
          method: "POST",
          body: {
            kategori: it.kategori,
            poz_no: it.poz_no,
            tanim: it.tanim,
            birim: it.birim,
            miktar: it.miktar,
            birim_fiyat: it.birim_fiyat,
            para_birimi: it.para_birimi,
            aciklama: it.aciklama,
            sira: it.sira,
          },
          projectId: pid,
        });
        setItems(prev => prev.map(x =>
          x.id === tempId ? { ...x, id: res.id, _new: false, _dirty: false } : x
        ));
      } else {
        await api(`/projects/${pid}/survey-items/${it.id}`, {
          method: "PATCH",
          body: {
            kategori: it.kategori,
            poz_no: it.poz_no,
            tanim: it.tanim,
            birim: it.birim,
            miktar: it.miktar,
            birim_fiyat: it.birim_fiyat,
            para_birimi: it.para_birimi,
            aciklama: it.aciklama,
            sira: it.sira,
          },
          projectId: pid,
        });
        setItems(prev => prev.map(x =>
          x.id === it.id ? { ...x, _dirty: false } : x
        ));
      }
      setEditingId(null);
    } catch {
      setErr("Kalem kaydedilemedi.");
    } finally {
      setSaving(prev => { const n = new Set(prev); n.delete(tempId); return n; });
    }
  }

  async function unassignSubcontractor(it: Item) {
    if (!pid || !it.id) return;
    if (!confirm(`"${it.tanim}" kaleminin taşeron ataması kaldırılsın mı? (Oluşturulan hakediş poz kaydı silinmez.)`)) return;
    try {
      await api(`/projects/${pid}/survey-items/${it.id}/unassign`, { method: "POST", projectId: pid });
      await load();
    } catch {
      setErr("Atama kaldırılamadı.");
    }
  }

  async function deleteItem(it: Item) {
    if (!pid || !it.id) return;
    if (it._new) {
      setItems(prev => prev.filter(x => x.id !== it.id));
      return;
    }
    if (!confirm(`"${it.tanim}" kalemi silinsin mi?`)) return;
    try {
      await api(`/projects/${pid}/survey-items/${it.id}`, { method: "DELETE", projectId: pid });
      setItems(prev => prev.filter(x => x.id !== it.id));
    } catch {
      setErr("Kalem silinemedi.");
    }
  }

  async function downloadTemplate() {
    if (!pid) return;
    try {
      await apiDownload(`/projects/${pid}/survey-items/template.xlsx`, "proje-kesfi-sablonu.xlsx");
    } catch {
      setErr("Şablon indirilemedi.");
    }
  }

  const savedCount = items.filter(i => !i._new).length;

  async function deleteAll() {
    if (!pid) return;
    if (!confirm(`Bu projedeki ${savedCount} keşif kaleminin tamamı silinsin mi? Taşerona atanmış kalemler korunur. Bu işlem ekrandan geri alınamaz.`)) return;
    setClearing(true);
    setImportMsg(null);
    setErr(null);
    try {
      const res = await api<{ deleted: number; kept: number }>(
        `/projects/${pid}/survey-items`, { method: "DELETE", projectId: pid }
      );
      let msg = `${res.deleted} kalem silindi.`;
      if (res.kept) msg += ` Taşerona atanmış ${res.kept} kalem korundu.`;
      setImportMsg(msg);
      await load();
    } catch {
      setErr("Kalemler silinemedi.");
    } finally {
      setClearing(false);
    }
  }

  // Projede kalem varsa önce "değiştir mi, ekle mi" diye sorulur.
  function pickFile(file: File) {
    if (savedCount > 0) setPendingFile(file);
    else doImport(file, "append");
  }

  async function doImport(file: File, mode: "append" | "replace") {
    setPendingFile(null);
    if (!pid) return;
    setImporting(true);
    setImportMsg(null);
    setErr(null);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await apiUpload<{ created: number; skipped: string[]; deleted: number; kept: number }>(
        `/projects/${pid}/survey-items/import?mode=${mode}`, fd
      );
      let msg = `${res.created} kalem içe aktarıldı.`;
      if (mode === "replace") msg += ` ${res.deleted} eski kalem silindi.`;
      if (res.kept) msg += ` Taşerona atanmış ${res.kept} kalem korundu; dosyada da varsa iki kez görünür.`;
      if (res.skipped?.length) msg += ` ${res.skipped.length} satır atlandı (${res.skipped.slice(0, 3).join("; ")}${res.skipped.length > 3 ? "…" : ""}).`;
      setImportMsg(msg);
      await load();
    } catch {
      setErr("İçe aktarma başarısız. .xlsx/.csv ve sütun düzenini kontrol edin (şablonu kullanın).");
    } finally {
      setImporting(false);
    }
  }

  if (!current) return <p className="p-6 text-beton-400">Önce üst bardan bir proje seçin.</p>;
  if (loading) return (
    <div className="p-6 text-beton-400 flex items-center gap-2">
      <span className="animate-spin inline-block">⏳</span> Yükleniyor…
    </div>
  );

  return (
    <div className="max-w-6xl mx-auto p-6 space-y-6">
      {/* Başlık + genel toplam */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Proje Keşfi</h1>
          <p className="mt-1 text-sm text-beton-400">{current.name}</p>
          {canEdit && (
            <div className="mt-2 flex items-center gap-3 flex-wrap">
              <button onClick={downloadTemplate}
                className="text-xs text-emniyet-500 hover:underline">
                Şablon indir (.xlsx)
              </button>
              <input ref={importRef} type="file" accept=".xlsx,.csv" className="hidden"
                onChange={(e) => { const file = e.target.files?.[0]; if (file) pickFile(file); e.currentTarget.value = ""; }} />
              <button onClick={() => importRef.current?.click()} disabled={importing}
                className="text-xs text-emniyet-500 hover:underline disabled:opacity-50">
                {importing ? "İçe aktarılıyor…" : "İçe aktar"}
              </button>
              {savedCount > 0 && (
                <button onClick={deleteAll} disabled={clearing || importing}
                  className="text-xs text-red-400 hover:underline disabled:opacity-50">
                  {clearing ? "Siliniyor…" : "Tümünü sil"}
                </button>
              )}
              <span className="text-[11px] text-beton-500">
                Kategori: Mimari, Betonarme, Cephe, Çatı, Mekanik, Elektrik, Peyzaj, Diğer
              </span>
            </div>
          )}
        </div>
        <div className="text-right">
          <p className="text-xs text-beton-500">Toplam Keşif Bedeli</p>
          <p className="text-2xl font-semibold text-beton-100 tabular-nums font-mono">
            {fmt(grandTotal)}
            <span className="text-sm text-beton-400 ml-1">TRY</span>
          </p>
        </div>
      </div>

      {err && (
        <div className="rounded-md bg-red-500/10 border border-red-500/30 px-4 py-3 text-sm text-red-400">
          {err}
        </div>
      )}
      {importMsg && (
        <div className="rounded-md bg-emniyet-500/10 border border-emniyet-500/30 px-4 py-3 text-sm text-emniyet-500">
          {importMsg}
        </div>
      )}

      {/* Kategoriler */}
      {KATEGORILER.map(kat => {
        const katItems = grouped.get(kat) ?? [];
        const total = katTotal.get(kat) ?? 0;
        const isOpen = openKats.has(kat);
        const renk = katRenk(kat);

        return (
          <div key={kat} className={`rounded-lg border overflow-hidden ${renk.wrap}`}>
            {/* Kategori başlığı */}
            <button
              onClick={() => toggleKat(kat)}
              className={`w-full flex items-center justify-between px-5 py-3
                         border-b transition-colors hover:brightness-110 ${renk.header}`}
            >
              <div className="flex items-center gap-3">
                <span className="text-beton-400 text-xs transition-transform"
                      style={{ transform: isOpen ? "rotate(90deg)" : "rotate(0)" }}>▶</span>
                <span className="text-sm font-semibold text-beton-100">{kat}</span>
                <span className="text-xs text-beton-500">
                  {katItems.length} kalem
                </span>
              </div>
              <span className="text-sm font-mono tabular-nums text-beton-400">
                {total > 0 ? fmt(total) + " TRY" : "—"}
              </span>
            </button>

            {/* Kalem listesi */}
            {isOpen && (
              <div>
                {katItems.length > 0 && (
                  <div className="overflow-x-auto">
                    <table className="w-full text-sm">
                      <thead>
                        <tr className="text-beton-500 text-xs border-b border-beton-800/40">
                          <th className="py-2 px-3 text-left font-medium w-14">Poz No</th>
                          <th className="py-2 px-3 text-left font-medium">Tanım</th>
                          <th className="py-2 px-3 text-left font-medium w-16">Birim</th>
                          <th className="py-2 px-3 text-right font-medium w-24">Miktar</th>
                          <th className="py-2 px-3 text-right font-medium w-32">Birim Fiyat</th>
                          <th className="py-2 px-3 text-right font-medium w-36">Tutar</th>
                          <th className="py-2 px-3 text-left font-medium w-32">Taşeron</th>
                          {canEdit && <th className="py-2 px-3 w-16" />}
                        </tr>
                      </thead>
                      <tbody>
                        {katItems.map(it => (
                          <tr key={it.id}
                              className={`border-b border-beton-800/20 group hover:bg-beton-800/40 transition-colors
                                          ${it._dirty ? "bg-blue-500/5" : ""}`}>
                            {editingId === it.id ? (
                              <EditRow
                                it={it}
                                onUpdate={(f, v) => updateLocal(it.id!, f, v)}
                                onSave={() => saveItem(it)}
                                onCancel={() => {
                                  if (it._new) setItems(p => p.filter(x => x.id !== it.id));
                                  else setEditingId(null);
                                }}
                                saving={saving.has(it.id!)}
                                canEdit={canEdit}
                              />
                            ) : (
                              <ViewRow
                                it={it}
                                canEdit={canEdit}
                                canAssign={canAssign}
                                onEdit={() => setEditingId(it.id!)}
                                onDelete={() => deleteItem(it)}
                                onAssign={() => setAssignItem(it)}
                                onUnassign={() => unassignSubcontractor(it)}
                              />
                            )}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                {canEdit && (
                  <div className="px-5 py-3 border-t border-beton-800/20">
                    <button
                      onClick={() => addItem(kat)}
                      className="text-xs text-emniyet-500 hover:text-emniyet-600 transition-colors"
                    >
                      + {kat} kalemi ekle
                    </button>
                  </div>
                )}

                {katItems.length === 0 && !canEdit && (
                  <p className="px-5 py-4 text-sm text-beton-500">
                    Bu kategoride henüz kalem yok.
                  </p>
                )}
              </div>
            )}
          </div>
        );
      })}

      {/* Özet tablo */}
      <div className="rounded-lg border border-beton-800 bg-beton-900 overflow-hidden">
        <div className="px-5 py-3 border-b border-beton-800 bg-beton-900">
          <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Keşif Özeti</h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <tbody>
              {KATEGORILER.map(kat => {
                const total = katTotal.get(kat) ?? 0;
                const pct = grandTotal > 0 ? (total / grandTotal * 100) : 0;
                if (total === 0) return null;
                const renk = katRenk(kat);
                return (
                  <tr key={kat} className="border-b border-beton-800/20">
                    <td className="px-5 py-2 text-beton-100">{kat}</td>
                    <td className="px-5 py-2 w-1/2">
                      <div className="flex items-center gap-2">
                        <div className="flex-1 bg-beton-800 rounded-full h-1.5 overflow-hidden">
                          <div
                            className={`h-full rounded-full transition-all ${renk.accent}`}
                            style={{ width: `${pct}%` }}
                          />
                        </div>
                        <span className="text-beton-500 text-xs w-10 text-right">
                          %{pct.toFixed(1)}
                        </span>
                      </div>
                    </td>
                    <td className="px-5 py-2 text-right font-mono tabular-nums text-beton-400">
                      {fmt(total)}
                    </td>
                    <td className="px-5 py-2 text-beton-500 w-12">TRY</td>
                  </tr>
                );
              })}
              <tr className="bg-beton-800/40 font-semibold">
                <td className="px-5 py-3 text-beton-100">Genel Toplam</td>
                <td />
                <td className="px-5 py-3 text-right font-mono tabular-nums text-beton-100">
                  {fmt(grandTotal)}
                </td>
                <td className="px-5 py-3 text-beton-400">TRY</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      {pendingFile && (
        <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={() => setPendingFile(null)}>
          <div className="w-full max-w-md rounded-xl border border-beton-700 bg-beton-900 p-5" onClick={(e) => e.stopPropagation()}>
            <h2 className="font-display text-lg font-bold text-beton-100">Keşifte {savedCount} kalem var</h2>
            <p className="mt-2 text-sm text-beton-400">
              "{pendingFile.name}" nasıl içe aktarılsın? Değiştirme, taşerona atanmamış mevcut kalemleri siler.
            </p>
            <div className="mt-4 flex flex-wrap justify-end gap-2 text-sm">
              <button onClick={() => setPendingFile(null)}
                className="rounded-md px-3 py-1.5 text-beton-400 hover:text-beton-100">Vazgeç</button>
              <button onClick={() => doImport(pendingFile, "append")}
                className="rounded-md border border-beton-700 px-3 py-1.5 text-beton-100">Üzerine ekle</button>
              <button onClick={() => doImport(pendingFile, "replace")}
                className="rounded-md bg-red-600 px-3 py-1.5 font-medium text-white-solid">Mevcutları sil ve yükle</button>
            </div>
          </div>
        </div>
      )}

      {assignItem && (
        <AssignModal
          item={assignItem}
          projectId={pid!}
          onClose={() => setAssignItem(null)}
          onAssigned={() => { setAssignItem(null); load(); }}
        />
      )}
    </div>
  );
}

// ── Taşeron atama modalı ─────────────────────────────────────────────────────

function AssignModal({ item, projectId, onClose, onAssigned }: {
  item: Item; projectId: string; onClose: () => void; onAssigned: () => void;
}) {
  const [subs, setSubs] = useState<Sub[]>([]);
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [subId, setSubId] = useState("");
  const [contractId, setContractId] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api<{ subcontractors: Sub[] }>(`/projects/${projectId}/subcontractors`, { projectId })
      .then((r) => setSubs(r.subcontractors ?? []));
  }, [projectId]);

  useEffect(() => {
    if (!subId) { setContracts([]); setContractId(""); return; }
    api<{ contracts: Contract[] }>(`/projects/${projectId}/contracts?subcontractor_id=${subId}`, { projectId })
      .then((r) => setContracts(r.contracts ?? []))
      .catch(() => setContracts([]));
  }, [projectId, subId]);

  async function assign() {
    setErr(null);
    if (!item.poz_no.trim()) {
      setErr("Atama yapabilmek için önce bu kalemde poz numarası girilmeli.");
      return;
    }
    setBusy(true);
    try {
      await api(`/projects/${projectId}/survey-items/${item.id}/assign-subcontractor`, {
        method: "POST", projectId,
        body: { subcontractor_id: subId, contract_id: contractId || null },
      });
      onAssigned();
    } catch (e: any) {
      setErr(e?.api?.message || "Atanamadı.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={onClose}>
      <div className="w-full max-w-sm rounded-xl border border-beton-700 bg-beton-900 p-5" onClick={(e) => e.stopPropagation()}>
        <h2 className="font-display text-lg font-bold text-beton-100">Taşeron Ata</h2>
        <p className="text-xs text-beton-400 mt-1">{item.poz_no} — {item.tanim}</p>
        <p className="mt-2 text-xs text-beton-500">
          Atama, bu kalemi seçilen taşeron altında gerçek bir hakediş poz kaydına dönüştürür — sonrasında
          hakediş akışından bağımsız olarak revize edilebilir.
        </p>

        <label className="block mt-4 text-xs text-beton-400 mb-1">Taşeron *</label>
        <select value={subId} onChange={(e) => setSubId(e.target.value)}
          className="w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-100">
          <option value="">Seçin</option>
          {subs.map((s) => <option key={s.id} value={s.id}>{s.company_name}</option>)}
        </select>

        {subId && (
          <>
            <label className="block mt-3 text-xs text-beton-400 mb-1">Sözleşme (opsiyonel)</label>
            <select value={contractId} onChange={(e) => setContractId(e.target.value)}
              className="w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-100">
              <option value="">Seçin (opsiyonel)</option>
              {contracts.map((c) => <option key={c.id} value={c.id}>{c.contract_no}</option>)}
            </select>
          </>
        )}

        {err && <p className="mt-2 text-sm text-red-400">{err}</p>}

        <div className="mt-5 flex justify-end gap-2">
          <button onClick={onClose} className="rounded-md border border-beton-700 text-beton-300 hover:bg-beton-800 px-3 py-1.5 text-sm transition">
            İptal
          </button>
          <button onClick={assign} disabled={busy || !subId}
            className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-3 py-1.5 text-sm transition">
            {busy ? "Atanıyor…" : "Ata"}
          </button>
        </div>
      </div>
    </div>
  );
}

// ── Görüntüleme satırı ────────────────────────────────────────────────────────

function ViewRow({ it, canEdit, canAssign, onEdit, onDelete, onAssign, onUnassign }: {
  it: Item; canEdit: boolean; canAssign: boolean;
  onEdit: () => void; onDelete: () => void; onAssign: () => void; onUnassign: () => void;
}) {
  return (
    <>
      <td className="py-2 px-3 text-beton-500 text-xs">{it.poz_no || "—"}</td>
      <td className="py-2 px-3 text-beton-100">
        {it.tanim}
        {grupKategori(it.kategori) !== it.kategori && (
          <span className="ml-2 text-[11px] text-beton-500">({it.kategori})</span>
        )}
      </td>
      <td className="py-2 px-3 text-beton-400">{it.birim}</td>
      <td className="py-2 px-3 text-right tabular-nums text-beton-400">
        {it.miktar.toLocaleString("tr-TR", { maximumFractionDigits: 2 })}
      </td>
      <td className="py-2 px-3 text-right tabular-nums font-mono text-beton-400">
        {fmt(it.birim_fiyat)}
      </td>
      <td className="py-2 px-3 text-right tabular-nums font-mono text-beton-100 font-medium">
        {fmt(lineTotal(it.miktar, it.birim_fiyat))}
      </td>
      <td className="py-2 px-3">
        {it.work_item_id ? (
          <div className="flex items-center gap-1.5">
            <span className="rounded bg-emniyet-500/15 text-emniyet-400 text-xs px-1.5 py-0.5 whitespace-nowrap">
              {it.subcontractor_adi ?? "Atanmış"}
            </span>
            {canAssign && (
              <button onClick={onUnassign} title="Atamayı kaldır"
                      className="text-beton-500 hover:text-red-400 transition-colors text-xs">✕</button>
            )}
          </div>
        ) : canAssign ? (
          <button onClick={onAssign}
                  className="text-xs text-beton-500 hover:text-emniyet-500 transition-colors underline decoration-dotted">
            Ata
          </button>
        ) : (
          <span className="text-beton-600 text-xs">—</span>
        )}
      </td>
      {canEdit && (
        <td className="py-2 px-3">
          <div className="flex gap-1 opacity-0 group-hover:opacity-100 transition-opacity justify-end">
            <button onClick={onEdit}
                    className="text-beton-500 hover:text-emniyet-500 transition-colors text-xs px-1.5 py-0.5 rounded">
              Düzenle
            </button>
            <button onClick={onDelete}
                    className="text-beton-500 hover:text-red-400 transition-colors text-xs px-1.5 py-0.5 rounded">
              Sil
            </button>
          </div>
        </td>
      )}
    </>
  );
}

// ── Düzenleme satırı ─────────────────────────────────────────────────────────

function EditRow({ it, onUpdate, onSave, onCancel, saving, canEdit }: {
  it: Item;
  onUpdate: (field: string, value: string | number) => void;
  onSave: () => void;
  onCancel: () => void;
  saving: boolean;
  canEdit: boolean;
}) {
  return (
    <>
      <td className="py-1 px-2">
        <input type="text" value={it.poz_no}
               onChange={e => onUpdate("poz_no", e.target.value)}
               className={`${inpBase} w-14`} placeholder="Poz" />
      </td>
      <td className="py-1 px-2">
        <input type="text" value={it.tanim}
               onChange={e => onUpdate("tanim", e.target.value)}
               className={`${inpBase} w-full`} placeholder="İmalat tanımı" autoFocus />
      </td>
      <td className="py-1 px-2">
        <input type="text" value={it.birim}
               onChange={e => onUpdate("birim", e.target.value)}
               className={`${inpBase} w-16`} placeholder="m²" />
      </td>
      <td className="py-1 px-2">
        <input type="number" value={it.miktar || ""}
               onChange={e => onUpdate("miktar", parseFloat(e.target.value) || 0)}
               className={`${inpBase} w-24 text-right tabular-nums`}
               placeholder="0" min={0} step="any" />
      </td>
      <td className="py-1 px-2">
        <input type="text" inputMode="numeric"
               defaultValue={it.birim_fiyat ? fmt(it.birim_fiyat) : ""}
               onBlur={e => onUpdate("birim_fiyat", parseFmt(e.target.value))}
               className={`${inpBase} w-32 text-right font-mono tabular-nums`}
               placeholder="0,00" />
      </td>
      <td className="py-1 px-2 text-right font-mono tabular-nums text-beton-400 text-xs">
        {fmt(lineTotal(it.miktar, it.birim_fiyat))}
      </td>
      <td className="py-1 px-2" />
      <td className="py-1 px-2">
        <div className="flex gap-1">
          <button onClick={onSave} disabled={saving || !it.tanim}
                  className="text-xs bg-emniyet-500 text-white-solid px-2 py-0.5 rounded
                             hover:bg-emniyet-600 disabled:opacity-50 transition-colors whitespace-nowrap">
            {saving ? "…" : "Kaydet"}
          </button>
          <button onClick={onCancel}
                  className="text-xs text-beton-500 hover:text-beton-100 px-1.5 py-0.5 transition-colors">
            İptal
          </button>
        </div>
      </td>
    </>
  );
}
