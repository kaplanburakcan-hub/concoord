import { useCallback, useEffect, useState } from "react";
import { api, RequestError } from "../../api/client";
import MoneyInput from "../../components/MoneyInput";
import { trToNumber } from "../../lib/money";
import EndirektKalemSecimi, { useEndirektKalemleri } from "./EndirektKalemSecimi";

// Siparişin faturaları ve gider yeri. Fatura tutarı seçilen direkt disipline
// ya da endirekt kalemin gerçekleşenine işler.

type Fatura = { id: string; fatura_no: string; tarih: string; tutar: number };
const para = (v: number) => v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const trTarih = (s: string) => s.split("-").reverse().join(".");
const bos = () => ({ fatura_no: "", tarih: new Date().toLocaleDateString("sv-SE"), tutar: "" });
const inp = "rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100";
function hata(e: unknown) {
  const d = e instanceof RequestError ? Object.values(e.api?.details ?? {}) : [];
  return d.length ? d.join("; ") : e instanceof Error ? e.message : "İşlem başarısız.";
}

export default function POFaturalari({ pid, poId, giderYeri, siparisTutari, duzenler, onDegisti }: {
  pid: string; poId: string; giderYeri: string; siparisTutari?: number; duzenler: boolean; onDegisti: () => void;
}) {
  const [liste, setListe] = useState<Fatura[]>([]);
  const [f, setF] = useState(bos);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { kalemler, disiplinler } = useEndirektKalemleri(pid);
  const base = `/projects/${pid}/purchase-orders/${poId}`;

  const yukle = useCallback(() =>
    api<{ faturalar: Fatura[] }>(`${base}/faturalar`, { projectId: pid })
      .then((r) => setListe(r.faturalar)).catch((e) => setErr(hata(e))), [base, pid]);
  useEffect(() => { yukle(); }, [yukle]);

  async function calistir(is: () => Promise<unknown>) {
    setErr(null);
    setBusy(true);
    try {
      await is();
      await yukle();
      onDegisti();
      return true;
    } catch (e) {
      setErr(hata(e));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function ekle(e: React.FormEvent) {
    e.preventDefault();
    const ok = await calistir(() => api(`${base}/faturalar`, {
      method: "POST", projectId: pid, body: { ...f, tutar: trToNumber(f.tutar) },
    }));
    if (ok) setF(bos());
  }

  const toplam = liste.reduce((s, x) => s + Math.round(x.tutar * 100), 0) / 100;

  return (
    <>
      <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Faturalar</h2>
      <div className="rounded-lg border border-beton-800 bg-beton-900 p-4 space-y-3">
        {disiplinler.length > 0 && (
          <label className="flex flex-wrap items-center gap-2 text-xs text-beton-300">
            Gider yeri
            <EndirektKalemSecimi kalemler={kalemler} disiplinler={disiplinler} value={giderYeri} disabled={!duzenler || busy} className="max-w-full"
              onChange={(v) => calistir(() => api(`${base}/endirekt-kalem`, { method: "PUT", projectId: pid, body: { kalem_id: v } }))} />
          </label>
        )}
        <p className="text-xs text-beton-500">
          {giderYeri.startsWith("direkt:")
            ? "Fatura tutarları Direkt Giderler'de bu disipline işler."
            : giderYeri
              ? "Fatura tutarları Endirekt Giderler'de bu kalemin gerçekleşenine işler; aynı tutarı orada elle girmeyin."
              : "Gider yeri seçilmezse faturalar Direkt Giderler'de \"Dağıtılmamış\" satırında görünür."}
          {" "}Nakit çıkışı aşağıdaki ödeme planından yazılır.
        </p>
        {err && <p className="text-sm text-red-400">{err}</p>}
        {liste.length === 0 && <p className="text-sm text-beton-500">Henüz fatura girilmedi.</p>}
        {liste.length > 0 && (
          <table className="w-full text-xs">
            <thead>
              <tr className="text-left text-beton-500">
                {["Fatura no", "Tarih", "Tutar (TL)", ""].map((b, i) => <th key={i} className="py-1 pr-3 font-medium">{b}</th>)}
              </tr>
            </thead>
            <tbody>
              {liste.map((x) => (
                <tr key={x.id} className="border-t border-beton-800/50 text-beton-300">
                  <td className="py-1 pr-3">{x.fatura_no}</td>
                  <td className="py-1 pr-3 tabular-nums">{trTarih(x.tarih)}</td>
                  <td className="py-1 pr-3 tabular-nums text-beton-100">{para(x.tutar)}</td>
                  <td className="py-1 text-right">
                    {duzenler && (
                      <button type="button" disabled={busy} className="text-red-400 hover:underline"
                        onClick={() => { if (window.confirm("Bu fatura silinsin mi?")) calistir(() => api(`/projects/${pid}/purchase-order-faturalari/${x.id}`, { method: "DELETE", projectId: pid })); }}>Sil</button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {siparisTutari != null && toplam > siparisTutari && (
          <p className="text-xs text-amber-400">Faturaların toplamı ({para(toplam)}) sipariş tutarını ({para(siparisTutari)}) aşıyor.</p>
        )}
        {duzenler && (
          <form onSubmit={ekle} className="border-t border-beton-800 pt-3 flex flex-wrap items-center gap-2">
            <input className={inp + " w-32"} placeholder="Fatura no *" value={f.fatura_no} onChange={(e) => setF({ ...f, fatura_no: e.target.value })} />
            <label className="text-xs text-beton-400">Tarih <input type="date" className={inp} value={f.tarih} onChange={(e) => setF({ ...f, tarih: e.target.value })} /></label>
            <MoneyInput className={inp + " w-36 text-right"} testId="po-fatura-tutar" placeholder="Tutar (TL) *" value={f.tutar} onChange={(v) => setF({ ...f, tutar: v })} />
            <span className="text-xs text-beton-500">KDV hariç</span>
            <button type="submit" disabled={busy || !f.fatura_no.trim() || !f.tutar || !f.tarih}
              className="rounded-md bg-emniyet-500 px-3 py-1.5 text-xs font-semibold text-white-solid hover:bg-emniyet-400 disabled:opacity-40">
              Faturayı kaydet
            </button>
          </form>
        )}
      </div>
    </>
  );
}
