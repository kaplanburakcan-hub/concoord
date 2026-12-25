import { useState } from "react";
import { api } from "../../api/client";
import ReplaceNotice from "./ReplaceNotice";

type Norm = { id: string; kategori: string; imalat: string; birim: string; adam_saat: number; source: string };
type Link = { pred: string; dep_type: string; lag: number };
type Row = {
  item_id: string; code: string; kategori: string; name: string; birim: string; miktar: number;
  norm_id: string; norm_name: string; score: number; adam_saat: number;
  crew: number; days: number; start: string; finish: string; links: Link[];
  unit_hours: number; match_kind: string; source: string; poz_no: string;
};
type Summary = { items: number; matched: number; no_duration: number; work_days: number; finish: string };
type Estimate = { rows: Row[]; summary: Summary; norms: Norm[] };
type Override = { norm_id?: string; crew?: number; days?: number; unit_hours?: number };

const SOURCES: [string, string][] = [
  ["kullanici", "Kendi normlarım"], ["firma", "Firma verisi"],
  ["csb", "ÇŞB analizi"], ["navfac", "NAVFAC P-405"],
];
const sourceLabel = (s: string) => (s === "elle" ? "Elle girildi" : SOURCES.find(([k]) => k === s)?.[1] ?? "");

const trDate = (s: string) => (s ? s.split("-").reverse().join(".") : "—");

// Birim uyumu — backend'deki kuralın aynısı (kg → t dahil).
function canon(u: string) {
  const v = u.trim().toLocaleLowerCase("tr").replace("²", "2").replace("³", "3").replace(/\.$/, "");
  if (["m", "mt", "metre", "mtul"].includes(v)) return "m";
  if (v === "ton") return "t";
  if (v === "tk") return "takım";
  if (v === "ad") return "adet";
  return v;
}
const unitOk = (item: string, norm: string) => canon(item) === canon(norm) || (canon(item) === "kg" && canon(norm) === "t");

const inputCls = "rounded-md bg-beton-950 border border-beton-700 px-2 py-1 text-xs text-beton-100";

export default function EstimateModal({ projectId, existing, onClose, onApplied }: {
  projectId: string; existing: number; onClose: () => void; onApplied: () => void;
}) {
  const [start, setStart] = useState("");
  const [hours, setHours] = useState("9");
  const [week, setWeek] = useState("6");
  const [replace, setReplace] = useState(false);
  const [noNorms, setNoNorms] = useState(false);
  const [saved, setSaved] = useState<Record<string, boolean>>({});
  const [overrides, setOverrides] = useState<Record<string, Override>>({});
  const [est, setEst] = useState<Estimate | null>(null);
  const [stale, setStale] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const body = () => ({
    start_date: start, hours_per_day: Number(hours) || 9, days_per_week: Number(week), overrides, replace, no_norms: noNorms,
  });

  async function run(path: "estimate" | "estimate/apply") {
    setBusy(true);
    setErr(null);
    try {
      const r = await api<Estimate>(`/projects/${projectId}/schedule/${path}`, { method: "POST", body: body(), projectId });
      if (path === "estimate") {
        setEst(r);
        setStale(false);
      } else {
        onApplied();
      }
    } catch (e: any) {
      const details = e?.api?.details ? Object.values(e.api.details).join(", ") : "";
      setErr(details || e?.api?.message || "İşlem başarısız.");
    } finally {
      setBusy(false);
    }
  }

  // patch içinde undefined olan alan "otomatik"e döner.
  function edit(id: string, patch: Override) {
    setOverrides((o) => ({ ...o, [id]: { ...o[id], ...patch } }));
    setStale(true);
  }

  // Elle girilen değeri sonraki projelerde de kullanmak için.
  async function saveNorm(r: Row, hours: number) {
    setErr(null);
    try {
      await api("/manhour/norms", {
        method: "POST",
        body: { kategori: r.kategori, imalat_aciklamasi: r.name, birim: r.birim, ortalama_adam_saat: hours, poz_no: r.poz_no },
      });
      setSaved((m) => ({ ...m, [r.item_id]: true }));
    } catch (e: any) {
      const details = e?.api?.details ? Object.values(e.api.details).join(", ") : "";
      setErr(details || e?.api?.message || "Norm kaydedilemedi.");
    }
  }

  const s = est?.summary;

  return (
    <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={onClose}>
      <div className="w-full max-w-5xl rounded-xl border border-beton-700 bg-beton-900 p-5 max-h-[90vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
        <h2 className="font-display text-lg font-bold text-beton-100">Normlara Göre İş Programı Öngörüsü</h2>
        <p className="mt-1 text-xs text-beton-400">
          Süre = miktar × adam-saat normu ÷ (ekip × günlük saat). Bağımlılıklar imalat sırasına göre kurulur.
          Bu bir taslaktır: eşleşmeleri ve ekipleri kontrol edin. Resmi tatiller, mevsim ve blok/kat tekrarı hesaba katılmaz.
        </p>

        <div className="mt-4 flex flex-wrap items-end gap-3">
          <label className="text-xs text-beton-300">
            Yer teslimi tarihi
            <input type="date" value={start} onChange={(e) => { setStart(e.target.value); setStale(true); }} className={`mt-1 block ${inputCls}`} />
          </label>
          <label className="text-xs text-beton-300">
            Günlük çalışma (saat)
            <input type="number" min={1} max={24} value={hours} onChange={(e) => { setHours(e.target.value); setStale(true); }} className={`mt-1 block w-28 ${inputCls}`} />
          </label>
          <label className="text-xs text-beton-300">
            Haftalık gün
            <select value={week} onChange={(e) => { setWeek(e.target.value); setStale(true); }} className={`mt-1 block ${inputCls}`}>
              <option value="5">5</option>
              <option value="6">6</option>
              <option value="7">7</option>
            </select>
          </label>
          <button
            onClick={() => run("estimate")} disabled={!start || busy}
            className="rounded-md border border-beton-700 text-beton-200 hover:bg-beton-800 disabled:opacity-60 px-3 py-1.5 text-xs font-semibold transition"
          >
            {est ? "Yeniden Hesapla" : "Hesapla"}
          </button>
          <label className="flex items-center gap-2 text-xs text-beton-300 pb-1.5 cursor-pointer">
            <input type="checkbox" checked={noNorms} onChange={(e) => { setNoNorms(e.target.checked); setStale(true); }} />
            Hazır normları kullanma, değerleri ben gireceğim
          </label>
        </div>

        {err && <p className="mt-3 text-xs text-red-400">{err}</p>}

        {est && s && (
          <>
            <div className="mt-4 flex flex-wrap gap-x-5 gap-y-1 text-xs text-beton-300">
              <span>Kalem: <span className="font-mono">{s.items}</span></span>
              <span>Norm eşleşen: <span className="font-mono">{s.matched}</span></span>
              <span className={s.no_duration ? "text-amber-400" : ""}>Süresiz: <span className="font-mono">{s.no_duration}</span></span>
              <span>Toplam iş günü: <span className="font-mono">{s.work_days}</span></span>
              <span>Öngörülen bitiş: <span className="font-mono">{trDate(s.finish)}</span></span>
            </div>
            {s.no_duration > 0 && (
              <p className="mt-1 text-xs text-amber-400">
                Süresiz kalemler tarihsiz kaydedilir ve bağımlılık ağına girmez. Norm seçin ya da gün yazın.
              </p>
            )}

            <div className="mt-3 overflow-x-auto">
              <table className="w-full text-xs">
                <thead className="text-beton-400">
                  <tr className="text-left">
                    <th className="py-1 pr-2">WBS</th><th className="pr-2">Kalem</th><th className="pr-2">Norm</th><th className="pr-2">Adam-saat / birim</th>
                    <th className="pr-2">Ekip</th><th className="pr-2">Gün</th><th className="pr-2">Başlangıç</th>
                    <th className="pr-2">Bitiş</th><th>Öncüller</th>
                  </tr>
                </thead>
                <tbody className="text-beton-200">
                  {est.rows.map((r) => (
                    <tr key={r.item_id} className="border-t border-beton-800 align-top">
                      <td className="py-1.5 pr-2 font-mono">{r.code}</td>
                      <td className="pr-2 py-1.5">
                        {r.name}
                        <div className="text-beton-500">{r.kategori} · {r.miktar.toLocaleString("tr-TR")} {r.birim}</div>
                      </td>
                      <td className="pr-2 py-1">
                        <select
                          value={overrides[r.item_id]?.norm_id ?? r.norm_id}
                          onChange={(e) => edit(r.item_id, { norm_id: e.target.value, unit_hours: undefined })}
                          className={`w-52 ${inputCls} ${r.match_kind === "ad" && r.score < 0.75 ? "border-amber-500/60" : ""}`}
                        >
                          <option value="">— eşleşme yok —</option>
                          {SOURCES.map(([src, label]) => {
                            const list = est.norms.filter((n) => n.source === src && unitOk(r.birim, n.birim));
                            return list.length > 0 && (
                              <optgroup key={src} label={label}>
                                {list.map((n) => (
                                  <option key={n.id} value={n.id}>{n.imalat} ({n.adam_saat.toLocaleString("tr-TR")} a-s/{n.birim})</option>
                                ))}
                              </optgroup>
                            );
                          })}
                        </select>
                        {r.source && (
                          <div className="text-beton-500">{sourceLabel(r.source)}{r.match_kind === "poz" ? " · poz eşleşmesi" : ""}</div>
                        )}
                      </td>
                      <td className="pr-2 py-1">
                        <input
                          type="number" min={0} step="any"
                          value={overrides[r.item_id]?.unit_hours ?? (r.unit_hours ? Math.round(r.unit_hours * 10000) / 10000 : "")}
                          onChange={(e) => {
                            edit(r.item_id, { unit_hours: Number(e.target.value) || undefined, days: undefined });
                            setSaved((m) => ({ ...m, [r.item_id]: false }));
                          }}
                          className={`w-24 ${inputCls}`}
                        />
                        {(overrides[r.item_id]?.unit_hours ?? 0) > 0 && (
                          saved[r.item_id]
                            ? <div className="text-green-400">Kaydedildi</div>
                            : <button onClick={() => saveNorm(r, overrides[r.item_id]!.unit_hours!)} className="block text-beton-400 underline">Normlarıma kaydet</button>
                        )}
                      </td>
                      <td className="pr-2 py-1">
                        <input
                          type="number" min={1} value={overrides[r.item_id]?.crew ?? (r.crew || "")}
                          onChange={(e) => edit(r.item_id, { crew: Number(e.target.value) || undefined, days: undefined })}
                          className={`w-16 ${inputCls}`}
                        />
                      </td>
                      <td className="pr-2 py-1">
                        <input
                          type="number" min={1} value={overrides[r.item_id]?.days ?? (r.days || "")}
                          onChange={(e) => edit(r.item_id, { days: Number(e.target.value) || undefined })}
                          className={`w-16 ${inputCls}`}
                        />
                      </td>
                      <td className="pr-2 py-1.5 font-mono whitespace-nowrap">{trDate(r.start)}</td>
                      <td className="pr-2 py-1.5 font-mono whitespace-nowrap">{trDate(r.finish)}</td>
                      <td className="py-1.5 font-mono text-beton-400">
                        {r.links.map((l) => `${l.pred} ${l.dep_type}${l.lag ? `+${l.lag}` : ""}`).join(", ")}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}

        {est && <ReplaceNotice existing={existing} checked={replace} onChange={setReplace} />}

        <div className="mt-5 flex items-center justify-end gap-2">
          {est && stale && <span className="text-xs text-amber-400">Değişiklik var: önce yeniden hesaplayın.</span>}
          <button onClick={onClose} className="rounded-md border border-beton-700 text-beton-300 hover:bg-beton-800 px-3 py-1.5 text-sm transition">
            Vazgeç
          </button>
          <button
            onClick={() => run("estimate/apply")} disabled={!est || stale || busy || (existing > 0 && !replace)}
            className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-3 py-1.5 text-sm transition"
          >
            İş Programını Oluştur
          </button>
        </div>
      </div>
    </div>
  );
}
