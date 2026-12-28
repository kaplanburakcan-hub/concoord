import { useEffect, useState } from "react";
import { api } from "../api/client";
import { trToNumber } from "../lib/money";
import MoneyInput from "./MoneyInput";

// Keşif kalemine atama: malzeme + işçilik tek anlaşmayla, ya da ayrı ayrı.
// Malzeme taşerondan, tedarikçiden ya da stoktan; işçilik taşerona ya da ekibe.

export type Atama = { component: "malzeme" | "iscilik"; source: string; name: string; unit_price?: number };

type Kalem = {
  id?: string; poz_no: string; tanim: string; birim: string;
  work_item_id?: string | null; assignments?: Atama[] | null;
};
type Kapsam = "birlikte" | "malzeme" | "iscilik";
type Firma = { id: string; company_name: string };

const KAYNAKLAR: Record<"malzeme" | "iscilik", [string, string][]> = {
  malzeme: [["tedarikci", "Tedarikçi"], ["taseron", "Taşeron"], ["stok", "Stoktan"]],
  iscilik: [["taseron", "Taşeron"], ["ekip", "Kendi ekibimiz"]],
};

const alan = "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-100";

export default function KesifAtaModal({ item, projectId, onClose, onAssigned }: {
  item: Kalem; projectId: string; onClose: () => void; onAssigned: () => void;
}) {
  const dolu = new Set((item.assignments ?? []).map((a) => a.component));
  const kapsamlar = ([
    ["birlikte", "Malzeme + İşçilik"], ["malzeme", "Yalnız malzeme"], ["iscilik", "Yalnız işçilik"],
  ] as [Kapsam, string][]).filter(([k]) => (k === "birlikte" ? dolu.size === 0 : !dolu.has(k)));

  const [kapsam, setKapsam] = useState<Kapsam>(kapsamlar[0][0]);
  const [kaynak, setKaynak] = useState("taseron");
  const [subs, setSubs] = useState<Firma[]>([]);
  const [tedarikciler, setTedarikciler] = useState<Firma[]>([]);
  const [stok, setStok] = useState<{ id: string; malzeme_adi: string; birim: string }[]>([]);
  const [ekipler, setEkipler] = useState<{ id: string; name: string }[]>([]);
  const [sozlesmeler, setSozlesmeler] = useState<{ id: string; contract_no: string }[]>([]);
  const [secim, setSecim] = useState("");
  const [sozlesme, setSozlesme] = useState("");
  const [yeniEkip, setYeniEkip] = useState("");
  const [fiyat, setFiyat] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    const al = <T,>(yol: string) => api<T>(`/projects/${projectId}/${yol}`, { projectId });
    al<{ subcontractors: Firma[] }>("subcontractors").then((r) => setSubs(r.subcontractors ?? [])).catch(() => {});
    al<{ tedarikciler: Firma[] }>("tedarikciler").then((r) => setTedarikciler(r.tedarikciler ?? [])).catch(() => {});
    al<{ items: { id: string; malzeme_adi: string; birim: string }[] }>("warehouse-items").then((r) => setStok(r.items ?? [])).catch(() => {});
    al<{ crews: { id: string; name: string }[] }>("crews").then((r) => setEkipler(r.crews ?? [])).catch(() => {});
  }, [projectId]);

  useEffect(() => {
    setSozlesmeler([]); setSozlesme("");
    if (kaynak !== "taseron" || !secim) return;
    api<{ contracts: { id: string; contract_no: string }[] }>(`/projects/${projectId}/contracts?subcontractor_id=${secim}`, { projectId })
      .then((r) => setSozlesmeler(r.contracts ?? [])).catch(() => {});
  }, [projectId, kaynak, secim]);

  function kapsamSec(k: Kapsam) {
    setKapsam(k); setSecim(""); setErr(null);
    setKaynak(k === "birlikte" ? "taseron" : KAYNAKLAR[k][0][0]);
  }

  async function ata() {
    setErr(null);
    if (kapsam === "birlikte" && !item.poz_no.trim()) {
      setErr("Atama yapabilmek için önce bu kalemde poz numarası girilmeli.");
      return;
    }
    setBusy(true);
    try {
      if (kapsam === "birlikte") {
        await api(`/projects/${projectId}/survey-items/${item.id}/assign-subcontractor`, {
          method: "POST", projectId, body: { subcontractor_id: secim, contract_id: sozlesme || null },
        });
      } else {
        await api(`/projects/${projectId}/survey-items/${item.id}/assignments`, {
          method: "POST", projectId,
          body: {
            component: kapsam, source: kaynak,
            subcontractor_id: kaynak === "taseron" ? secim : "",
            contract_id: sozlesme,
            tedarikci_id: kaynak === "tedarikci" ? secim : "",
            stock_item_id: kaynak === "stok" ? secim : "",
            crew_id: kaynak === "ekip" && secim !== "yeni" ? secim : "",
            crew_name: kaynak === "ekip" && secim === "yeni" ? yeniEkip : "",
            unit_price: fiyat.trim() === "" ? null : trToNumber(fiyat),
          },
        });
      }
      onAssigned();
    } catch (e: any) {
      const d = e?.api?.details;
      setErr((d && Object.values(d).join(" ")) || e?.api?.message || "Atanamadı.");
    } finally {
      setBusy(false);
    }
  }

  const liste: [string, string][] =
    kaynak === "taseron" ? subs.map((s) => [s.id, s.company_name])
      : kaynak === "tedarikci" ? tedarikciler.map((t) => [t.id, t.company_name])
        : kaynak === "stok" ? stok.map((s) => [s.id, `${s.malzeme_adi} (${s.birim})`])
          : [...ekipler.map((e) => [e.id, e.name] as [string, string]), ["yeni", "+ Yeni ekip tanımla"]];
  const listeAdi = { taseron: "Taşeron", tedarikci: "Tedarikçi", stok: "Stok kalemi (isteğe bağlı)", ekip: "Ekip" }[kaynak];
  const hazir = kaynak === "stok" || (kaynak === "ekip" && secim === "yeni" ? yeniEkip.trim() !== "" : secim !== "");

  return (
    <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={onClose}>
      <div className="w-full max-w-sm rounded-xl border border-beton-700 bg-beton-900 p-5 max-h-[90vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
        <h2 className="font-display text-lg font-bold text-beton-100">Atama</h2>
        <p className="text-xs text-beton-400 mt-1">{item.poz_no} — {item.tanim}</p>

        <div className="mt-3 flex flex-wrap gap-1">
          {kapsamlar.map(([k, ad]) => (
            <button key={k} onClick={() => kapsamSec(k)}
              className={`rounded-md px-2.5 py-1 text-xs font-semibold border ${
                kapsam === k ? "bg-emniyet-500 border-emniyet-500 text-white-solid" : "border-beton-700 text-beton-300"}`}>
              {ad}
            </button>
          ))}
        </div>

        {kapsam !== "birlikte" && (
          <>
            <label className="block mt-4 text-xs text-beton-400 mb-1">Kaynak</label>
            <select value={kaynak} onChange={(e) => { setKaynak(e.target.value); setSecim(""); }} className={alan}>
              {KAYNAKLAR[kapsam].map(([v, ad]) => <option key={v} value={v}>{ad}</option>)}
            </select>
          </>
        )}

        <label className="block mt-3 text-xs text-beton-400 mb-1">{listeAdi}</label>
        <select value={secim} onChange={(e) => setSecim(e.target.value)} className={alan}>
          <option value="">{kaynak === "stok" ? "Stok kalemi seçmeden" : "Seçin"}</option>
          {liste.map(([v, ad]) => <option key={v} value={v}>{ad}</option>)}
        </select>

        {kaynak === "ekip" && secim === "yeni" && (
          <input value={yeniEkip} onChange={(e) => setYeniEkip(e.target.value)} placeholder="Ekip adı (ör. Kalıp ekibi)"
            className={`${alan} mt-2`} />
        )}

        {sozlesmeler.length > 0 && (
          <>
            <label className="block mt-3 text-xs text-beton-400 mb-1">Sözleşme (isteğe bağlı)</label>
            <select value={sozlesme} onChange={(e) => setSozlesme(e.target.value)} className={alan}>
              <option value="">Seçin</option>
              {sozlesmeler.map((c) => <option key={c.id} value={c.id}>{c.contract_no}</option>)}
            </select>
          </>
        )}

        {kapsam !== "birlikte" && (
          <>
            <label className="block mt-3 text-xs text-beton-400 mb-1">
              {kaynak === "stok" ? "Stok maliyeti" : "Anlaşılan birim fiyat"} (/{item.birim})
              {kaynak === "ekip" ? " — isteğe bağlı" : ""}
            </label>
            <MoneyInput className={alan} value={fiyat} onChange={setFiyat} />
          </>
        )}
        {kaynak === "stok" && (
          <p className="mt-2 text-xs text-beton-500">Depo stok miktarı buradan düşülmez; çıkışı Depo ekranından girin.</p>
        )}

        {err && <p className="mt-2 text-sm text-red-400">{err}</p>}

        <div className="mt-5 flex justify-end gap-2">
          <button onClick={onClose} className="rounded-md border border-beton-700 text-beton-300 hover:bg-beton-800 px-3 py-1.5 text-sm transition">İptal</button>
          <button onClick={ata} disabled={busy || !hazir}
            className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-3 py-1.5 text-sm transition">
            {busy ? "Atanıyor…" : "Ata"}
          </button>
        </div>
      </div>
    </div>
  );
}
