import { useCallback, useEffect, useState } from "react";
import * as XLSX from "xlsx";
import { api, RequestError } from "../../api/client";
import { useProjects } from "../ProjectContext";
import { useAuth } from "../../auth/AuthContext";
import GereklilikListesi, { type Gereklilik } from "./GereklilikListesi";

// Personel İSG eksikleri: göreve göre gerekli belge, muayene ve KKD'nin durumu.

type Durum = "tamam" | "yaklasiyor" | "suresi_gecmis" | "eksik" | "uygun_degil";
type Kalem = { gereklilik_id: string; durum: Durum; tarih: string | null; bitis: string | null; kayit_id: string | null };
type Kisi = { id: string; ad_soyad: string; gorev: string; firma: string; kalemler: Kalem[] };

const DURUM: Record<Durum, { ad: string; cls: string }> = {
  tamam:         { ad: "Tamam",          cls: "bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-300" },
  yaklasiyor:    { ad: "Süresi doluyor", cls: "bg-yellow-100 text-yellow-700 dark:bg-yellow-900/40 dark:text-yellow-300" },
  suresi_gecmis: { ad: "Süresi geçmiş",  cls: "bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300" },
  eksik:         { ad: "Eksik",          cls: "bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300" },
  uygun_degil:   { ad: "Uygun değil",    cls: "bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300" },
};
const KOTU: Durum[] = ["eksik", "suresi_gecmis", "uygun_degil"];
const trTarih = (s: string | null) => (s ? s.split("-").reverse().join(".") : "—");
const bugun = () => new Date().toLocaleDateString("sv-SE");

const inp = "rounded-lg border border-beton-800 bg-beton-900 px-3 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";

export function hataMetni(e: unknown): string {
  const d = e instanceof RequestError ? Object.values(e.api?.details ?? {}) : [];
  return d.length ? d.join("; ") : e instanceof Error ? e.message : "Kaydedilemedi.";
}

export default function UygunlukPage() {
  const { current: proj } = useProjects();
  const { can } = useAuth();
  const [sekme, setSekme] = useState<"personel" | "gereklilik">("personel");
  const [gereklilikler, setGereklilikler] = useState<Gereklilik[]>([]);
  const [kisiler, setKisiler] = useState<Kisi[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [ara, setAra] = useState("");
  const [gorev, setGorev] = useState("");
  const [firma, setFirma] = useState("");
  const [goster, setGoster] = useState<"sorunlu" | "yaklasan" | "tumu">("sorunlu");
  const [secili, setSecili] = useState<Set<string>>(new Set());
  const [acik, setAcik] = useState<string | null>(null);
  const [form, setForm] = useState({ gereklilik_id: "", tarih: bugun(), bitis: "", sonuc: "" });
  const [bilgi, setBilgi] = useState<string | null>(null);

  const yukle = useCallback(() => {
    if (!proj?.id) return;
    api<{ gereklilikler: Gereklilik[]; personel: Kisi[] }>(`/projects/${proj.id}/isg/uygunluk`, { projectId: proj.id })
      .then((r) => { setGereklilikler(r.gereklilikler); setKisiler(r.personel); })
      .catch(() => setErr("Veriler yüklenemedi."))
      .finally(() => setLoading(false));
  }, [proj?.id]);
  useEffect(() => { setSecili(new Set()); setAcik(null); yukle(); }, [yukle]);

  if (!proj) return <div className="p-8 text-beton-400">Proje seçilmedi.</div>;
  if (loading) return <div className="p-8 text-beton-400">Yükleniyor…</div>;

  const kayitGirebilir = can("ohs.perform_inspection");
  const gById = new Map(gereklilikler.map((g) => [g.id, g]));
  const girilebilir = gereklilikler.filter((g) => g.aktif && g.tur !== "kkd");
  const formG = gById.get(form.gereklilik_id);
  const sorunlu = (k: Kisi) => k.kalemler.some((x) => KOTU.includes(x.durum));
  const yaklasan = (k: Kisi) => k.kalemler.some((x) => x.durum === "yaklasiyor");

  const q = ara.toLocaleLowerCase("tr-TR");
  const liste = kisiler.filter((k) =>
    (!gorev || k.gorev === gorev) && (!firma || k.firma === firma) &&
    (!q || k.ad_soyad.toLocaleLowerCase("tr-TR").includes(q)) &&
    (goster === "tumu" || (goster === "sorunlu" ? sorunlu(k) : yaklasan(k))));
  const tumuSecili = liste.length > 0 && liste.every((k) => secili.has(k.id));

  async function kaydet(ids: string[]) {
    setErr(null); setBilgi(null);
    try {
      await api(`/projects/${proj!.id}/isg/kayit`, {
        method: "POST", projectId: proj!.id,
        body: { personel_ids: ids, ...form, sonuc: formG?.tur === "muayene" ? form.sonuc : "" },
      });
      setBilgi(`${ids.length} kişi için kaydedildi.`);
      setSecili(new Set());
      yukle();
    } catch (e) { setErr(hataMetni(e)); }
  }

  async function sil(kayitId: string) {
    if (!window.confirm("Bu kayıt silinsin mi?")) return;
    setErr(null); setBilgi(null);
    try {
      await api(`/projects/${proj!.id}/isg/kayit/${kayitId}`, { method: "DELETE", projectId: proj!.id });
      yukle();
    } catch (e) { setErr(hataMetni(e)); }
  }

  // Listedeki kişilerin eksikleri; her eksik bir satır (OSGB ile paylaşmak için).
  function excel() {
    const satirlar = liste.flatMap((k) =>
      k.kalemler.filter((x) => x.durum !== "tamam").map((x) => ({
        "Ad Soyad": k.ad_soyad, "Görev": k.gorev, "Firma": k.firma,
        "Gereklilik": gById.get(x.gereklilik_id)?.ad ?? "", "Durum": DURUM[x.durum].ad,
        "Son tarih": x.tarih ? trTarih(x.tarih) : "", "Geçerlilik bitişi": x.bitis ? trTarih(x.bitis) : "",
      })));
    const ws = XLSX.utils.json_to_sheet(satirlar);
    ws["!cols"] = [28, 18, 24, 40, 16, 14, 18].map((wch) => ({ wch }));
    const wb = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(wb, ws, "İSG Eksikleri");
    XLSX.writeFile(wb, `isg-eksikleri-${bugun()}.xlsx`);
  }

  const kayitFormu = (ids: string[], baslik: string) => (
    <div className="flex flex-wrap items-center gap-2">
      <span className="text-sm text-beton-300">{baslik}</span>
      <select className={inp} value={form.gereklilik_id} onChange={(e) => setForm({ ...form, gereklilik_id: e.target.value })}>
        <option value="">Belge / muayene seçin</option>
        {girilebilir.map((g) => <option key={g.id} value={g.id}>{g.ad}</option>)}
      </select>
      <label className="text-xs text-beton-400">Tarih <input type="date" max={bugun()} className={inp} value={form.tarih} onChange={(e) => setForm({ ...form, tarih: e.target.value })} /></label>
      <label className="text-xs text-beton-400">Bitiş (farklıysa) <input type="date" className={inp} value={form.bitis} onChange={(e) => setForm({ ...form, bitis: e.target.value })} /></label>
      {formG?.tur === "muayene" && (
        <select className={inp} value={form.sonuc} onChange={(e) => setForm({ ...form, sonuc: e.target.value })}>
          <option value="">Sonuç seçin</option>
          <option value="uygun">Uygun</option>
          <option value="uygun_degil">Uygun değil</option>
        </select>
      )}
      <button onClick={() => kaydet(ids)} disabled={!form.gereklilik_id || !form.tarih || (formG?.tur === "muayene" && !form.sonuc)}
        className="rounded-md bg-emniyet-500 px-4 py-1.5 text-sm font-medium text-white-solid disabled:opacity-50">Kaydet</button>
    </div>
  );

  const kart = (sayi: number, ad: string, cls: string) => (
    <div className="rounded-xl border border-beton-800 bg-beton-900 p-4 text-center">
      <div className={`text-2xl font-bold ${cls}`}>{sayi}</div>
      <div className="mt-0.5 text-xs text-beton-400">{ad}</div>
    </div>
  );

  return (
    <div className="mx-auto max-w-6xl space-y-5 p-6">
      <div>
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Personel İSG Eksikleri</h1>
        <p className="mt-1 text-sm text-beton-400">{proj.name} — göreve göre gerekli belge, muayene ve KKD. KKD durumu zimmet kayıtlarından gelir.</p>
      </div>

      <div className="flex gap-1 border-b border-beton-800">
        {([["personel", "Personel"], ["gereklilik", "Gereklilikler"]] as const).map(([k, ad]) => (
          <button key={k} onClick={() => setSekme(k)}
            className={`px-4 py-2 text-sm font-medium ${sekme === k ? "border-b-2 border-emniyet-500 text-beton-100" : "text-beton-400 hover:text-beton-100"}`}>{ad}</button>
        ))}
      </div>

      {err && <p className="text-sm text-red-400">{err}</p>}
      {bilgi && <p className="text-sm text-green-600">{bilgi}</p>}

      {sekme === "gereklilik" ? (
        <GereklilikListesi projectId={proj.id} liste={gereklilikler} personelGorevleri={kisiler.map((k) => k.gorev)}
          duzenleyebilir={can("ohs.manage_checklists")} onDone={yukle} />
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {kart(kisiler.length, "Aktif personel", "text-beton-100")}
            {kart(kisiler.filter((k) => !sorunlu(k)).length, "Eksiği yok", "text-green-600")}
            {kart(kisiler.filter(sorunlu).length, "Eksiği var", "text-red-500")}
            {kart(kisiler.filter(yaklasan).length, "30 gün içinde süresi dolan", "text-yellow-600")}
          </div>

          <div className="flex flex-wrap gap-2">
            <input className={inp + " w-48"} placeholder="Ad ara…" value={ara} onChange={(e) => setAra(e.target.value)} />
            <select className={inp} value={goster} onChange={(e) => setGoster(e.target.value as typeof goster)}>
              <option value="sorunlu">Eksiği olanlar</option>
              <option value="yaklasan">Süresi dolmak üzere</option>
              <option value="tumu">Tümü</option>
            </select>
            <select className={inp} value={gorev} onChange={(e) => setGorev(e.target.value)}>
              <option value="">Tüm Görevler</option>
              {[...new Set(kisiler.map((k) => k.gorev))].sort().map((g) => <option key={g}>{g}</option>)}
            </select>
            <select className={inp} value={firma} onChange={(e) => setFirma(e.target.value)}>
              <option value="">Tüm Firmalar</option>
              {[...new Set(kisiler.map((k) => k.firma).filter(Boolean))].sort().map((f) => <option key={f}>{f}</option>)}
            </select>
            <button onClick={excel} disabled={!liste.some((k) => k.kalemler.some((x) => x.durum !== "tamam"))}
              className="ml-auto rounded-lg border border-beton-800 px-3 py-1.5 text-sm text-beton-300 hover:text-beton-100 disabled:opacity-50">Excel'e aktar</button>
          </div>

          {kayitGirebilir && secili.size > 0 && (
            <div className="rounded-xl border border-emniyet-500 bg-beton-900 p-4">
              {kayitFormu([...secili], `Seçili ${secili.size} kişiye:`)}
            </div>
          )}

          {liste.length === 0 ? (
            <div className="rounded-xl border border-beton-800 bg-beton-900 p-12 text-center text-beton-400">
              {kisiler.length === 0 ? "Aktif personel kaydı yok. Personel listesi Personel Yönetimi sayfasından yüklenir." : "Bu süzgece uyan personel yok."}
            </div>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-beton-800 bg-beton-900">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-beton-800 text-left text-xs uppercase tracking-wide text-beton-400">
                    {kayitGirebilir && (
                      <th className="w-8 px-4 py-2.5">
                        <input type="checkbox" aria-label="Listedekilerin tümünü seç" checked={tumuSecili}
                          onChange={() => setSecili(tumuSecili ? new Set() : new Set(liste.map((k) => k.id)))} />
                      </th>
                    )}
                    {["Personel", "Görev", "Firma", "Durum"].map((b) => <th key={b} className="px-4 py-2.5 font-medium">{b}</th>)}
                  </tr>
                </thead>
                {liste.map((k) => {
                  const eksikler = k.kalemler.filter((x) => x.durum !== "tamam");
                  return (
                    <tbody key={k.id} className="border-b border-beton-800 last:border-0">
                      <tr className="cursor-pointer hover:bg-[var(--bg-hover)]" onClick={() => setAcik(acik === k.id ? null : k.id)}>
                        {kayitGirebilir && (
                          <td className="px-4 py-2.5" onClick={(e) => e.stopPropagation()}>
                            <input type="checkbox" aria-label={`${k.ad_soyad} seç`} checked={secili.has(k.id)}
                              onChange={() => setSecili((s) => { const n = new Set(s); if (!n.delete(k.id)) n.add(k.id); return n; })} />
                          </td>
                        )}
                        <td className="px-4 py-2.5 font-medium text-beton-100">
                          <button aria-expanded={acik === k.id} className="text-left hover:underline">{k.ad_soyad}</button>
                        </td>
                        <td className="px-4 py-2.5 text-beton-400">{k.gorev}</td>
                        <td className="px-4 py-2.5 text-beton-400">{k.firma || "—"}</td>
                        <td className="px-4 py-2.5">
                          <div className="flex flex-wrap gap-1">
                            {eksikler.length === 0
                              ? <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${DURUM.tamam.cls}`}>Tamam</span>
                              : eksikler.map((x) => (
                                <span key={x.gereklilik_id} title={DURUM[x.durum].ad} className={`rounded-full px-2 py-0.5 text-xs font-medium ${DURUM[x.durum].cls}`}>
                                  {gById.get(x.gereklilik_id)?.ad}: {DURUM[x.durum].ad.toLocaleLowerCase("tr-TR")}
                                </span>
                              ))}
                          </div>
                        </td>
                      </tr>
                      {acik === k.id && (
                        <tr>
                          <td colSpan={kayitGirebilir ? 5 : 4} className="space-y-3 bg-[var(--bg-hover)] px-4 py-3">
                            <table className="w-full text-xs">
                              <thead>
                                <tr className="text-left text-beton-400">
                                  {["Gereklilik", "Durum", "Tarih", "Geçerlilik bitişi", ""].map((b, i) => <th key={i} className="py-1 pr-3 font-medium">{b}</th>)}
                                </tr>
                              </thead>
                              <tbody>
                                {k.kalemler.map((x) => (
                                  <tr key={x.gereklilik_id}>
                                    <td className="py-1 pr-3 text-beton-100">{gById.get(x.gereklilik_id)?.ad}{gById.get(x.gereklilik_id)?.tur === "kkd" && <span className="text-beton-400"> (zimmet)</span>}</td>
                                    <td className="py-1 pr-3"><span className={`rounded-full px-2 py-0.5 font-medium ${DURUM[x.durum].cls}`}>{DURUM[x.durum].ad}</span></td>
                                    <td className="py-1 pr-3 tabular-nums text-beton-400">{trTarih(x.tarih)}</td>
                                    <td className="py-1 pr-3 tabular-nums text-beton-400">{trTarih(x.bitis)}</td>
                                    <td className="py-1 text-right">
                                      {kayitGirebilir && x.kayit_id && <button onClick={() => sil(x.kayit_id!)} className="text-red-400 hover:underline">Son kaydı sil</button>}
                                    </td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                            {kayitGirebilir && kayitFormu([k.id], "Yeni kayıt:")}
                          </td>
                        </tr>
                      )}
                    </tbody>
                  );
                })}
              </table>
            </div>
          )}
        </>
      )}
    </div>
  );
}
