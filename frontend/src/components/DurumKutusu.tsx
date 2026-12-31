import type { ReactNode } from "react";

// Ortak durum/uyarı kutusu. Açık ve koyu temada okunur olması için YALNIZCA
// light temada da çevrilen tonları kullanır: text-{red,amber,green,sky}-400
// (index.css'te 300/400 tonları açık temada koyulaştırılır). 200/100 tonları
// açık temada çevrilmez ve açık zeminde okunmaz — kullanmayın.
// Kontrol: npm run check:colors (build'de de çalışır).

export type DurumTonu = "ok" | "uyari" | "tehlike" | "bilgi";

const TON: Record<DurumTonu, { kutu: string; baslik: string }> = {
  ok: { kutu: "border-green-500/40 bg-green-500/10", baslik: "text-green-400" },
  uyari: { kutu: "border-amber-500/40 bg-amber-500/10", baslik: "text-amber-400" },
  tehlike: { kutu: "border-red-500/40 bg-red-500/10", baslik: "text-red-400" },
  bilgi: { kutu: "border-sky-500/40 bg-sky-500/10", baslik: "text-sky-400" },
};

export default function DurumKutusu({
  ton, baslik, children, className = "",
}: {
  ton: DurumTonu;
  baslik?: ReactNode;
  children?: ReactNode;
  className?: string;
}) {
  const t = TON[ton];
  return (
    <div className={`rounded-lg border px-4 py-2.5 text-sm mb-4 ${t.kutu} ${className}`}>
      {baslik && <div className={`font-semibold ${t.baslik}`}>{baslik}</div>}
      {children && <div className="text-beton-300 text-xs mt-1 space-y-0.5">{children}</div>}
    </div>
  );
}
