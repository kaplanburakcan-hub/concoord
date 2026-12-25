// Mevcut iş programı varken oluşturma/içe aktarma için açık onay.
export default function ReplaceNotice({ existing, checked, onChange }: {
  existing: number; checked: boolean; onChange: (v: boolean) => void;
}) {
  if (existing === 0) return null;
  return (
    <label className="mt-4 flex items-start gap-2 rounded-lg border border-red-500/40 p-3 text-xs text-beton-200">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="mt-0.5" />
      <span>
        Mevcut {existing} kalemlik iş programı silinip yerine yenisi yazılsın. Elle girilen ilerleme, gerçekleşen
        tarihler ve elle kurulan bağlantılar yeni programa taşınmaz; dondurulmuş revizyonlar korunur.
      </span>
    </label>
  );
}
