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
