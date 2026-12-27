import { useCallback, useEffect, useState } from "react";
import { api, RequestError } from "../../api/client";
import type { KKD } from "./ZimmetKalemleri";

// KKD listesi: zimmette seçilen ürünler. Silmek yerine pasife alınır.

type Form = { id: string; ad: string; kategori: string; birim: string; standart: string; deger: string; aktif: boolean };
const BOS: Form = { id: "", ad: "", kategori: "", birim: "adet", standart: "", deger: "", aktif: true };

export default function KKDListesi({ projectId, duzenleyebilir }: { projectId: string; duzenleyebilir: boolean }) {
  const [liste, setListe] = useState<KKD[]>([]);
  const [form, setForm] = useState<Form | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const yukle = useCallback(() => {
    api<{ kkd: KKD[] }>(`/projects/${projectId}/kkd`, { projectId }).then((r) => setListe(r.kkd)).catch(() => setErr("Liste yüklenemedi."));
  }, [projectId]);
  useEffect(() => { yukle(); }, [yukle]);

  async function kaydet() {
    if (!form) return;
    setErr(null);
    try {
      await api(`/projects/${projectId}/kkd`, {
        method: "POST", projectId,
        body: {
          id: form.id, ad: form.ad, kategori: form.kategori, birim: form.birim, standart: form.standart, aktif: form.aktif,
          varsayilan_deger: form.deger ? Number(form.deger.replace(",", ".")) : null,
        },
      });
      setForm(null);
      yukle();
    } catch (e) {
      const d = e instanceof RequestError ? Object.values(e.api?.details ?? {}) : [];
      setErr(d.length ? d.join("; ") : e instanceof Error ? e.message : "Kaydedilemedi.");
    }
  }

  const inp = "rounded-lg border border-beton-800 bg-beton-900 px-3 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";
  const kategoriler = [...new Set(liste.map((k) => k.kategori))];

  return (
    <div className="space-y-3">
      {duzenleyebilir && !form && (
        <button onClick={() => setForm(BOS)} className="rounded-md bg-emniyet-500 px-3 py-1.5 text-sm font-medium text-white-solid hover:brightness-110">+ KKD ekle</button>
      )}
      {form && (
        <div className="rounded-xl border border-beton-800 bg-beton-900 p-4 space-y-3">
          <div className="flex flex-wrap gap-2">
            <input className={inp + " flex-1 min-w-[180px]"} placeholder="Ürün adı *" value={form.ad} onChange={(e) => setForm({ ...form, ad: e.target.value })} />
            <input className={inp} placeholder="Kategori" list="kkd-kategori" value={form.kategori} onChange={(e) => setForm({ ...form, kategori: e.target.value })} />
            <datalist id="kkd-kategori">{kategoriler.map((k) => <option key={k} value={k} />)}</datalist>
            <input className={inp + " w-24"} placeholder="Birim" value={form.birim} onChange={(e) => setForm({ ...form, birim: e.target.value })} />
            <input className={inp + " w-36"} placeholder="Standart" value={form.standart} onChange={(e) => setForm({ ...form, standart: e.target.value })} />
            <input className={inp + " w-44"} inputMode="decimal" placeholder="Varsayılan değer (TL)" value={form.deger} onChange={(e) => setForm({ ...form, deger: e.target.value })} />
          </div>
          {form.id && (
            <label className="flex items-center gap-2 text-sm text-beton-300">
              <input type="checkbox" checked={form.aktif} onChange={(e) => setForm({ ...form, aktif: e.target.checked })} /> Zimmette seçilebilsin
            </label>
          )}
          <div className="flex gap-2">
            <button onClick={kaydet} disabled={!form.ad.trim()} className="rounded-md bg-emniyet-500 px-4 py-1.5 text-sm font-medium text-white-solid disabled:opacity-50">Kaydet</button>
            <button onClick={() => { setForm(null); setErr(null); }} className="px-3 py-1.5 text-sm text-beton-400 hover:text-beton-100">Vazgeç</button>
          </div>
        </div>
      )}
      {err && <p className="text-sm text-red-400">{err}</p>}
      <div className="rounded-xl border border-beton-800 bg-beton-900 overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-beton-800 text-left text-xs uppercase tracking-wide text-beton-400">
              {["Ürün", "Kategori", "Birim", "Standart", "Varsayılan değer", ""].map((b, i) => <th key={i} className="px-4 py-2.5 font-medium">{b}</th>)}
            </tr>
          </thead>
          <tbody>
            {liste.map((k) => (
              <tr key={k.id} className={`border-b border-beton-800 last:border-0 ${k.aktif ? "" : "opacity-50"}`}>
                <td className="px-4 py-2 text-beton-100">{k.ad}{!k.aktif && " (pasif)"}</td>
                <td className="px-4 py-2 text-beton-400">{k.kategori}</td>
                <td className="px-4 py-2 text-beton-400">{k.birim}</td>
                <td className="px-4 py-2 text-beton-400 whitespace-nowrap">{k.standart || "—"}</td>
                <td className="px-4 py-2 text-beton-400 tabular-nums">{k.varsayilan_deger ? `${k.varsayilan_deger.toLocaleString("tr-TR")} TL` : "—"}</td>
                <td className="px-4 py-2 text-right">
                  {duzenleyebilir && (
                    <button onClick={() => setForm({ id: k.id, ad: k.ad, kategori: k.kategori, birim: k.birim, standart: k.standart, deger: k.varsayilan_deger ? String(k.varsayilan_deger) : "", aktif: k.aktif })}
                      className="text-xs text-emniyet-500 hover:underline">Düzenle</button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
