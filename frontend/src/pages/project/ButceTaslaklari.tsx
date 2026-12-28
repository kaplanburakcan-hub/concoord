// Kayıtlı bütçe taslakları: açma, silme ve sözleşme bedeliyle karşılaştırma.

type Ozet = {
  direct: number; indirect: number; central: number; statutory: number; reserves: number;
  provisional: number; management: number; profit: number; grand_total: number;
};
export type Taslak<L> = { id: string; draft_no: number; name: string; updated_at: string; lines: L[]; summary: Ozet };
export type TaslakVerisi<L> = { drafts: Taslak<L>[]; contract_amount: number | null; currency: string };

const para = (v: number) => v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const SATIRLAR: [string, (s: Ozet) => number][] = [
  ["Direkt maliyet (A)", (s) => s.direct],
  ["Şantiye endirekt (B)", (s) => s.indirect],
  ["Merkez ofis ve finansman (C)", (s) => s.central],
  ["Kanuni, sigorta (D)", (s) => s.statutory],
  ["Risk, provizyon, yönetim rezervi (E, P, F)", (s) => s.reserves + s.provisional + s.management],
  ["Toplam maliyet", (s) => s.grand_total - s.profit],
  ["Müteahhit karı (G)", (s) => s.profit],
  ["Bütçe genel toplamı", (s) => s.grand_total],
];

// Keşif bedelini onaylı bütçenin grup oranlarıyla dağıtır. Keşif fiyatları
// endirekt ve kârı ayrı taşımadığı için dağılım orandan gelir; yuvarlama farkı
// direkt maliyete yazılır ki toplam keşif bedeline eşit kalsın.
function kesifOzeti(kesif: number, o: Ozet): Ozet {
  const pay = (v: number) => Math.round((kesif * v * 100) / o.grand_total) / 100;
  const s = {
    indirect: pay(o.indirect), central: pay(o.central), statutory: pay(o.statutory),
    reserves: pay(o.reserves), provisional: pay(o.provisional), management: pay(o.management),
    profit: pay(o.profit),
  };
  const digerleri = Object.values(s).reduce((a, v) => a + Math.round(v * 100), 0);
  return { ...s, direct: (Math.round(kesif * 100) - digerleri) / 100, grand_total: kesif };
}

export default function ButceTaslaklari<L>({ veri, onayli, kesif, acikId, duzenler, onAc, onSil, onYeni }: {
  veri: TaslakVerisi<L>; onayli: Ozet | null; kesif: number; acikId: string | null; duzenler: boolean;
  onAc: (t: Taslak<L>) => void; onSil: (t: Taslak<L>) => void; onYeni: () => void;
}) {
  const sutunlar: { ad: string; s: Ozet; taslak?: Taslak<L> }[] = [
    ...(onayli && onayli.grand_total > 0 && kesif > 0 ? [{ ad: "Keşif", s: kesifOzeti(kesif, onayli) }] : []),
    ...(onayli ? [{ ad: "Onaylı bütçe", s: onayli }] : []),
    ...veri.drafts.map((t) => ({ ad: t.name, s: t.summary, taslak: t })),
  ];
  const sozlesme = veri.currency === "TRY" ? veri.contract_amount : null;
  // Beklenen kâr: sözleşme bedeli − müteahhit karı hariç toplam maliyet.
  const kar = (s: Ozet) => (sozlesme ?? 0) - (s.grand_total - s.profit);

  return (
    <section className="rounded-lg border border-beton-800 bg-beton-900">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-beton-800 px-4 py-2">
        <div className="text-sm font-semibold text-beton-200">
          Taslaklar ve karşılaştırma
          <span className="ml-3 text-xs font-normal text-beton-400">
            Sözleşme bedeli: {sozlesme ? `${para(sozlesme)} TL` : veri.currency !== "TRY" ? `${veri.currency} cinsinden, karşılaştırılmıyor` : "girilmemiş"}
          </span>
        </div>
        {duzenler && (
          <button type="button" onClick={onYeni} className="rounded-md border border-beton-700 px-3 py-1 text-xs text-beton-300 hover:text-beton-100">
            + Yeni taslak
          </button>
        )}
      </header>
      {sutunlar.length === 0 ? (
        <p className="px-4 py-3 text-sm text-beton-400">Henüz taslak yok. Tutarları girip aşağıdan “Taslak olarak kaydet” deyin.</p>
      ) : (
        <div className="overflow-x-auto">
          {sutunlar.some((c) => c.ad === "Keşif") && (
            <p className="px-4 pt-2 text-xs text-beton-500">Keşif sütunu: keşif bedeli, onaylı bütçenin grup oranlarına göre dağıtılmıştır.</p>
          )}
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-beton-800 text-beton-200">
                <th className="px-4 py-2 text-left text-xs font-medium uppercase tracking-wide text-beton-500">TL, KDV hariç</th>
                {sutunlar.map((c) => (
                  <th key={c.taslak?.id ?? c.ad} className={`px-4 py-2 text-right font-semibold ${c.taslak && c.taslak.id === acikId ? "bg-emniyet-500/10" : ""}`}>
                    {c.ad}
                    {c.taslak && (
                      <div className="text-xs font-normal">
                        <button type="button" onClick={() => onAc(c.taslak!)} className="text-emniyet-400 hover:underline">
                          {c.taslak.id === acikId ? "Açık" : "Aç"}
                        </button>
                        {duzenler && <button type="button" onClick={() => onSil(c.taslak!)} className="ml-2 text-red-400 hover:underline">Sil</button>}
                      </div>
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {SATIRLAR.map(([ad, deger]) => (
                <tr key={ad} className={`border-b border-beton-800 ${ad.includes("toplam") || ad.startsWith("Toplam") ? "font-semibold text-beton-100" : "text-beton-300"}`}>
                  <td className="px-4 py-1.5">{ad}</td>
                  {sutunlar.map((c) => <td key={c.taslak?.id ?? c.ad} className="px-4 py-1.5 text-right tabular-nums whitespace-nowrap">{para(deger(c.s))} TL</td>)}
                </tr>
              ))}
              {sozlesme != null && sozlesme > 0 && (
                <tr className="font-semibold">
                  <td className="px-4 py-2 text-beton-100">Beklenen kâr (sözleşme − maliyet)</td>
                  {sutunlar.map((c) => (
                    <td key={c.taslak?.id ?? c.ad} className={`px-4 py-2 text-right tabular-nums ${kar(c.s) < 0 ? "text-red-500" : "text-green-600"}`}>
                      {para(kar(c.s))} TL
                      <div className="text-xs font-normal">%{((kar(c.s) / sozlesme) * 100).toFixed(1).replace(".", ",")}</div>
                    </td>
                  ))}
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
