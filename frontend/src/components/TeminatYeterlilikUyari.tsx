import { useEffect, useState } from "react";
import { api } from "../api/client";
import DurumKutusu from "./DurumKutusu";

// Kesin teminat yeterlilik uyarısı. Kural (KDV hariç):
//   (Sözleşme bedeli + Fiyat farkı) × kesin teminat oranı
//   ≤ aktif kesin mektuplar + aktif fiyat farkı mektupları
// Sonuç backend'de (GET /projects/{id}/guarantee-check) hesaplanır; burada
// yalnızca gösterilir. refreshKey değişince yeniden sorgulanır.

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
      <DurumKutusu ton="ok" baslik={`✓ Kesin teminat yeterli`}>
        Gerekli {tr(s.gerekli)} ₺ · Mevcut {tr(s.mevcut_toplam)} ₺
      </DurumKutusu>
    );
  }

  if (s.durum === "eksik") {
    return (
      <DurumKutusu ton="tehlike" baslik={`⚠ Kesin teminat yetersiz — ${tr(s.eksik)} ₺ eksik`}>
        <div>
          Gerekli {tr(s.gerekli)} ₺ · Mevcut {tr(s.mevcut_toplam)} ₺
          {s.kesin_teminat_orani != null && <> · Oran %{s.kesin_teminat_orani}</>}
        </div>
        {s.uyarilar.map((u, i) => <div key={i}>• {u}</div>)}
      </DurumKutusu>
    );
  }

  return (
    <DurumKutusu ton="uyari" baslik="⚠ Kesin teminat kontrol edilemedi">
      {s.uyarilar.map((u, i) => <div key={i}>• {u}</div>)}
    </DurumKutusu>
  );
}
