// Keşif kalemlerinin yanında keşif, anlaşılan, onaylı ve taslak birim fiyatları.
import { Fragment } from "react";
import MoneyInput from "../../components/MoneyInput";
import { lineTotal, sumMoney } from "../../lib/money";
import type { Fiyatlar, KayitliFiyatlar, KesifKalemi } from "./kalemButce";

const sayi = (v: number) => v.toLocaleString("tr-TR", { maximumFractionDigits: 2 });
const tl = (v: number) => `${v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} TL`;
// Fiyat sütunu başlığı: hangi bütçe olduğu ve değerin ne olduğu.
const baslik = (ad: string) => <>{ad}<div className="font-normal text-beton-500">birim fiyat (TL)</div></>;

export type Sutun = { ad: string; fiyatlar: KayitliFiyatlar };

export default function KalemTablosu({ kalemler, sutunlar, duzenlenen }: {
  kalemler: KesifKalemi[];
  sutunlar: Sutun[]; // salt okunur bütçe sütunları (onaylı, taslaklar)
  duzenlenen: { ad: string; fiyatlar: Fiyatlar; yaz?: (id: string, v: string) => void; oku: (id: string) => number | null } | null;
}) {
  const gruplar = [...new Set(kalemler.map((k) => k.kategori))];
  const toplam = (fiyat: (k: KesifKalemi) => number | null | undefined) => {
    const t = kalemler.map((k) => { const f = fiyat(k); return f == null ? null : lineTotal(k.miktar, f); })
      .filter((v): v is number => v != null);
    return { adet: t.length, tutar: sumMoney(t) };
  };
  const hucre = (v: number | null | undefined) => (v == null ? <span className="text-beton-600">—</span> : tl(v));
  const anlasilan = toplam((k) => k.agreed_unit_price);
  const vurgu = "bg-emniyet-500/10";

  return (
    <section className="rounded-lg border border-beton-800 bg-beton-900">
      <header className="px-4 py-2 border-b border-beton-800 text-sm font-semibold text-beton-200">
        Keşif kalemleri <span className="ml-2 text-xs font-normal text-beton-400">birim fiyat (malzeme + işçilik), TL, KDV hariç</span>
      </header>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-beton-800 text-xs text-beton-500 whitespace-nowrap">
              <th className="px-3 py-2 text-left font-medium">Poz No</th>
              <th className="px-3 py-2 text-left font-medium">Kalem</th>
              <th className="px-3 py-2 text-right font-medium">Miktar</th>
              <th className="px-3 py-2 text-left font-medium">Birim</th>
              <th className="px-3 py-2 text-right font-medium">{baslik("Keşif")}</th>
              {duzenlenen && <th className={`px-3 py-2 text-right font-semibold text-beton-200 ${vurgu}`}>{baslik(duzenlenen.ad)}</th>}
              <th className="px-3 py-2 text-right font-medium">{baslik("Anlaşılan")}</th>
              {sutunlar.map((s, i) => <th key={i} className="px-3 py-2 text-right font-medium">{baslik(s.ad)}</th>)}
            </tr>
          </thead>
          <tbody>
            {gruplar.map((g) => (
              <Fragment key={g}>
                <tr className="bg-beton-950/60">
                  <td colSpan={6 + sutunlar.length + (duzenlenen ? 1 : 0)} className="px-3 py-1.5 text-xs font-semibold text-beton-400">{g}</td>
                </tr>
                {kalemler.filter((k) => k.kategori === g).map((k) => (
                  <tr key={k.id} className="border-b border-beton-800/50 text-right tabular-nums">
                    <td className="px-3 py-1.5 text-left text-xs whitespace-nowrap text-beton-400">{k.poz_no || "—"}</td>
                    <td className="px-3 py-1.5 text-left text-beton-200 min-w-64">{k.tanim}</td>
                    <td className="px-3 py-1.5 whitespace-nowrap text-beton-300">{sayi(k.miktar)}</td>
                    <td className="px-3 py-1.5 text-left text-beton-400">{k.birim}</td>
                    <td className="px-3 py-1.5 whitespace-nowrap text-beton-400">{tl(k.birim_fiyat)}</td>
                    {duzenlenen && (
                      <td className={`px-2 py-1 ${vurgu}`}>
                        {duzenlenen.yaz ? (
                          <div className="flex items-center justify-end gap-1.5">
                          <MoneyInput testId={`kalem-${k.id}`}
                            className="w-28 rounded-md bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-200 text-right outline-none focus:border-emniyet-500"
                            value={duzenlenen.fiyatlar[k.id] ?? ""} onChange={(v) => duzenlenen.yaz!(k.id, v)} />
                          <span className="text-xs text-beton-500">TL</span>
                          </div>
                        ) : hucre(duzenlenen.oku(k.id))}
                      </td>
                    )}
                    <td className={`px-3 py-1.5 whitespace-nowrap ${k.agreed_unit_price != null && k.agreed_unit_price > k.birim_fiyat ? "text-red-400" : "text-beton-300"}`}>
                      {hucre(k.agreed_unit_price)}
                    </td>
                    {sutunlar.map((s, i) => <td key={i} className="px-3 py-1.5 whitespace-nowrap text-beton-300">{hucre(s.fiyatlar?.[k.id])}</td>)}
                  </tr>
                ))}
              </Fragment>
            ))}
          </tbody>
          <tfoot>
            <tr className="text-right tabular-nums font-semibold text-beton-100">
              <td className="px-3 py-2 text-left" colSpan={4}>Toplam tutar (miktar × birim fiyat)</td>
              <td className="px-3 py-2">{tl(toplam((k) => k.birim_fiyat).tutar)}</td>
              {duzenlenen && <td className={`px-3 py-2 ${vurgu}`}>{(() => {
                const t = toplam((k) => duzenlenen.oku(k.id));
                return t.adet ? <>{tl(t.tutar)}<div className="text-[11px] font-normal text-beton-500">{t.adet} kalem</div></> : "—";
              })()}</td>}
              <td className="px-3 py-2">
                {anlasilan.adet ? <>{tl(anlasilan.tutar)}<div className="text-[11px] font-normal text-beton-500">{anlasilan.adet} kalem</div></> : "—"}
              </td>
              {sutunlar.map((s, i) => {
                const t = toplam((k) => s.fiyatlar?.[k.id]);
                return <td key={i} className="px-3 py-2">{t.adet ? tl(t.tutar) : "—"}</td>;
              })}
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}
