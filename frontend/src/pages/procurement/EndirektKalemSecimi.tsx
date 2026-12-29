import { useEffect, useState } from "react";
import { api } from "../../api/client";

// Siparişin bağlanacağı endirekt kalem. Liste boşsa (kalem tanımlanmamış) alan gizlenir.

type Kalem = { id: string; kategori: string; bolum: string; ad: string };
const KATEGORI: Record<string, string> = {
  mobilizasyon: "Şantiye kurulumu ve mobilizasyon", proje_personel: "Proje personeli", dolayli_personel: "Dolaylı personel",
  arac_makine: "Araç, makine ve ekipman", akaryakit: "Akaryakıt", santiye_genel: "Şantiye genel giderleri",
  konaklama: "Teknik personel konaklama", merkez: "Merkez genel gider yansıtma",
};

export function useEndirektKalemleri(pid: string | undefined) {
  const [kalemler, setKalemler] = useState<Kalem[]>([]);
  useEffect(() => {
    if (!pid) return;
    api<{ kalemler: Kalem[] }>(`/projects/${pid}/procurement/endirekt-kalemleri`, { projectId: pid })
      .then((r) => setKalemler(r.kalemler))
      .catch(() => setKalemler([]));
  }, [pid]);
  return kalemler;
}

export default function EndirektKalemSecimi({ kalemler, value, onChange, disabled, className }: {
  kalemler: Kalem[]; value: string; onChange: (v: string) => void; disabled?: boolean; className?: string;
}) {
  const gruplar = [...new Set(kalemler.map((k) => k.kategori))];
  return (
    <select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)} aria-label="Endirekt kalem"
      className={"rounded-md bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 " + (className ?? "")}>
      <option value="">— endirekt değil —</option>
      {gruplar.map((g) => (
        <optgroup key={g} label={KATEGORI[g] ?? g}>
          {kalemler.filter((k) => k.kategori === g).map((k) => <option key={k.id} value={k.id}>{k.bolum ? `${k.bolum} · ${k.ad}` : k.ad}</option>)}
        </optgroup>
      ))}
    </select>
  );
}
