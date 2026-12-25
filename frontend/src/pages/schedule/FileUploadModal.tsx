import { useState } from "react";
import { apiUpload } from "../../api/client";
import ReplaceNotice from "./ReplaceNotice";

type Preview = {
  file_name: string; total: number; warnings: string[];
  columns: { key: string; label: string }[];
  summary: {
    activities: number; summaries: number; milestones: number; relations: number; resources: number;
    start: string; finish: string; weight_by: "cost" | "work" | "duration";
  };
  sample: { code: string; name: string; level: number; start: string; finish: string }[];
};

const ACCEPT = ".mpp,.xer,.xml";
const weightLabel = { cost: "maliyet", work: "adam-saat", duration: "süre" };

export default function FileUploadModal({ projectId, existing, onClose, onApplied }: {
  projectId: string; existing: number; onClose: () => void; onApplied: () => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [replace, setReplace] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  function form(): FormData {
    const fd = new FormData();
    fd.append("file", file as File);
    if (replace) fd.append("replace", "true");
    return fd;
  }

  async function send(action: "preview" | "apply") {
    setBusy(true);
    setErr(null);
    try {
      const r = await apiUpload<Preview>(`/projects/${projectId}/schedule/file/${action}`, form());
      if (action === "preview") setPreview(r);
      else onApplied();
    } catch (e: any) {
      const details = e?.api?.details ? Object.values(e.api.details).join(", ") : "";
      setErr(details || e?.api?.message || "Dosya işlenemedi.");
    } finally {
      setBusy(false);
    }
  }

  function choose(f: File | null) {
    setPreview(null);
    setErr(null);
    if (f && !/\.(mpp|xer|xml)$/i.test(f.name)) {
      setFile(null);
      setErr("Yalnız .mpp, .xer ve .xml dosyaları yüklenebilir.");
      return;
    }
    setFile(f);
  }

  const s = preview?.summary;

  return (
    <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={onClose}>
      <div className="w-full max-w-2xl rounded-xl border border-beton-700 bg-beton-900 p-5 max-h-[88vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
        <h2 className="font-display text-lg font-bold text-beton-100">Dosyadan Yükle</h2>
        <p className="mt-1 text-xs text-beton-400">
          MS Project (.mpp, .xml) veya Primavera P6 (.xer, .xml). WBS, tarihler, bağlantılar, kaynaklar, maliyet,
          adam-saat ve özel alanlar alınır; ek alanları tabloda "Sütun Ekle / Çıkar" ile görebilirsiniz.
        </p>

        <input
          type="file" accept={ACCEPT}
          onChange={(e) => choose(e.target.files?.[0] ?? null)}
          className="mt-4 block w-full text-xs text-beton-300"
        />
        <button
          onClick={() => send("preview")} disabled={!file || busy}
          className="mt-3 rounded-md border border-beton-700 text-beton-200 hover:bg-beton-800 disabled:opacity-60 px-3 py-1.5 text-xs font-semibold transition"
        >
          {busy && !preview ? "Okunuyor…" : "Önizle"}
        </button>

        {err && <p className="mt-3 text-xs text-red-400">{err}</p>}

        {preview && s && (
          <div className="mt-4 space-y-3 text-xs text-beton-300">
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-x-4 gap-y-1">
              <span>Faaliyet: <span className="font-mono">{s.activities}</span></span>
              <span>Özet (WBS) satırı: <span className="font-mono">{s.summaries}</span></span>
              <span>Kilometre taşı: <span className="font-mono">{s.milestones}</span></span>
              <span>Bağlantı: <span className="font-mono">{s.relations}</span></span>
              <span>Kaynak: <span className="font-mono">{s.resources}</span></span>
              <span>Ek alan: <span className="font-mono">{preview.columns.length}</span></span>
              <span>Başlangıç: <span className="font-mono">{s.start || "—"}</span></span>
              <span>Bitiş: <span className="font-mono">{s.finish || "—"}</span></span>
              <span>İlerleme ağırlığı: {weightLabel[s.weight_by]}</span>
            </div>
            {preview.warnings.map((w, i) => <p key={i} className="text-amber-400">{w}</p>)}
            <div className="max-h-56 overflow-y-auto rounded-lg border border-beton-800">
              <table className="w-full">
                <tbody>
                  {preview.sample.map((r, i) => (
                    <tr key={i} className="border-b border-beton-800/60">
                      <td className="px-2 py-1 font-mono text-beton-400 whitespace-nowrap">{r.code}</td>
                      <td className="px-2 py-1" style={{ paddingLeft: `${8 + r.level * 14}px` }}>{r.name}</td>
                      <td className="px-2 py-1 font-mono text-beton-400 whitespace-nowrap">{r.start}</td>
                      <td className="px-2 py-1 font-mono text-beton-400 whitespace-nowrap">{r.finish}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {preview.total > preview.sample.length && <p className="text-beton-500">İlk {preview.sample.length} satır gösteriliyor (toplam {preview.total}).</p>}
            <ReplaceNotice existing={existing} checked={replace} onChange={setReplace} />
          </div>
        )}

        <div className="mt-5 flex justify-end gap-2">
          <button onClick={onClose} className="rounded-md border border-beton-700 text-beton-300 hover:bg-beton-800 px-3 py-1.5 text-sm transition">
            Vazgeç
          </button>
          <button
            onClick={() => send("apply")} disabled={!preview || busy || (existing > 0 && !replace)}
            className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-3 py-1.5 text-sm transition"
          >
            {busy && preview ? "Kaydediliyor…" : "Yükle"}
          </button>
        </div>
      </div>
    </div>
  );
}
