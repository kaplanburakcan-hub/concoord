import { useEffect, useState } from "react";
import { api } from "../../api/client";

// Zimmet formunun kalem düzenleyicisi. Her kalemde birim değer zorunludur.

export type KKD = {
  id: string; ad: string; kategori: string; birim: string; standart: string;
  varsayilan_deger: number | null; aktif: boolean;
};
type DepoKalemi = { id: string; malzeme_adi: string; birim: string; mevcut_miktar: number };

export type KalemGirdi = {
  key: string; kkd_id: string; depo_item_id: string; ad: string;
  miktar: string; birim: string; birim_deger: string;
};

export const yeniKalem = (): KalemGirdi => ({
  key: Math.random().toString(36).slice(2), kkd_id: "", depo_item_id: "", ad: "", miktar: "1", birim: "adet", birim_deger: "",
});

const sayi = (s: string) => Number(s.replace(",", "."));

export const kalemlerTamam = (ks: KalemGirdi[]) =>
  ks.length > 0 && ks.every((k) => k.ad.trim() && sayi(k.miktar) > 0 && sayi(k.birim_deger) > 0);

export const kalemGovdesi = (ks: KalemGirdi[]) =>
  ks.map((k) => ({
    kkd_id: k.kkd_id || null, depo_item_id: k.depo_item_id || null, ad: k.ad.trim(),
    miktar: sayi(k.miktar), birim: k.birim, birim_deger: sayi(k.birim_deger),
  }));

export const tl = (n: number) => n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const kucuk = (s: string) => s.toLocaleLowerCase("tr-TR").trim();

export default function ZimmetKalemleri({ projectId, value, onChange }: {
  projectId: string; value: KalemGirdi[]; onChange: (v: KalemGirdi[]) => void;
}) {
  const [kkd, setKkd] = useState<KKD[]>([]);
  const [depo, setDepo] = useState<DepoKalemi[]>([]);

  useEffect(() => {
    api<{ kkd: KKD[] }>(`/projects/${projectId}/kkd`, { projectId }).then((r) => setKkd(r.kkd.filter((k) => k.aktif))).catch(() => {});
    api<{ items: DepoKalemi[] }>(`/projects/${projectId}/warehouse-items`, { projectId }).then((r) => setDepo(r.items ?? [])).catch(() => {});
  }, [projectId]);

  const guncelle = (key: string, yama: Partial<KalemGirdi>) =>
    onChange(value.map((k) => (k.key === key ? { ...k, ...yama } : k)));

  function kkdSec(key: string, id: string) {
    const u = kkd.find((x) => x.id === id);
    if (!u) return guncelle(key, { kkd_id: "" });
    // Aynı adlı depo kalemi varsa stoktan düşmek için kendiliğinden seçilir.
    const stok = depo.find((d) => kucuk(d.malzeme_adi) === kucuk(u.ad));
    guncelle(key, {
      kkd_id: u.id, ad: u.ad, birim: u.birim, depo_item_id: stok?.id ?? "",
      ...(u.varsayilan_deger ? { birim_deger: String(u.varsayilan_deger) } : {}),
    });
  }

  const inp = "w-full rounded-md bg-beton-950 border border-beton-800 px-2 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";
  const toplam = value.reduce((t, k) => t + (sayi(k.miktar) * sayi(k.birim_deger) || 0), 0);
  const kategoriler = [...new Set(kkd.map((k) => k.kategori))];

  return (
    <div className="space-y-2">
      <label className="block text-xs text-beton-400">Zimmet kalemleri *</label>
      {value.map((k) => (
        <div key={k.key} className="rounded-md border border-beton-800 p-2 space-y-2">
          <div className="flex gap-2">
            <select className={inp} value={k.kkd_id} onChange={(e) => kkdSec(k.key, e.target.value)} aria-label="KKD">
              <option value="">KKD dışı ürün (adı elle yazın)</option>
              {kategoriler.map((g) => (
                <optgroup key={g} label={g}>
                  {kkd.filter((x) => x.kategori === g).map((x) => <option key={x.id} value={x.id}>{x.ad}</option>)}
                </optgroup>
              ))}
            </select>
            {value.length > 1 && (
              <button type="button" onClick={() => onChange(value.filter((x) => x.key !== k.key))}
                className="px-2 text-red-400 hover:text-red-300" aria-label="Kalemi sil">✕</button>
            )}
          </div>
          {!k.kkd_id && <input className={inp} placeholder="Ürün adı" value={k.ad} onChange={(e) => guncelle(k.key, { ad: e.target.value })} />}
          <div className="grid grid-cols-3 gap-2">
            <label className="text-[11px] text-beton-500">Miktar
              <input className={inp} inputMode="decimal" value={k.miktar} onChange={(e) => guncelle(k.key, { miktar: e.target.value })} />
            </label>
            <label className="text-[11px] text-beton-500">Birim
              <input className={inp} value={k.birim} onChange={(e) => guncelle(k.key, { birim: e.target.value })} />
            </label>
            <label className="text-[11px] text-beton-500">Birim değer (TL) *
              <input className={inp} inputMode="decimal" value={k.birim_deger} onChange={(e) => guncelle(k.key, { birim_deger: e.target.value })} />
            </label>
          </div>
          <label className="block text-[11px] text-beton-500">Depodan düş
            <select className={inp} value={k.depo_item_id} onChange={(e) => guncelle(k.key, { depo_item_id: e.target.value })}>
              <option value="">Depodan düşme</option>
              {depo.map((d) => <option key={d.id} value={d.id}>{d.malzeme_adi} (stok {d.mevcut_miktar} {d.birim})</option>)}
            </select>
          </label>
        </div>
      ))}
      <div className="flex items-center justify-between">
        <button type="button" onClick={() => onChange([...value, yeniKalem()])} className="text-xs text-emniyet-500 hover:underline">+ Kalem ekle</button>
        <span className="text-sm text-beton-300">Toplam: <b className="text-beton-100">{tl(toplam)} TL</b></span>
      </div>
    </div>
  );
}
