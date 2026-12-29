import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import MoneyInput from "../../components/MoneyInput";
import { amountToInput, trToNumber } from "../../lib/money";
import { inp, para, type Kalem } from "./EndirektPage";

// Kaleme taşeron ataması. Atama taşeronun hakedişinde bir poz açar; kalemin
// gerçekleşenine yalnız kesinleşen hakediş yazılır.

export type TaseronAtamasi = { id: string; taseron: string; poz_no: string; miktar: number; birim: string; birim_fiyat: number; gerceklesen: number };
export type HakedisSatiri = { id: string; taseron: string; donem_no: number; poz_no: string; tutar: number; tarih: string };

const trTarih = (s: string) => (s ? s.split("-").reverse().join(".") : "—");
const sayiMetni = (v: number) => String(Math.round(v * 1000) / 1000).replace(".", ",");

export default function EndirektTaseron({ projectId, kalem, atamalar, hakedisler, calistir, busy }: {
  projectId: string; kalem: Kalem; atamalar: TaseronAtamasi[]; hakedisler: HakedisSatiri[];
  calistir: (is: () => Promise<unknown>) => Promise<boolean>; busy: boolean;
}) {
  const { can } = useAuth();
  const atayabilir = can("contracts.upload");
  const [taseronlar, setTaseronlar] = useState<{ id: string; company_name: string }[]>([]);
  const fiyat = kalem.birim_fiyat ?? 0;
  const miktar = fiyat > 0 && kalem.planlanan > 0 ? kalem.planlanan / fiyat : kalem.miktar ?? 0;
  const bos = () => ({ sub: "", miktar: miktar > 0 ? sayiMetni(miktar) : "", fiyat: fiyat > 0 ? amountToInput(fiyat) : "" });
  const [f, setF] = useState(bos);

  useEffect(() => {
    if (!atayabilir) return;
    api<{ subcontractors: { id: string; company_name: string }[] }>(`/projects/${projectId}/subcontractors`, { projectId })
      .then((r) => setTaseronlar(r.subcontractors ?? [])).catch(() => setTaseronlar([]));
  }, [projectId, atayabilir]);

  async function ata(e: React.FormEvent) {
    e.preventDefault();
    const ok = await calistir(() => api(`/projects/${projectId}/endirekt/kalemler/${kalem.id}/taseron`, {
      method: "POST", projectId,
      body: { subcontractor_id: f.sub, miktar: trToNumber(f.miktar), birim_fiyat: trToNumber(f.fiyat) },
    }));
    if (ok) setF(bos());
  }

  return (
    <div className="space-y-1.5 border-t border-beton-800 pt-2">
      <div className="text-xs font-semibold text-beton-300">Taşeron</div>
      {atamalar.map((a) => (
        <div key={a.id} className="flex flex-wrap items-center gap-x-3 text-xs text-beton-300">
          <b className="text-beton-100">{a.taseron}</b>
          <span className="tabular-nums">{a.poz_no} · {sayiMetni(a.miktar)} {a.birim} × {para(a.birim_fiyat)} TL</span>
          <span className="tabular-nums">kesinleşen hakediş {para(a.gerceklesen)} TL</span>
          {atayabilir && (
            <button type="button" disabled={busy} className="text-red-400 hover:underline"
              onClick={() => { if (window.confirm(`${a.taseron} ataması kaldırılsın mı?`)) calistir(() => api(`/projects/${projectId}/endirekt/taseron-atamalari/${a.id}`, { method: "DELETE", projectId })); }}>Kaldır</button>
          )}
        </div>
      ))}
      {hakedisler.length > 0 && (
        <ul className="space-y-0.5 text-xs text-beton-400">
          {hakedisler.map((h) => (
            <li key={h.id + h.poz_no}>
              <span className="tabular-nums">{trTarih(h.tarih)}</span> · <b className="tabular-nums text-beton-100">{para(h.tutar)} TL</b> · {h.taseron} ·{" "}
              <Link to={`/hakedis/${h.id}`} className="text-emniyet-400 hover:underline">{h.donem_no}. hakediş</Link>
            </li>
          ))}
        </ul>
      )}
      {atayabilir && taseronlar.length === 0 && atamalar.length === 0 && (
        <p className="text-xs text-beton-500">Atamak için önce <Link to="/taseronlar" className="text-emniyet-400 hover:underline">Taşeronlar</Link> sayfasından taşeron ekleyin.</p>
      )}
      {atayabilir && taseronlar.length > 0 && (
        <form onSubmit={ata} className="flex flex-wrap items-center gap-2">
          <select aria-label="Taşeron" className={inp} value={f.sub} onChange={(e) => setF({ ...f, sub: e.target.value })}>
            <option value="">— taşeron seçin —</option>
            {taseronlar.map((t) => <option key={t.id} value={t.id}>{t.company_name}</option>)}
          </select>
          <label className="text-xs text-beton-400">Miktar ({kalem.birim}){" "}
            <input className={inp + " w-24 text-right"} inputMode="decimal" value={f.miktar} onChange={(e) => setF({ ...f, miktar: e.target.value.replace(/[^\d,]/g, "") })} />
          </label>
          <MoneyInput className={inp + " w-32 text-right"} testId={`taseron-fiyat-${kalem.id}`} placeholder="Birim fiyat (TL)" value={f.fiyat} onChange={(v) => setF({ ...f, fiyat: v })} />
          <button type="submit" disabled={busy || !f.sub || !f.miktar || !f.fiyat} className="rounded-md bg-emniyet-500 px-3 py-1 text-xs font-medium text-white-solid disabled:opacity-50">Taşeron ata</button>
        </form>
      )}
      <p className="text-xs text-beton-500">Atama gider yazmaz; gerçekleşene bu pozun kesinleşen hakedişleri (KDV hariç) işler. Aynı işi elle gider olarak da girmeyin.</p>
    </div>
  );
}
