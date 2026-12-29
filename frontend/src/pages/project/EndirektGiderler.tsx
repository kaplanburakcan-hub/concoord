import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import MoneyInput from "../../components/MoneyInput";
import { trToNumber } from "../../lib/money";
import { hataMetni, inp, para, type Kalem } from "./EndirektPage";
import EndirektTaseron, { type HakedisSatiri, type TaseronAtamasi } from "./EndirektTaseron";

// Bir kalemin gerçekleşen giderleri.

type Gider = { id: string; tarih: string; tutar: number; tedarikci: string; fatura_no: string; aciklama: string; odeme_tarihi: string };
type SiparisFaturasi = { po_id: string; po_no: string; tedarikci: string; fatura_no: string; tarih: string; tutar: number };
const trTarih = (s: string) => (s ? s.split("-").reverse().join(".") : "—");
const bos = () => ({ tarih: new Date().toLocaleDateString("sv-SE"), tutar: "", tedarikci: "", fatura_no: "", aciklama: "", odeme_tarihi: "" });

export default function EndirektGiderler({ projectId, kalem, duzenler, onDegisti }: {
  projectId: string; kalem: Kalem; duzenler: boolean; onDegisti: () => Promise<void>;
}) {
  const kalemId = kalem.id;
  const [taseron, setTaseron] = useState<{ atamalar: TaseronAtamasi[]; hakedisler: HakedisSatiri[] }>({ atamalar: [], hakedisler: [] });
  const [liste, setListe] = useState<Gider[] | null>(null);
  const [f, setF] = useState(bos);
  const [siparis, setSiparis] = useState<SiparisFaturasi[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const base = `/projects/${projectId}/endirekt`;

  const yukle = useCallback(() =>
    api<{ giderler: Gider[]; faturalar: SiparisFaturasi[]; taseronlar: TaseronAtamasi[]; hakedisler: HakedisSatiri[] }>(`${base}/kalemler/${kalemId}/giderler`, { projectId })
      .then((r) => { setListe(r.giderler); setSiparis(r.faturalar); setTaseron({ atamalar: r.taseronlar, hakedisler: r.hakedisler }); }).catch((e) => setErr(hataMetni(e))), [base, kalemId, projectId]);
  useEffect(() => { yukle(); }, [yukle]);

  async function calistir(is: () => Promise<unknown>) {
    setErr(null);
    setBusy(true);
    try {
      await is();
      await yukle();
      await onDegisti();
      return true;
    } catch (e) {
      setErr(hataMetni(e));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function ekle(e: React.FormEvent) {
    e.preventDefault();
    const ok = await calistir(() => api(`${base}/kalemler/${kalemId}/giderler`, {
      method: "POST", projectId, body: { ...f, tutar: trToNumber(f.tutar) },
    }));
    if (ok) setF(bos());
  }

  return (
    <div className="space-y-2">
      {siparis.length > 0 && (
        <ul className="space-y-0.5 text-xs text-beton-300">
          {siparis.map((s) => (
            <li key={s.po_id + s.fatura_no}>
              <span className="tabular-nums">{trTarih(s.tarih)}</span> · <b className="tabular-nums text-beton-100">{para(s.tutar)} TL</b> · {s.tedarikci} · fatura {s.fatura_no} ·{" "}
              <Link to={`/satinalma/siparisler/${s.po_id}`} className="text-emniyet-400 hover:underline">{s.po_no}</Link>
            </li>
          ))}
        </ul>
      )}
      {liste && liste.length === 0 && siparis.length === 0 && taseron.hakedisler.length === 0 && <p className="text-xs text-beton-400">Bu kaleme henüz gider girilmedi.</p>}
      {liste && liste.length > 0 && (
        <table className="w-full text-xs">
          <thead>
            <tr className="text-left text-beton-500">
              {["Tarih", "Tutar (TL)", "Tedarikçi", "Fatura no", "Açıklama", "Ödeme", ""].map((b, i) => <th key={i} className="py-1 pr-3 font-medium">{b}</th>)}
            </tr>
          </thead>
          <tbody>
            {liste.map((g) => (
              <tr key={g.id} className="text-beton-300">
                <td className="py-1 pr-3 tabular-nums">{trTarih(g.tarih)}</td>
                <td className="py-1 pr-3 tabular-nums text-beton-100">{para(g.tutar)}</td>
                <td className="py-1 pr-3">{g.tedarikci || "—"}</td>
                <td className="py-1 pr-3">{g.fatura_no || "—"}</td>
                <td className="py-1 pr-3">{g.aciklama || "—"}</td>
                <td className="py-1 pr-3 tabular-nums">{trTarih(g.odeme_tarihi)}</td>
                <td className="py-1 text-right">
                  {duzenler && (
                    <button type="button" disabled={busy} className="text-red-400 hover:underline"
                      onClick={() => { if (window.confirm("Bu gider silinsin mi?")) calistir(() => api(`${base}/giderler/${g.id}`, { method: "DELETE", projectId })); }}>Sil</button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {duzenler && (
        <form onSubmit={ekle} className="flex flex-wrap items-center gap-2">
          <label className="text-xs text-beton-400">Tarih <input type="date" className={inp} value={f.tarih} onChange={(e) => setF({ ...f, tarih: e.target.value })} /></label>
          <MoneyInput className={inp + " w-32 text-right"} testId={`gider-${kalemId}`} placeholder="Tutar *" value={f.tutar} onChange={(v) => setF({ ...f, tutar: v })} />
          <input className={inp + " w-36"} placeholder="Tedarikçi" value={f.tedarikci} onChange={(e) => setF({ ...f, tedarikci: e.target.value })} />
          <input className={inp + " w-28"} placeholder="Fatura no" value={f.fatura_no} onChange={(e) => setF({ ...f, fatura_no: e.target.value })} />
          <input className={inp + " min-w-[140px] flex-1"} placeholder="Açıklama" value={f.aciklama} onChange={(e) => setF({ ...f, aciklama: e.target.value })} />
          <label className="text-xs text-beton-400">Ödeme tarihi <input type="date" className={inp} value={f.odeme_tarihi} onChange={(e) => setF({ ...f, odeme_tarihi: e.target.value })} /></label>
          <button type="submit" disabled={busy || !f.tutar || !f.tarih} className="rounded-md bg-emniyet-500 px-3 py-1 text-xs font-medium text-white-solid disabled:opacity-50">Gideri kaydet</button>
          <span className="w-full text-xs text-beton-500">Ödeme tarihi girilirse tutar nakit akışa çıkış olarak yazılır. Aynı ödemeyi kasa fişi ya da sabit gider olarak da girmeyin.</span>
        </form>
      )}
      <EndirektTaseron projectId={projectId} kalem={kalem} atamalar={taseron.atamalar} hakedisler={taseron.hakedisler} calistir={calistir} busy={busy} />
      {err && <p className="text-xs text-red-400">{err}</p>}
    </div>
  );
}
