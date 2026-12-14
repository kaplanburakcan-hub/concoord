// Parasal yuvarlama — backend/internal/money ile aynı kural:
// 2 hane, yarım yukarı (Excel YUVARLA / ROUND davranışı).

export function round2(x: number): number {
  const scaled = Math.abs(x) * 100;
  // İkili kayan nokta hatasını telafi eder (ör. 1.005 -> 1.01).
  const tol = scaled * Number.EPSILON * 4;
  return (Math.sign(x) * Math.floor(scaled + 0.5 + tol)) / 100;
}

export function lineTotal(qty: number, unitPrice: number): number {
  // Excel "görüntülendiği gibi duyarlılık": girdiler de 2 haneye yuvarlanır.
  return round2(round2(qty) * round2(unitPrice));
}

// Zaten yuvarlanmış tutarları kuruş (tam sayı) üzerinden toplar.
export function sumMoney(amounts: number[]): number {
  return amounts.reduce((s, v) => s + Math.round(v * 100), 0) / 100;
}

// Tutar alanları: kullanıcı yazarken binlik ayraçlı gösterim (ör. "200.000"),
// sunucuya gönderirken ayraçsız sayıya çevrilir. Number("200.000") JS'te noktayı
// ondalık sanıp 200 döndürdüğü için ham Number() kullanılmamalı.
export function formatTRAmount(raw: string): string {
  const neg = /^\s*-/.test(raw) ? "-" : "";
  const s = raw.replace(/[^\d,]/g, "");
  const commaIdx = s.indexOf(",");
  let intPart = commaIdx >= 0 ? s.slice(0, commaIdx) : s;
  const decPart = commaIdx >= 0 ? s.slice(commaIdx + 1).replace(/,/g, "").slice(0, 2) : undefined;
  intPart = intPart.replace(/^0+(?=\d)/, "").replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  if (!intPart && decPart === undefined) return "";
  return neg + (decPart !== undefined ? `${intPart || "0"},${decPart}` : intPart);
}

export function trToNumber(s: string): number {
  return Number((s || "").replace(/\./g, "").replace(",", ".")) || 0;
}

// Sayısal değeri (ör. 1250000.5) giriş alanı metnine çevirir.
export function amountToInput(v?: number | null): string {
  return v == null ? "" : formatTRAmount(String(v).replace(".", ","));
}
