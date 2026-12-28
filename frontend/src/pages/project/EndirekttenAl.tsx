import { useState } from "react";
import { api } from "../../api/client";

// Endirekt giderler sayfasındaki planlanan toplamları bütçe satırlarına aktarır.
// Aktarım düzenlenen bütçeye yazılır; kalıcı olması için kaydedilir.

type Satir = { line_code: string; parent_code: string; kind: string };
type Veri = {
  kategoriler: { kod: string; butce_kodu: string }[];
  kalemler: { kategori: string; planlanan: number }[];
};

export type Aktarim = { tutarlar: Record<string, number>; mesaj: string };

export async function endirektTutarlari(projectId: string, satirlar: Satir[]): Promise<Aktarim> {
  const v = await api<Veri>(`/projects/${projectId}/endirekt`, { projectId });
  const kurus: Record<string, number> = {};
  for (const c of v.kategoriler) {
    const t = v.kalemler.filter((k) => k.kategori === c.kod).reduce((s, k) => s + Math.round(k.planlanan * 100), 0);
    if (t > 0) kurus[c.butce_kodu] = (kurus[c.butce_kodu] ?? 0) + t;
  }
  const tutarlar: Record<string, number> = {};
  const atlanan: string[] = [];
  for (const [kod, t] of Object.entries(kurus)) {
    const satir = satirlar.find((s) => s.line_code === kod);
    // Alt kalemli ya da oranlı satırın tutarı elle yazılamaz.
    if (!satir || satir.kind !== "amount" || satirlar.some((s) => s.parent_code === kod)) atlanan.push(kod);
    else tutarlar[kod] = t / 100;
  }
  const yazilan = Object.keys(tutarlar).sort().join(", ");
  const mesaj = Object.keys(kurus).length === 0
    ? "Endirekt Giderler sayfasında henüz planlanan tutar yok."
    : [
        yazilan && `Endirekt giderler ${yazilan} satırlarına aktarıldı.`,
        atlanan.length > 0 && `${atlanan.sort().join(", ")} satırı bulunamadığı ya da alt kalemli olduğu için aktarılmadı.`,
      ].filter(Boolean).join(" ");
  return { tutarlar, mesaj };
}

export default function EndirekttenAl({ projectId, satirlar, onAl }: {
  projectId: string; satirlar: Satir[]; onAl: (tutarlar: Record<string, number>) => void;
}) {
  const [bilgi, setBilgi] = useState<string | null>(null);

  async function al() {
    setBilgi(null);
    try {
      const a = await endirektTutarlari(projectId, satirlar);
      onAl(a.tutarlar);
      setBilgi(a.mesaj);
    } catch {
      setBilgi("Endirekt giderler okunamadı.");
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      <button type="button" onClick={al} className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-300 hover:text-beton-100">
        Endirekt detaydan tutarları al
      </button>
      {bilgi && <span className="text-sm text-beton-400">{bilgi}</span>}
    </div>
  );
}
