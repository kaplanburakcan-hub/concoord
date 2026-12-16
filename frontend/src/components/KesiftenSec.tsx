import { useEffect, useMemo, useState } from "react";
import { api } from "../api/client";
import { amountToInput, lineTotal, sumMoney, trToNumber } from "../lib/money";
import MoneyInput from "./MoneyInput";

// "Keşiften seç": keşif kalemleri tıklanarak taşeronun birim fiyat cetveline
// alınır. Miktar/birim fiyat keşiften dolar, seçili satırda değiştirilebilir.

const DISIPLINLER = ["Mimari", "Betonarme", "Cephe", "Çatı", "Mekanik", "Elektrik", "Peyzaj", "Diğer"];
const grup = (k: string) => (DISIPLINLER.includes(k) ? k : "Diğer");

type KesifKalemi = {
  id: string; kategori: string; poz_no: string; tanim: string; birim: string;
  miktar: number; birim_fiyat: number; para_birimi: string; aciklama: string;
  work_item_id?: string | null; subcontractor_adi?: string | null;
};

export type Secim = { kalem: KesifKalemi; miktar: string; fiyat: string };

const tutar = (s: Secim) => lineTotal(trToNumber(s.miktar), trToNumber(s.fiyat));
const para = (n: number) => n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function secimToplamlari(secim: Secim[]): [string, number][] {
  const m = new Map<string, number[]>();
  for (const s of secim) {
    const pb = s.kalem.para_birimi || "TRY";
    m.set(pb, [...(m.get(pb) ?? []), tutar(s)]);
  }
  return Array.from(m, ([pb, v]) => [pb, sumMoney(v)]);
}

function toplamMetni(secim: Secim[]) {
  return secimToplamlari(secim).map(([pb, n]) => `${para(n)} ${pb}`).join(" + ");
}

export async function kesiftenAta(projectId: string, subId: string, contractId: string | null, secim: Secim[]) {
  const r = await api<{ added: number; relinked: number; skipped: number }>(
    `/projects/${projectId}/survey-items/assign-bulk`,
    {
      method: "POST", projectId,
      body: {
        subcontractor_id: subId,
        contract_id: contractId,
        items: secim.map((s) => ({
          id: s.kalem.id,
          // Yalnızca değiştirilen değer gönderilir; diğerleri keşiften alınır.
          ...(s.miktar !== amountToInput(s.kalem.miktar) && { miktar: trToNumber(s.miktar) }),
          // Taşeron fiyatı her zaman gönderilir; boşsa 0 (keşif fiyatı sızmaz).
          birim_fiyat: s.fiyat.trim() === "" ? 0 : trToNumber(s.fiyat),
        })),
      },
    }
  );
  return [
    `${r.added} kalem keşiften cetvele eklendi.`,
    r.relinked ? `${r.relinked} kalem cetvelde zaten vardı, yeniden bağlandı (mevcut miktar/fiyat korundu).` : "",
    r.skipped ? `${r.skipped} kalem daha önce atandığı için atlandı.` : "",
  ].filter(Boolean).join(" ");
}

export default function KesiftenSecModal({
  projectId, canFin, onClose, onConfirm,
}: {
  projectId: string;
  canFin: boolean;
  onClose: () => void;
  onConfirm: (secim: Secim[]) => Promise<void>;
}) {
  const [kalemler, setKalemler] = useState<KesifKalemi[] | null>(null);
  const [secim, setSecim] = useState<Map<string, Secim>>(new Map());
  const [ara, setAra] = useState("");
  const [acik, setAcik] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api<{ items: KesifKalemi[] }>(`/projects/${projectId}/survey-items`, { projectId })
      .then((r) => setKalemler(r.items ?? []))
      .catch(() => { setKalemler([]); setErr("Keşif kalemleri yüklenemedi."); });
  }, [projectId]);

  const q = ara.trim().toLocaleLowerCase("tr");
  const gruplar = useMemo(() => {
    const uyan = (kalemler ?? []).filter((k) =>
      !q || `${k.poz_no} ${k.tanim} ${k.aciklama}`.toLocaleLowerCase("tr").includes(q));
    return DISIPLINLER
      .map((ad) => ({ ad, kalemler: uyan.filter((k) => grup(k.kategori) === ad) }))
      .filter((g) => g.kalemler.length);
  }, [kalemler, q]);

  // Taşeron birim fiyatı keşifte (işveren fiyatı) OTOMATİK DOLMAZ: fiyat yetkisi
  // olan kullanıcı kendi taşeron fiyatını yazar. Fiyat yetkisi yoksa keşif
  // fiyatı korunur (kayıt sırasında değer değişmesin diye).
  const yeni = (k: KesifKalemi): Secim => ({
    kalem: k,
    miktar: amountToInput(k.miktar),
    fiyat: canFin ? "" : amountToInput(k.birim_fiyat),
  });

  function degistir(liste: KesifKalemi[], sec: boolean) {
    setSecim((prev) => {
      const next = new Map(prev);
      for (const k of liste) {
        if (!sec) next.delete(k.id);
        else if (!k.work_item_id && !next.has(k.id)) next.set(k.id, yeni(k));
      }
      return next;
    });
  }

  function yaz(id: string, alan: "miktar" | "fiyat", v: string) {
    setSecim((prev) => new Map(prev).set(id, { ...prev.get(id)!, [alan]: v }));
  }

  const secilen = Array.from(secim.values());

  async function onayla() {
    const fiyatsiz = canFin ? secilen.filter((s) => s.fiyat.trim() === "").length : 0;
    if (fiyatsiz > 0 && !window.confirm(
      `${fiyatsiz} kalemin taşeron birim fiyatı boş. Bu kalemler 0 fiyatla cetvele eklenecek; fiyatı sonradan cetvelden girebilirsiniz. Devam edilsin mi?`)) return;
    setBusy(true);
    setErr(null);
    try {
      await onConfirm(secilen);
    } catch (e: any) {
      setErr(e?.api?.message || "Kalemler eklenemedi.");
      setBusy(false);
    }
  }

  const girdi = "w-28 rounded bg-beton-950 border border-beton-700 px-2 py-1 text-sm text-beton-100 text-right outline-none focus:border-emniyet-500";

  return (
    <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-2 sm:p-4">
      <div role="dialog" aria-label="Keşiften seç"
        className="flex max-h-full w-full max-w-4xl flex-col rounded-xl border border-beton-700 bg-beton-900">
        <div className="border-b border-beton-800 p-4">
          <h2 className="font-display text-lg font-bold text-beton-100">Keşiften Seç</h2>
          <p className="text-xs text-beton-500">
            Kaleme tıklayarak seçin. Seçtiğiniz satırda taşeronla anlaştığınız miktar ve birim fiyatı yazabilirsiniz.
          </p>
          <input autoFocus value={ara} onChange={(e) => setAra(e.target.value)}
            placeholder="Ara: poz no, tanım, blok adı…"
            className="mt-3 w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-2 text-sm text-beton-100 outline-none focus:border-emniyet-500" />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-3 space-y-2">
          {kalemler === null && <p className="text-sm text-beton-400">Yükleniyor…</p>}
          {kalemler !== null && !gruplar.length && (
            <p className="text-sm text-beton-400">
              {kalemler.length ? "Aramaya uyan kalem yok." : "Bu projede keşif kalemi yok. Önce Proje Keşfi sayfasından ekleyin."}
            </p>
          )}
          {gruplar.map((g) => {
            const bos = g.kalemler.filter((k) => !k.work_item_id);
            const n = bos.filter((k) => secim.has(k.id)).length;
            const gorunur = !!q || acik.has(g.ad);
            return (
              <div key={g.ad} className="rounded-lg border border-beton-800">
                <div className="flex items-center gap-3 bg-beton-950 px-3 py-2">
                  <input type="checkbox" aria-label={`${g.ad} tümünü seç`} className="accent-emniyet-500"
                    disabled={!bos.length}
                    checked={!!bos.length && n === bos.length}
                    ref={(el) => { if (el) el.indeterminate = n > 0 && n < bos.length; }}
                    onChange={(e) => degistir(bos, e.target.checked)} />
                  <button type="button" className="flex flex-1 items-center justify-between text-left"
                    onClick={() => setAcik((prev) => {
                      const next = new Set(prev);
                      if (!next.delete(g.ad)) next.add(g.ad);
                      return next;
                    })}>
                    <span className="text-sm font-semibold text-beton-100">{gorunur ? "▾" : "▸"} {g.ad}</span>
                    <span className="text-xs text-beton-500">
                      {n > 0 && <span className="text-emniyet-500">{n} seçili · </span>}
                      {g.kalemler.length} kalem
                    </span>
                  </button>
                </div>
                {gorunur && g.kalemler.map((k) => {
                  const s = secim.get(k.id);
                  const atanmis = !!k.work_item_id;
                  return (
                    <div key={k.id} data-testid="kesif-satir"
                      className={`border-t border-beton-800 px-3 py-2 ${s ? "bg-emniyet-500/10" : ""} ${atanmis ? "opacity-50" : "hover:bg-beton-950"}`}>
                      <label className={`flex items-start gap-3 ${atanmis ? "" : "cursor-pointer"}`}>
                        <input type="checkbox" className="mt-1 accent-emniyet-500"
                          disabled={atanmis} checked={!!s}
                          onChange={(e) => degistir([k], e.target.checked)} />
                        <span className="min-w-0 flex-1">
                          <span className="block text-sm text-beton-100">
                            {k.poz_no && <span className="mr-2 font-mono text-xs text-beton-400">{k.poz_no}</span>}
                            {k.tanim}
                          </span>
                          <span className="block text-xs text-beton-500">
                            {[k.aciklama, `${k.miktar.toLocaleString("tr-TR")} ${k.birim}`,
                              canFin ? `İşveren (keşif) fiyatı: ${para(k.birim_fiyat)} ${k.para_birimi || "TRY"}` : "",
                              atanmis ? `Atandı: ${k.subcontractor_adi ?? "taşeron"}` : ""].filter(Boolean).join(" · ")}
                          </span>
                        </span>
                      </label>
                      {s && (
                        <div className="mt-2 flex flex-wrap items-center gap-3 pl-7 text-xs text-beton-400">
                          <label className="flex items-center gap-1">Miktar
                            <MoneyInput className={girdi} value={s.miktar} onChange={(v) => yaz(k.id, "miktar", v)} />
                          </label>
                          {canFin && (
                            <>
                              <label className="flex items-center gap-1">Taşeron birim fiyatı
                                <MoneyInput className={girdi} value={s.fiyat} placeholder="Yazın"
                                  onChange={(v) => yaz(k.id, "fiyat", v)} />
                              </label>
                              {s.fiyat !== amountToInput(k.birim_fiyat) && (
                                <button type="button" onClick={() => yaz(k.id, "fiyat", amountToInput(k.birim_fiyat))}
                                  className="text-emniyet-500 hover:underline">Keşif fiyatını kullan</button>
                              )}
                              <span className="tabular-nums text-beton-200">= {para(tutar(s))} {k.para_birimi || "TRY"}</span>
                              {s.fiyat.trim() === "" && <span className="text-amber-400">Fiyat boş</span>}
                              {s.fiyat.trim() !== "" && trToNumber(s.fiyat) > k.birim_fiyat && (
                                <span className="text-amber-400">Keşif fiyatının üzerinde</span>
                              )}
                            </>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-beton-800 p-4">
          <p className="text-sm text-beton-200" data-testid="secim-ozeti">
            {secilen.length} kalem seçildi
            {canFin && secilen.length > 0 && <span className="tabular-nums"> · {toplamMetni(secilen)}</span>}
          </p>
          <div className="flex gap-2">
            <button type="button" onClick={onClose} disabled={busy}
              className="rounded-md border border-beton-700 text-beton-300 text-sm px-4 py-2">
              Vazgeç
            </button>
            <button type="button" onClick={onayla} disabled={busy || !secilen.length}
              className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid text-sm font-medium px-4 py-2">
              {busy ? "Ekleniyor…" : "Cetvele ekle"}
            </button>
          </div>
          {err && <p className="w-full text-sm text-red-400">{err}</p>}
        </div>
      </div>
    </div>
  );
}
