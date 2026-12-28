import { useState, type ReactNode } from "react";
import { RequestError } from "../../api/client";
import { odemeEtiketi, tahsilEdildi } from "./tahsilDurumu";

// İdareden alınan avanslar: giriş formu, liste ve hakedişteki mahsup hesabı.

export type Avans = {
  id: string;
  avans_no: number;
  aciklama: string;
  avans_tarihi?: string | null;
  tutar: number;
  kdv_pct: number;
  stopaj_pct: number;
  net_tutar: number;
  kesinti_sekli: "oran" | "taksit" | "sabit" | "tek" | "diger";
  kesinti_orani: number;
  taksit_sayisi: number;
  taksit_tutari: number;
  kesinti_aciklamasi: string;
  fatura_no: string;
  gelen_odeme_tarihi?: string | null;
  row_version: number;
};

export type KalanAvans = Avans & { kalan: number };

const inp =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-2 text-sm text-beton-100 " +
  "outline-none focus:border-emniyet-500";

const fmt = (n: number) => (n || 0).toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const parse = (s: string) => parseFloat(s.replace(/\./g, "").replace(",", ".")) || 0;
const yuzde = (s: string) => Number(s.replace(",", ".")) || 0;
const metin = (n: number) => (n ? String(n).replace(".", ",") : "");
const round2 = (v: number) => Math.round(v * 100) / 100;

// Hakedişlerde kesilen toplam avans, avanslara veriliş sırasıyla (avans no) dağıtılır.
export function kalanAvanslar(
  avanslar: Avans[],
  hakedisler: { id: string; kesintiler: { kod?: string; tutar: number }[] }[],
  haricId?: string,
): KalanAvans[] {
  let kesilen = hakedisler
    .filter((h) => h.id !== haricId)
    .flatMap((h) => h.kesintiler)
    .filter((k) => k.kod === "AVANS")
    .reduce((s, k) => s + (k.tutar || 0), 0);
  return [...avanslar]
    .sort((a, b) => a.avans_no - b.avans_no)
    .map((a) => {
      const pay = Math.min(a.tutar, Math.max(0, kesilen));
      kesilen -= pay;
      return { ...a, kalan: round2(a.tutar - pay) };
    });
}

// Bu hakedişte (KDV dahil tahakkuk tutarı g) kesinti şekillerine göre mahsup
// edilecek avans. Hiçbir avanstan kalanından fazlası kesilmez.
export function mahsupOnerisi(avanslar: KalanAvans[], g: number): number {
  let toplam = 0;
  for (const a of avanslar) {
    if (a.kalan <= 0 || g <= 0) continue;
    let pay = 0;
    if (a.kesinti_sekli === "oran") pay = (g * a.kesinti_orani) / 100;
    else if (a.kesinti_sekli === "taksit") pay = a.taksit_sayisi > 0 ? a.tutar / a.taksit_sayisi : 0;
    else if (a.kesinti_sekli === "sabit") pay = a.taksit_tutari;
    else if (a.kesinti_sekli === "tek") pay = g;
    pay = Math.min(round2(pay), a.kalan, round2(g - toplam));
    if (pay > 0 && a.kalan - pay < 1) pay = a.kalan; // kuruş artığı son kesintide kapanır
    toplam = round2(toplam + Math.max(0, pay));
  }
  return toplam;
}

export function kesintiMetni(a: Avans): string {
  switch (a.kesinti_sekli) {
    case "oran": return `Her hakedişin KDV dahil tahakkukundan %${metin(a.kesinti_orani)}`;
    case "taksit": return `${a.taksit_sayisi} eşit taksit (${fmt(a.tutar / a.taksit_sayisi)} TL)`;
    case "sabit": return `Her hakedişte ${fmt(a.taksit_tutari)} TL`;
    case "tek": return "İlk hakedişten tamamı";
    default: return a.kesinti_aciklamasi ? `Diğer: ${a.kesinti_aciklamasi}` : "Diğer (elle girilir)";
  }
}

export type AvansBody = Omit<Avans, "id" | "net_tutar" | "avans_tarihi" | "gelen_odeme_tarihi"> & {
  avans_tarihi: string;
  gelen_odeme_tarihi: string;
};

export function AvansForm({
  avans, yeniNo, maxTarih, onSave, onCancel, children,
}: {
  avans: Avans | null;
  yeniNo: number;
  maxTarih?: string;
  onSave: (b: AvansBody) => Promise<void>;
  onCancel: () => void;
  children?: ReactNode;
}) {
  const [f, setF] = useState({
    avans_no: String(avans?.avans_no ?? yeniNo),
    aciklama: avans?.aciklama ?? "",
    avans_tarihi: avans?.avans_tarihi ?? "",
    tutar: avans ? fmt(avans.tutar) : "",
    kdv_pct: metin(avans?.kdv_pct ?? 0),
    stopaj_pct: metin(avans?.stopaj_pct ?? 0),
    kesinti_sekli: (avans?.kesinti_sekli ?? "oran") as Avans["kesinti_sekli"],
    kesinti_orani: metin(avans?.kesinti_orani ?? 0),
    taksit_sayisi: metin(avans?.taksit_sayisi ?? 0),
    taksit_tutari: avans?.taksit_tutari ? fmt(avans.taksit_tutari) : "",
    kesinti_aciklamasi: avans?.kesinti_aciklamasi ?? "",
    fatura_no: avans?.fatura_no ?? "",
    gelen_odeme_tarihi: avans?.gelen_odeme_tarihi ?? "",
  });
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const set = (k: keyof typeof f, v: string) => setF((p) => ({ ...p, [k]: v }));

  const tutar = parse(f.tutar);
  const kdv = round2((tutar * yuzde(f.kdv_pct)) / 100);
  const stopaj = round2((tutar * yuzde(f.stopaj_pct)) / 100);

  async function submit() {
    setSaving(true);
    setErr(null);
    try {
      await onSave({
        avans_no: Number(f.avans_no),
        aciklama: f.aciklama.trim(),
        avans_tarihi: f.avans_tarihi,
        tutar,
        kdv_pct: yuzde(f.kdv_pct),
        stopaj_pct: yuzde(f.stopaj_pct),
        kesinti_sekli: f.kesinti_sekli,
        kesinti_orani: yuzde(f.kesinti_orani),
        taksit_sayisi: Math.round(yuzde(f.taksit_sayisi)),
        taksit_tutari: parse(f.taksit_tutari),
        kesinti_aciklamasi: f.kesinti_aciklamasi,
        fatura_no: f.fatura_no,
        gelen_odeme_tarihi: f.gelen_odeme_tarihi,
        row_version: avans?.row_version ?? 0,
      });
    } catch (e) {
      if (e instanceof RequestError) {
        const d = e.api?.details ? Object.values(e.api.details).join(", ") : "";
        setErr(d || e.message);
      } else setErr("Kaydedilemedi.");
    } finally {
      setSaving(false);
    }
  }

  const alan = (etiket: string, k: keyof typeof f, ek?: { type?: string; placeholder?: string; max?: string; decimal?: boolean; disabled?: boolean; para?: boolean }) => (
    <label className="block">
      <span className="block text-xs text-beton-500 mb-1">{etiket}</span>
      <input className={`${inp} disabled:opacity-50`} type={ek?.type ?? "text"} max={ek?.max} disabled={ek?.disabled}
        inputMode={ek?.decimal ? "decimal" : undefined} placeholder={ek?.placeholder} value={f[k]}
        onChange={(e) => set(k, e.target.value)}
        onBlur={ek?.para ? (e) => set(k, parse(e.target.value) ? fmt(parse(e.target.value)) : "") : undefined} />
    </label>
  );

  return (
    <div className="space-y-3">
      <div className="rounded-lg border border-beton-800 bg-beton-900 p-4 space-y-3">
        <h2 className="font-semibold text-sm text-beton-100">{avans ? "Avans Kaydı" : "Yeni Avans Girişi"}</h2>
        <div className="grid sm:grid-cols-3 gap-3">
          {alan("Avans No", "avans_no", { disabled: !!avans })}
          {alan("Avans Tarihi", "avans_tarihi", { type: "date", max: maxTarih })}
          {alan("Açıklama", "aciklama", { placeholder: "ör. İş avansı" })}
          {alan("Avans Tutarı (TL)", "tutar", { decimal: true, para: true, placeholder: "0,00" })}
          {alan("KDV % (isteğe bağlı)", "kdv_pct", { decimal: true, placeholder: "0" })}
          {alan("Stopaj % (isteğe bağlı)", "stopaj_pct", { decimal: true, placeholder: "0" })}
        </div>
        <div className="rounded-lg border border-emniyet-500/40 bg-emniyet-500/10 px-4 py-2.5 flex items-center justify-between gap-3 flex-wrap">
          <span className="text-sm text-beton-200">
            Tahsil edilecek net tutar{kdv || stopaj ? ` (${fmt(tutar)} + KDV ${fmt(kdv)} − stopaj ${fmt(stopaj)})` : ""}
          </span>
          <span className="text-lg font-bold text-emniyet-500 font-mono">{fmt(tutar + kdv - stopaj)} TL</span>
        </div>
        <div className="grid sm:grid-cols-2 gap-3">
          <label className="block">
            <span className="block text-xs text-beton-500 mb-1">Kesinti (mahsup) şekli</span>
            <select className={inp} value={f.kesinti_sekli} onChange={(e) => set("kesinti_sekli", e.target.value)}>
              <option value="oran">Her hakedişten yüzde oranında</option>
              <option value="taksit">Eşit taksitlerle</option>
              <option value="sabit">Her hakedişten sabit tutar</option>
              <option value="tek">İlk hakedişten tamamı</option>
              <option value="diger">Diğer (hakedişte elle girilir)</option>
            </select>
          </label>
          {f.kesinti_sekli === "oran" && alan("KDV dahil tahakkuk tutarının yüzdesi (%)", "kesinti_orani", { decimal: true, placeholder: "ör. 20" })}
          {f.kesinti_sekli === "taksit" && alan("Taksit (hakediş) sayısı", "taksit_sayisi", { decimal: true, placeholder: "ör. 10" })}
          {f.kesinti_sekli === "sabit" && alan("Her hakedişte kesilecek tutar (TL)", "taksit_tutari", { decimal: true, para: true })}
          {f.kesinti_sekli === "diger" && alan("Kesinti koşulu (not)", "kesinti_aciklamasi", { placeholder: "isteğe bağlı" })}
          {alan("Fatura No", "fatura_no", { placeholder: "opsiyonel" })}
          {alan("Gelen Ödeme Tarihi", "gelen_odeme_tarihi", { type: "date" })}
        </div>
        <p className="text-[11px] text-beton-500">Gelen ödeme tarihi girilince avans nakit akışına giriş olarak yazılır.</p>
        {err && <p className="text-xs text-red-400">{err}</p>}
        <div className="flex justify-end gap-2">
          <button onClick={onCancel} className="rounded-md border border-beton-700 px-4 py-2 text-sm text-beton-300 hover:border-beton-500">İptal</button>
          <button onClick={submit} disabled={saving || tutar <= 0}
            className="rounded-md bg-emniyet-500 px-5 py-2 text-sm font-medium text-white-solid hover:brightness-110 disabled:opacity-50">
            {saving ? "Kaydediliyor…" : "Avansı Kaydet"}
          </button>
        </div>
      </div>
      {children}
    </div>
  );
}

export function AvansListesi({
  avanslar, onAc, onSil,
}: { avanslar: KalanAvans[]; onAc: (a: Avans) => void; onSil: (a: Avans) => void }) {
  if (avanslar.length === 0) return null;
  return (
    <div className="space-y-2">
      <h2 className="text-xs font-bold uppercase tracking-wider text-beton-400">Avanslar</h2>
      {avanslar.map((a) => (
        <div key={a.id} onClick={() => onAc(a)}
          className="rounded-lg border border-beton-800 bg-beton-900 hover:border-beton-600 p-4 cursor-pointer transition">
          <div className="flex items-center justify-between gap-2 flex-wrap">
            <span className="font-medium text-beton-100 text-sm">
              Avans No {a.avans_no}{a.avans_tarihi ? ` — ${a.avans_tarihi}` : ""} · {a.aciklama}
            </span>
            <span className="flex items-center gap-2">
              <span className={`text-xs rounded-full px-2 py-0.5 border ${tahsilEdildi(a)
                ? "bg-green-500/20 text-green-300 border-green-500/40"
                : "bg-amber-500/15 text-amber-400 border-amber-500/40"}`}>
                {odemeEtiketi(a)}
              </span>
              <button onClick={(e) => { e.stopPropagation(); onSil(a); }} className="text-xs text-red-400 hover:text-red-300">Sil</button>
            </span>
          </div>
          <div className="mt-1 text-xs text-beton-400 flex flex-wrap gap-x-4">
            <span className="text-beton-200 font-semibold">{fmt(a.tutar)} TL avans</span>
            <span>Kalan mahsup: {fmt(a.kalan)} TL</span>
            <span>{kesintiMetni(a)}</span>
          </div>
        </div>
      ))}
    </div>
  );
}
