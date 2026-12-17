// Yüzde girişi: virgül kabul eder, 0–100 arasında sınırlar ve sağında % gösterir.
export function oranBicimle(ham: string): string {
  const temiz = ham.replace(/[^\d,]/g, "");
  const virgul = temiz.indexOf(",");
  const s = virgul >= 0 ? temiz.slice(0, virgul) + "," + temiz.slice(virgul + 1).replace(/,/g, "").slice(0, 2) : temiz;
  return Number(s.replace(",", ".")) > 100 ? "100" : s;
}

export default function OranInput({ value, onChange, disabled, title, className }: {
  value: string; onChange: (v: string) => void; disabled?: boolean; title?: string; className: string;
}) {
  return (
    <div className="relative" title={title}>
      <input
        type="text"
        inputMode="decimal"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(oranBicimle(e.target.value))}
        className={`${className} pr-7`}
      />
      <span className="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-sm text-beton-400">%</span>
    </div>
  );
}
