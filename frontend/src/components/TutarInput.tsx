// Ortak tutar girişi: yazarken binlik nokta / ondalık virgül biçimi (1.234.567,89).
// Değer metin olarak tutulur; gönderirken tutarSayisi ile sayıya çevrilir.

export const TUTAR_CLS =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-2.5 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";

// Tutarlar Türkçe biçimde yazılır: binlik nokta, ondalık virgül (1.234.567,89).
export function tutarBicimle(ham: string): string {
  const temiz = ham.replace(/[^\d,]/g, "");
  const virgul = temiz.indexOf(",");
  const tam = (virgul >= 0 ? temiz.slice(0, virgul) : temiz).replace(/^0+(?=\d)/, "");
  const ondalik = virgul >= 0 ? temiz.slice(virgul + 1).replace(/,/g, "").slice(0, 2) : null;
  const gruplu = tam.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  return ondalik !== null ? `${gruplu},${ondalik}` : gruplu;
}
export function tutarSayisi(bicim: string): number {
  return Number(bicim.replace(/\./g, "").replace(",", ".")) || 0;
}
export function tutarYaz(n: number | null | undefined): string {
  if (!n) return "";
  return tutarBicimle(String(Math.round(n * 100) / 100).replace(".", ","));
}
export function tutarGoster(n: number): string {
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

export function TutarAlani({
  value,
  onChange,
  className = TUTAR_CLS,
  placeholder,
}: {
  value: string;
  onChange: (v: string) => void;
  className?: string;
  placeholder?: string;
}) {
  return (
    <input
      className={className}
      inputMode="decimal"
      placeholder={placeholder}
      value={value}
      onChange={(e) => onChange(tutarBicimle(e.target.value))}
    />
  );
}
