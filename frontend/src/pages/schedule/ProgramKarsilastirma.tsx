import { useEffect, useMemo, useState } from "react";
import { api } from "../../api/client";

type Item = {
  id: string; wbs_code: string; name: string; parent_id: string | null;
  planned_start: string | null; planned_finish: string | null;
  baseline_start: string | null; baseline_finish: string | null;
  actual_start: string | null; actual_finish: string | null;
};

const bas = (i?: Item) => i ? i.actual_start ?? i.baseline_start ?? i.planned_start : null;
const bit = (i?: Item) => i ? i.actual_finish ?? i.baseline_finish ?? i.planned_finish : null;
const tarih = (d: string | null) => d ? new Date(d).toLocaleDateString("tr-TR") : "—";
const gunFarki = (a: string | null, b: string | null) =>
  a && b ? Math.round((Date.parse(b) - Date.parse(a)) / 86_400_000) : null;
const enGec = (items: Item[]) => items.map(bit).filter(Boolean).sort().pop() ?? null;

function Fark({ gun }: { gun: number | null }) {
  if (gun == null) return <span className="text-beton-500">—</span>;
  if (gun === 0) return <span className="text-beton-400">aynı</span>;
  return gun > 0
    ? <span className="text-red-400 font-semibold">{gun} gün geride</span>
    : <span className="text-green-500 font-semibold">{-gun} gün ileride</span>;
}

export default function ProgramKarsilastirma({ projectId }: { projectId: string }) {
  const [idari, setIdari] = useState<Item[] | null>(null);
  const [uygulama, setUygulama] = useState<Item[] | null>(null);
  const [hata, setHata] = useState(false);
  const [yalnizFark, setYalnizFark] = useState(false);

  useEffect(() => {
    const al = (p: string) => api<{ items: Item[] }>(`/projects/${projectId}/schedule?program=${p}`, { projectId });
    Promise.all([al("idari"), al("uygulama")])
      .then(([i, u]) => { setIdari(i.items); setUygulama(u.items); })
      .catch(() => setHata(true));
  }, [projectId]);

  // Kalemler WBS koduyla eşleşir (kopyalanan programda kodlar aynıdır).
  const satirlar = useMemo(() => {
    const m = new Map<string, { i?: Item; u?: Item }>();
    for (const i of idari ?? []) m.set(i.wbs_code, { i });
    for (const u of uygulama ?? []) m.set(u.wbs_code, { ...m.get(u.wbs_code), u });
    return [...m.entries()]
      .sort(([a], [b]) => a.localeCompare(b, "tr", { numeric: true }))
      .map(([kod, v]) => ({ kod, ...v, fark: gunFarki(bit(v.i), bit(v.u)) }));
  }, [idari, uygulama]);

  if (hata) return <p className="py-8 text-center text-red-400 text-sm">Programlar yüklenemedi.</p>;
  if (!idari || !uygulama) return <p className="py-8 text-center text-beton-400 text-sm">Yükleniyor…</p>;

  const gosterilen = yalnizFark ? satirlar.filter((s) => !s.i || !s.u || s.fark !== 0) : satirlar;

  return (
    <div className="mt-4">
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        {[["İdari program bitişi", tarih(enGec(idari))], ["Uygulama programı bitişi", tarih(enGec(uygulama))]].map(([l, v]) => (
          <div key={l} className="rounded-lg border border-beton-800 bg-beton-900 p-3">
            <div className="text-xs text-beton-400">{l}</div>
            <div className="mt-1 font-mono text-lg text-beton-100">{v}</div>
          </div>
        ))}
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3">
          <div className="text-xs text-beton-400">Uygulama, idariye göre</div>
          <div className="mt-1 text-lg"><Fark gun={gunFarki(enGec(idari), enGec(uygulama))} /></div>
        </div>
      </div>

      {(idari.length === 0 || uygulama.length === 0) && (
        <p className="mt-3 text-sm text-beton-400">
          {idari.length === 0 ? "İdari program henüz boş." : "Uygulama programı henüz boş."} Karşılaştırma için
          ilgili sekmede programı oluşturun ya da diğerinden kopyalayın.
        </p>
      )}

      <label className="mt-4 flex items-center gap-2 text-xs text-beton-400">
        <input type="checkbox" checked={yalnizFark} onChange={(e) => setYalnizFark(e.target.checked)} />
        Yalnız farklı olanları göster
      </label>

      <div className="mt-2 overflow-x-auto rounded-lg border border-beton-800">
        <table className="w-full text-sm">
          <thead className="bg-beton-900 text-xs text-beton-400">
            <tr>
              <th className="px-3 py-2 text-left">WBS</th>
              <th className="px-3 py-2 text-left">Kalem</th>
              <th className="px-3 py-2 text-left">İdari başlangıç – bitiş</th>
              <th className="px-3 py-2 text-left">Uygulama başlangıç – bitiş</th>
              <th className="px-3 py-2 text-right">Bitiş farkı</th>
            </tr>
          </thead>
          <tbody>
            {gosterilen.map((s) => (
              <tr key={s.kod} className="border-t border-beton-800">
                <td className="px-3 py-1.5 font-mono text-xs text-beton-400">{s.kod}</td>
                <td className="px-3 py-1.5 text-beton-200">{(s.u ?? s.i)!.name}</td>
                <td className="px-3 py-1.5 font-mono text-xs text-beton-300">
                  {s.i ? `${tarih(bas(s.i))} – ${tarih(bit(s.i))}` : "idari programda yok"}
                </td>
                <td className="px-3 py-1.5 font-mono text-xs text-beton-300">
                  {s.u ? `${tarih(bas(s.u))} – ${tarih(bit(s.u))}` : "uygulama programında yok"}
                </td>
                <td className="px-3 py-1.5 text-right text-xs"><Fark gun={s.fark} /></td>
              </tr>
            ))}
            {gosterilen.length === 0 && (
              <tr><td colSpan={5} className="px-3 py-6 text-center text-beton-400">
                {satirlar.length === 0 ? "Henüz kalem yok." : "İki program arasında fark yok."}
              </td></tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
