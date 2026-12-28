import { useEffect, useState } from "react";
import { api } from "../../api/client";
import type { KKD } from "../project/ZimmetKalemleri";
import { hataMetni } from "./UygunlukPage";

// Göreve göre gerekli belge, muayene ve KKD tanımları. Silmek yerine pasife alınır.

export type Gereklilik = {
  id: string; tur: "belge" | "muayene" | "kkd"; ad: string; kkd_id: string | null;
  gorevler: string[]; gecerlilik_ay: number | null; aktif: boolean;
};

const TUR = { belge: "Belge / eğitim", muayene: "Muayene", kkd: "KKD" };
const GOREVLER = ["İşçi", "Formen", "Teknisyen", "Mühendis", "Şef", "Yönetici", "Alt Yüklenici"];
type Form = { id: string; tur: Gereklilik["tur"]; ad: string; kkd_id: string; gorevler: string[]; ay: string; aktif: boolean };
const BOS: Form = { id: "", tur: "belge", ad: "", kkd_id: "", gorevler: [], ay: "", aktif: true };

const inp = "rounded-lg border border-beton-800 bg-beton-900 px-3 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";

export default function GereklilikListesi({ projectId, liste, personelGorevleri, duzenleyebilir, onDone }: {
  projectId: string; liste: Gereklilik[]; personelGorevleri: string[]; duzenleyebilir: boolean; onDone: () => void;
}) {
  const [form, setForm] = useState<Form | null>(null);
  const [kkd, setKkd] = useState<KKD[]>([]);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    api<{ kkd: KKD[] }>(`/projects/${projectId}/kkd`, { projectId }).then((r) => setKkd(r.kkd)).catch(() => setKkd([]));
  }, [projectId]);

  const gorevler = [...new Set([...GOREVLER, ...personelGorevleri, ...liste.flatMap((g) => g.gorevler)])];

  async function kaydet() {
    if (!form) return;
    setErr(null);
    try {
      await api(`/projects/${projectId}/isg/gereklilik`, {
        method: "POST", projectId,
        body: {
          id: form.id, tur: form.tur, ad: form.ad, kkd_id: form.tur === "kkd" ? form.kkd_id || null : null,
          gorevler: form.gorevler, gecerlilik_ay: form.ay ? Number(form.ay) : null, aktif: form.aktif,
        },
      });
      setForm(null);
      onDone();
    } catch (e) { setErr(hataMetni(e)); }
  }

  return (
    <div className="space-y-3">
      <p className="text-sm text-beton-400">
        Bu liste tüm projelerde ortaktır. Geçerlilik sürelerini iş yeri hekiminiz ya da OSGB ile doğrulayın.
      </p>
      {duzenleyebilir && !form && (
        <button onClick={() => setForm(BOS)} className="rounded-md bg-emniyet-500 px-3 py-1.5 text-sm font-medium text-white-solid hover:brightness-110">+ Gereklilik ekle</button>
      )}
      {form && (
        <div className="space-y-3 rounded-xl border border-beton-800 bg-beton-900 p-4">
          <div className="flex flex-wrap gap-2">
            <select className={inp} value={form.tur} disabled={!!form.id} onChange={(e) => setForm({ ...form, tur: e.target.value as Form["tur"] })}>
              {Object.entries(TUR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
            {form.tur === "kkd" ? (
              <select className={inp + " min-w-[220px] flex-1"} value={form.kkd_id} onChange={(e) => setForm({ ...form, kkd_id: e.target.value })}>
                <option value="">KKD seçin</option>
                {kkd.filter((k) => k.aktif || k.id === form.kkd_id).map((k) => <option key={k.id} value={k.id}>{k.ad}</option>)}
              </select>
            ) : (
              <input className={inp + " min-w-[220px] flex-1"} placeholder="Ad * (ör. Yüksekte çalışma eğitimi)" value={form.ad} onChange={(e) => setForm({ ...form, ad: e.target.value })} />
            )}
            <input className={inp + " w-52"} type="number" min={1} placeholder="Geçerlilik (ay), boş: süresiz" value={form.ay} onChange={(e) => setForm({ ...form, ay: e.target.value })} />
          </div>
          <fieldset className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-beton-300">
            <legend className="mb-1 text-xs text-beton-400">Hangi görevler için? Hiçbiri seçilmezse herkes için.</legend>
            {gorevler.map((g) => (
              <label key={g} className="flex items-center gap-1.5">
                <input type="checkbox" checked={form.gorevler.includes(g)}
                  onChange={(e) => setForm({ ...form, gorevler: e.target.checked ? [...form.gorevler, g] : form.gorevler.filter((x) => x !== g) })} />
                {g}
              </label>
            ))}
          </fieldset>
          {form.id && (
            <label className="flex items-center gap-2 text-sm text-beton-300">
              <input type="checkbox" checked={form.aktif} onChange={(e) => setForm({ ...form, aktif: e.target.checked })} /> Personelde aransın
            </label>
          )}
          <div className="flex gap-2">
            <button onClick={kaydet} disabled={form.tur === "kkd" ? !form.kkd_id : !form.ad.trim()}
              className="rounded-md bg-emniyet-500 px-4 py-1.5 text-sm font-medium text-white-solid disabled:opacity-50">Kaydet</button>
            <button onClick={() => { setForm(null); setErr(null); }} className="px-3 py-1.5 text-sm text-beton-400 hover:text-beton-100">Vazgeç</button>
          </div>
        </div>
      )}
      {err && <p className="text-sm text-red-400">{err}</p>}
      <div className="overflow-x-auto rounded-xl border border-beton-800 bg-beton-900">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-beton-800 text-left text-xs uppercase tracking-wide text-beton-400">
              {["Gereklilik", "Tür", "Görevler", "Geçerlilik", ""].map((b, i) => <th key={i} className="px-4 py-2.5 font-medium">{b}</th>)}
            </tr>
          </thead>
          <tbody>
            {liste.map((g) => (
              <tr key={g.id} className={`border-b border-beton-800 last:border-0 ${g.aktif ? "" : "opacity-50"}`}>
                <td className="px-4 py-2 text-beton-100">{g.ad}{!g.aktif && " (pasif)"}</td>
                <td className="px-4 py-2 text-beton-400">{TUR[g.tur]}</td>
                <td className="px-4 py-2 text-beton-400">{g.gorevler.join(", ") || "Herkes"}</td>
                <td className="px-4 py-2 text-beton-400">{g.gecerlilik_ay ? `${g.gecerlilik_ay} ay` : "Süresiz"}</td>
                <td className="px-4 py-2 text-right">
                  {duzenleyebilir && (
                    <button onClick={() => setForm({ id: g.id, tur: g.tur, ad: g.ad, kkd_id: g.kkd_id ?? "", gorevler: g.gorevler, ay: g.gecerlilik_ay ? String(g.gecerlilik_ay) : "", aktif: g.aktif })}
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
