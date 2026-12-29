import { useEffect, useState } from "react";
import { api } from "../../api/client";
import DirektSecenekleri from "../../components/DirektSecenekleri";

// Siparişin gider yeri: direkt disiplin ya da endirekt kalem.

type Kalem = { id: string; kategori: string; bolum: string; ad: string };
const KATEGORI: Record<string, string> = {
  mobilizasyon: "Şantiye kurulumu ve mobilizasyon", proje_personel: "Proje personeli", dolayli_personel: "Dolaylı personel",
  arac_makine: "Araç, makine ve ekipman", akaryakit: "Akaryakıt", santiye_genel: "Şantiye genel giderleri",
  konaklama: "Teknik personel konaklama", merkez: "Merkez genel gider yansıtma",
};

export function useEndirektKalemleri(pid: string | undefined) {
  const [veri, setVeri] = useState<{ kalemler: Kalem[]; disiplinler: string[] }>({ kalemler: [], disiplinler: [] });
  useEffect(() => {
    if (!pid) return;
    api<{ kalemler: Kalem[]; disiplinler: string[] }>(`/projects/${pid}/procurement/endirekt-kalemleri`, { projectId: pid })
      .then(setVeri)
      .catch(() => setVeri({ kalemler: [], disiplinler: [] }));
  }, [pid]);
  return veri;
}

export default function EndirektKalemSecimi({ kalemler, disiplinler, value, onChange, disabled, className }: {
  kalemler: Kalem[]; disiplinler: string[]; value: string; onChange: (v: string) => void; disabled?: boolean; className?: string;
}) {
  const gruplar = [...new Set(kalemler.map((k) => k.kategori))];
  return (
    <select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)} aria-label="Gider yeri"
      className={"rounded-md bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 " + (className ?? "")}>
      <option value="">— seçilmedi —</option>
      <DirektSecenekleri disiplinler={disiplinler} />
      {gruplar.map((g) => (
        <optgroup key={g} label={`Endirekt · ${KATEGORI[g] ?? g}`}>
          {kalemler.filter((k) => k.kategori === g).map((k) => <option key={k.id} value={k.id}>{k.bolum ? `${k.bolum} · ${k.ad}` : k.ad}</option>)}
        </optgroup>
      ))}
    </select>
  );
}
