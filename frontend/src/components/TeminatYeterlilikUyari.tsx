import { useEffect, useState } from "react";
import { api } from "../api/client";

// Kesin teminat yeterlilik uyarısı. Kural (KDV hariç):
//   (Sözleşme bedeli + Fiyat farkı) × kesin teminat oranı
//   ≤ aktif kesin mektuplar + aktif fiyat farkı mektupları
// Sonuç backend'de (GET /projects/{id}/guarantee-check) hesaplanır; burada
// yalnızca gösterilir. refreshKey değişince yeniden sorgulanır (örn. sözleşme
// kaydedilince).

type Sonuc = {
  durum: "yeterli" | "eksik" | "veri_eksik";
  kesin_teminat_orani?: number | null;
  sozlesme_bedeli?: number | null;
  fiyat_farki: number;
  gerekli: number;
  mevcut_toplam: number;
  eksik: number;
  uyarilar: string[];
};

function tr(n: number): string {
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

export default function TeminatYeterlilikUyari({ projectId, refreshKey = 0 }: { projectId: string; refreshKey?: number }) {
  const [s, setS] = useState<Sonuc | null>(null);

  useEffect(() => {
    let iptal = false;
    api<Sonuc>(`/projects/${projectId}/guarantee-check`, { projectId })
      .then((r) => { if (!iptal) setS(r); })
      .catch(() => { if (!iptal) setS(null); });
    return () => { iptal = true; };
  }, [projectId, refreshKey]);

  if (!s) return null;

  if (s.durum === "yeterli") {
    return (
      <div className="rounded-lg border border-green-500/40 bg-green-500/10 px-4 py-2.5 text-sm text-green-300 mb-4">
        ✓ Kesin teminat yeterli — gerekli {tr(s.gerekli)} ₺, mevcut {tr(s.mevcut_toplam)} ₺.
      </div>
    );
  }

  const kritik = s.durum === "eksik";
  return (
    <div className={`rounded-lg border px-4 py-3 text-sm mb-4 ${kritik ? "border-red-500/40 bg-red-500/10 text-red-200" : "border-yellow-500/40 bg-yellow-500/10 text-yellow-200"}`}>
      <div className="font-semibold mb-1">
        {kritik ? `⚠ Kesin teminat yetersiz — ${tr(s.eksik)} ₺ eksik` : "⚠ Kesin teminat kontrol edilemedi"}
      </div>
      {kritik && (
        <div className="text-xs opacity-90 mb-1">
          Gerekli {tr(s.gerekli)} ₺ · Mevcut {tr(s.mevcut_toplam)} ₺
          {s.kesin_teminat_orani != null && <> · Oran %{s.kesin_teminat_orani}</>}
        </div>
      )}
      <ul className="list-disc pl-5 text-xs space-y-0.5">
        {s.uyarilar.map((u, i) => <li key={i}>{u}</li>)}
      </ul>
    </div>
  );
}
