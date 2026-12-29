import { Fragment, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import { useProjects } from "../../projects/ProjectContext";
import { hataMetni, para } from "./EndirektPage";

// Direkt giderler: disiplin bazında keşif planı ve gerçekleşen. Veri girilmez;
// tutarlar hakediş, sipariş faturası, personel ve makine kayıtlarından gelir.

type Poz = { id: string; poz_no: string; tanim: string; planlanan: number; hakedis: number };
type Belge = { tur: string; aciklama: string; tutar: number; yol: string };
type Disiplin = {
  ad: string; planlanan: number; taseron: number; satinalma: number; personel: number; makine: number;
  pozlar: Poz[]; belgeler: Belge[];
};
type Ozet = { disiplinler: Disiplin[]; dovizli_kalem: number; secilmemis_maas: number; secilmemis_kira: number };

const kurus = (v: number) => Math.round(v * 100);
const gercek = (d: Disiplin) => (kurus(d.taseron) + kurus(d.satinalma) + kurus(d.personel) + kurus(d.makine)) / 100;
const topla = (ds: Disiplin[], f: (d: Disiplin) => number) => ds.reduce((s, d) => s + kurus(f(d)), 0) / 100;

function Harcanan({ plan, g }: { plan: number; g: number }) {
  if (plan <= 0) return <span className="text-beton-500">—</span>;
  const y = Math.round((g / plan) * 100);
  return (
    <span className="inline-flex items-center justify-end gap-2">
      <span className="inline-block h-1.5 w-20 overflow-hidden rounded bg-beton-800">
        <span className={"block h-full " + (y > 100 ? "bg-red-500" : "bg-emniyet-500")} style={{ width: `${Math.min(y, 100)}%` }} />
      </span>
      <span className={"w-11 text-right tabular-nums " + (y > 100 ? "text-red-500" : "text-beton-300")}>%{y}</span>
    </span>
  );
}

export default function DirektPage() {
  const { current } = useProjects();
  const pid = current?.id;
  const [ozet, setOzet] = useState<Ozet | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [acik, setAcik] = useState<Set<string>>(new Set());

  useEffect(() => {
    if (!pid) return;
    setOzet(null); setErr(null); setAcik(new Set());
    api<Ozet>(`/projects/${pid}/direkt`, { projectId: pid }).then(setOzet).catch((e) => setErr(hataMetni(e)));
  }, [pid]);

  if (!pid) return <p className="p-6 text-beton-400">Önce bir proje seçin.</p>;
  if (err) return <p className="p-6 text-red-400">{err}</p>;
  if (!ozet) return <p className="p-6 text-beton-400">Yükleniyor…</p>;

  const ds = ozet.disiplinler;
  const plan = topla(ds, (d) => d.planlanan);
  const g = topla(ds, gercek);
  const dagitilmamis = topla(ds.filter((d) => !d.ad), gercek);
  const kart = (ad: string, v: number, cls = "text-beton-100") => (
    <div className="rounded-xl border border-beton-800 bg-beton-900 p-4">
      <div className="text-xs text-beton-400">{ad}</div>
      <div className={`mt-1 text-xl font-semibold tabular-nums ${cls}`}>{para(v)} TL</div>
    </div>
  );
  const hucre = (v: number, cls = "text-beton-300") => <td className={`whitespace-nowrap px-3 py-2 text-right tabular-nums ${cls}`}>{para(v)}</td>;

  return (
    <div className="space-y-4 p-4 xl:p-6">
      <div>
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Direkt Giderler</h1>
        <p className="mt-1 text-sm text-beton-400">
          Tutarlar KDV hariç. Bu sayfaya veri girilmez; hakediş, sipariş faturası, personel ve makine kayıtlarından gelir.
        </p>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {kart("Planlanan (keşif)", plan)}
        {kart("Gerçekleşen", g)}
        {kart("Kalan", plan - g, plan - g < 0 ? "text-red-500" : "text-green-600")}
        {kart("Disipline dağıtılmamış", dagitilmamis, dagitilmamis > 0 ? "text-amber-400" : "text-beton-100")}
      </div>

      {ozet.dovizli_kalem > 0 && (
        <p className="text-sm text-amber-400">{ozet.dovizli_kalem} dövizli keşif kalemi planlanan tutara dahil edilmedi.</p>
      )}
      {(ozet.secilmemis_maas > 0 || ozet.secilmemis_kira > 0) && (
        <p className="text-sm text-amber-400">
          Gider yeri seçilmemiş {ozet.secilmemis_maas > 0 && <>{para(ozet.secilmemis_maas)} TL maaş </>}
          {ozet.secilmemis_kira > 0 && <>{para(ozet.secilmemis_kira)} TL makine kirası </>}
          var; toplamlara dahil değil. <Link to="/proje/endirekt" className="underline">Personel maaşları ve Makine kiraları</Link> bölümlerinden seçin.
        </p>
      )}

      {ds.length === 0 ? (
        <p className="rounded-lg border border-beton-800 bg-beton-900 px-4 py-6 text-sm text-beton-400">
          Henüz keşif kalemi ve direkt gider yok. <Link to="/proje/kesif" className="text-emniyet-400 hover:underline">Proje Keşfi</Link> sayfasından başlayın.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-lg border border-beton-800 bg-beton-900">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-beton-800 text-xs uppercase tracking-wide text-beton-500 whitespace-nowrap">
                {["Disiplin", "Planlanan (TL)", "Taşeron hakedişi", "Satın alma", "Direkt personel", "Kiralık makine", "Gerçekleşen (TL)", "Harcanan"].map((b, i) => (
                  <th key={b} className={`px-3 py-2 font-medium ${i ? "text-right" : "text-left"}`}>{b}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {ds.map((d) => {
                const a = acik.has(d.ad);
                const degistir = () => setAcik((s) => { const n = new Set(s); if (!n.delete(d.ad)) n.add(d.ad); return n; });
                return (
                  <Fragment key={d.ad}>
                    <tr className="cursor-pointer border-t border-beton-800 hover:bg-beton-950/40" onClick={degistir}>
                      <td className="px-3 py-2">
                        <button type="button" aria-expanded={a} className={"whitespace-nowrap font-semibold " + (d.ad ? "text-beton-200" : "text-amber-400")}>
                          {a ? "▾" : "▸"} {d.ad || "Dağıtılmamış"}
                        </button>
                      </td>
                      {hucre(d.planlanan)}
                      {hucre(d.taseron)}
                      {hucre(d.satinalma)}
                      {hucre(d.personel)}
                      {hucre(d.makine)}
                      {hucre(gercek(d), "font-semibold text-beton-100")}
                      <td className="whitespace-nowrap px-3 text-right"><Harcanan plan={d.planlanan} g={gercek(d)} /></td>
                    </tr>
                    {a && (
                      <tr>
                        <td colSpan={8} className="space-y-3 bg-beton-950/40 px-4 py-3">
                          {!d.ad && (
                            <p className="text-xs text-beton-400">
                              Disiplini belli olmayan tutarlar. Siparişlerde gider yerini sipariş sayfasından seçin; taşeron pozunu
                              Proje Keşfi'ndeki kaleme atayın ya da aynı poz numarasını kullanın.
                            </p>
                          )}
                          {d.pozlar.length > 0 && (
                            <div className="max-h-96 overflow-auto">
                              <table className="w-full text-xs">
                                <thead>
                                  <tr className="text-beton-500">
                                    {["Poz No", "Tanım", "Planlanan (TL)", "Taşeron hakedişi (TL)", "Kalan (TL)"].map((b, i) => (
                                      <th key={b} className={`py-1 pr-3 font-medium ${i > 1 ? "text-right" : "text-left"}`}>{b}</th>
                                    ))}
                                  </tr>
                                </thead>
                                <tbody>
                                  {d.pozlar.map((p) => (
                                    <tr key={p.id} className="border-t border-beton-800/50 text-beton-300">
                                      <td className="whitespace-nowrap py-1 pr-3">{p.poz_no || "—"}</td>
                                      <td className="py-1 pr-3">{p.tanim}</td>
                                      <td className="py-1 pr-3 text-right tabular-nums">{para(p.planlanan)}</td>
                                      <td className="py-1 pr-3 text-right tabular-nums text-beton-100">{para(p.hakedis)}</td>
                                      <td className={"py-1 pr-3 text-right tabular-nums " + (p.hakedis > p.planlanan ? "text-red-500" : "")}>{para(p.planlanan - p.hakedis)}</td>
                                    </tr>
                                  ))}
                                </tbody>
                              </table>
                            </div>
                          )}
                          {d.belgeler.length > 0 ? (
                            <ul className="space-y-0.5 text-xs text-beton-300">
                              {d.belgeler.map((b, i) => (
                                <li key={i}>
                                  <b className="tabular-nums text-beton-100">{para(b.tutar)} TL</b> ·{" "}
                                  {b.yol ? <Link to={b.yol} className="text-emniyet-400 hover:underline">{b.aciklama}</Link> : b.aciklama}
                                </li>
                              ))}
                            </ul>
                          ) : <p className="text-xs text-beton-500">Henüz gerçekleşen kayıt yok.</p>}
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
            <tfoot>
              <tr className="border-t border-beton-700 font-semibold">
                <td className="px-3 py-2 text-beton-200">Toplam</td>
                {hucre(plan, "text-beton-100")}
                {hucre(topla(ds, (d) => d.taseron), "text-beton-100")}
                {hucre(topla(ds, (d) => d.satinalma), "text-beton-100")}
                {hucre(topla(ds, (d) => d.personel), "text-beton-100")}
                {hucre(topla(ds, (d) => d.makine), "text-beton-100")}
                {hucre(g, "text-beton-100")}
                <td className="px-3 text-right"><Harcanan plan={plan} g={g} /></td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
      <p className="text-xs text-beton-500">
        Poz satırlarında yalnız taşeron hakedişi gösterilir; satın alma, personel ve makine tutarları disiplin düzeyindedir.
      </p>
    </div>
  );
}
