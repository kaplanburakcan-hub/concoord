import { useRef, useState } from "react";
import * as XLSX from "xlsx";
import { api, RequestError } from "../../api/client";

// Personel listesi: Excel şablonu indirme ve önizlemeli toplu yükleme.

const BASLIKLAR = ["Ad Soyad", "T.C. Kimlik No", "Firma", "Görev", "SGK Giriş Tarihi", "SGK Çıkış Tarihi", "Telefon"];

type Satir = {
  satir: number; ad_soyad: string; tc_kimlik_no: string; firma: string; gorev: string;
  sgk_giris_tarihi: string; sgk_cikis_tarihi: string; telefon: string;
};
type Sonuc = {
  results: { satir: number; ad_soyad: string; durum: "yeni" | "guncellenecek" | "hata"; hata?: string }[];
  yeni: number; guncellenecek: number; hatali: number;
};

// Başlıkları harf/noktalama farkı gözetmeden tanır.
const anahtar = (s: unknown) =>
  String(s ?? "").toLocaleLowerCase("tr-TR").replace(/ı/g, "i").replace(/ş/g, "s").replace(/ç/g, "c")
    .replace(/ğ/g, "g").replace(/ü/g, "u").replace(/ö/g, "o").replace(/[^a-z]/g, "");

const ALAN: [keyof Satir, string[]][] = [
  ["ad_soyad", ["adsoyad", "adisoyadi"]],
  ["tc_kimlik_no", ["tckimlikno", "tcno", "tckn", "tc", "kimlikno"]],
  ["firma", ["firma", "firmaadi", "taseron"]],
  ["gorev", ["gorev", "gorevi", "unvan", "meslek"]],
  ["sgk_giris_tarihi", ["sgkgiristarihi", "sgkgiris", "isegiristarihi", "isegiris"]],
  ["sgk_cikis_tarihi", ["sgkcikistarihi", "sgkcikis", "istencikistarihi", "istencikis"]],
  ["telefon", ["telefon", "telefonno", "ceptelefonu", "gsm"]],
];

// Excel tarih hücresi sayı olarak gelir; metinler olduğu gibi sunucuya gider.
function hucre(v: unknown, tarih: boolean): string {
  if (tarih && typeof v === "number") {
    const d = XLSX.SSF.parse_date_code(v);
    return d ? `${d.y}-${String(d.m).padStart(2, "0")}-${String(d.d).padStart(2, "0")}` : String(v);
  }
  return String(v ?? "").trim();
}

export function satirlariOku(buf: ArrayBuffer): Satir[] {
  const wb = XLSX.read(buf);
  const veri = XLSX.utils.sheet_to_json<unknown[]>(wb.Sheets[wb.SheetNames[0]], { header: 1, raw: true, defval: "" });
  const bas = veri.findIndex((r) => r.some((c) => ALAN[0][1].includes(anahtar(c))));
  if (bas < 0) throw new Error("'Ad Soyad' başlığı bulunamadı. Şablonu kullanın.");
  const sutun = new Map<keyof Satir, number>();
  veri[bas].forEach((c, i) => {
    const a = ALAN.find(([, adlar]) => adlar.includes(anahtar(c)));
    if (a && !sutun.has(a[0])) sutun.set(a[0], i);
  });
  if (!sutun.has("tc_kimlik_no")) throw new Error("'T.C. Kimlik No' sütunu bulunamadı.");
  return veri.slice(bas + 1).flatMap((r, i) => {
    const al = (k: keyof Satir) => hucre(sutun.has(k) ? r[sutun.get(k)!] : "", k.endsWith("tarihi"));
    const s: Satir = {
      satir: bas + i + 2, ad_soyad: al("ad_soyad"), tc_kimlik_no: al("tc_kimlik_no"), firma: al("firma"),
      gorev: al("gorev"), sgk_giris_tarihi: al("sgk_giris_tarihi"), sgk_cikis_tarihi: al("sgk_cikis_tarihi"),
      telefon: al("telefon"),
    };
    return s.ad_soyad || s.tc_kimlik_no ? [s] : [];
  });
}

export default function PersonelYukle({ projectId, onDone }: { projectId: string; onDone: () => void }) {
  const ref = useRef<HTMLInputElement>(null);
  const [satirlar, setSatirlar] = useState<Satir[]>([]);
  const [onizleme, setOnizleme] = useState<Sonuc | null>(null);
  const [busy, setBusy] = useState(false);
  const [mesaj, setMesaj] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  async function sablon() {
    let firmalar: string[] = [];
    try {
      const r = await api<{ subcontractors: { company_name: string }[] }>(`/projects/${projectId}/subcontractors`, { projectId });
      firmalar = (r.subcontractors ?? []).map((s) => s.company_name);
    } catch { /* taşeron listesi yetkisi olmayabilir; şablon yine iner */ }
    const wb = XLSX.utils.book_new();
    const ws = XLSX.utils.aoa_to_sheet([BASLIKLAR]);
    ws["!cols"] = [28, 18, 28, 18, 18, 18, 18].map((wch) => ({ wch }));
    XLSX.utils.book_append_sheet(wb, ws, "Personel");
    XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet([["Firma sütununa yazılabilecekler"], ["Ana Yüklenici"], ...firmalar.map((f) => [f])]), "Firmalar");
    XLSX.writeFile(wb, "personel-listesi-sablonu.xlsx");
  }

  const gonder = (rows: Satir[], dry_run: boolean) =>
    api<Sonuc>(`/projects/${projectId}/personnel/import`, { method: "POST", projectId, body: { rows, dry_run } });

  const hata = (e: unknown) => setErr(e instanceof RequestError || e instanceof Error ? e.message : "Yüklenemedi.");

  async function sec(file: File | undefined) {
    if (!file) return;
    setErr(null); setMesaj(null); setOnizleme(null); setBusy(true);
    try {
      const rows = satirlariOku(await file.arrayBuffer());
      if (rows.length === 0) throw new Error("Dosyada personel satırı yok.");
      setSatirlar(rows);
      setOnizleme(await gonder(rows, true));
    } catch (e) { hata(e); }
    finally {
      setBusy(false);
      if (ref.current) ref.current.value = "";
    }
  }

  async function onayla() {
    setBusy(true); setErr(null);
    try {
      const r = await gonder(satirlar, false);
      setOnizleme(null);
      setMesaj(`${r.yeni} yeni kayıt eklendi, ${r.guncellenecek} kayıt güncellendi${r.hatali ? `, ${r.hatali} hatalı satır atlandı` : ""}.`);
      onDone();
    } catch (e) { hata(e); }
    finally { setBusy(false); }
  }

  const btn = "rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-200 hover:border-emniyet-500 disabled:opacity-50";

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <button className={btn} onClick={sablon}>Şablon indir (.xlsx)</button>
        <button onClick={() => ref.current?.click()} disabled={busy}
          className="rounded-md bg-emniyet-500 px-3 py-1.5 text-sm font-medium text-white-solid hover:brightness-110 disabled:opacity-50">
          {busy ? "İşleniyor…" : "Listeyi yükle"}
        </button>
        <input ref={ref} type="file" accept=".xlsx,.xls,.csv" className="hidden" onChange={(e) => sec(e.target.files?.[0])} />
        {mesaj && <span className="text-sm text-green-500">{mesaj}</span>}
      </div>
      {err && <p className="text-sm text-red-400">{err}</p>}
      {onizleme && (
        <div className="rounded-xl border border-beton-800 bg-beton-900 p-4 space-y-3">
          <p className="text-sm text-beton-100">
            <b>{onizleme.yeni}</b> yeni, <b>{onizleme.guncellenecek}</b> güncellenecek, <b className={onizleme.hatali ? "text-red-400" : ""}>{onizleme.hatali}</b> hatalı satır.
            {onizleme.hatali > 0 && " Hatalı satırlar yüklenmez."}
          </p>
          {onizleme.hatali > 0 && (
            <ul className="max-h-48 overflow-auto text-xs text-beton-300 space-y-1">
              {onizleme.results.filter((r) => r.durum === "hata").map((r) => (
                <li key={r.satir}>Satır {r.satir}{r.ad_soyad ? ` (${r.ad_soyad})` : ""}: {r.hata}</li>
              ))}
            </ul>
          )}
          <div className="flex justify-end gap-2">
            <button className={btn} onClick={() => setOnizleme(null)}>Vazgeç</button>
            <button onClick={onayla} disabled={busy || onizleme.yeni + onizleme.guncellenecek === 0}
              className="rounded-md bg-emniyet-500 px-4 py-1.5 text-sm font-medium text-white-solid disabled:opacity-50">
              Onayla ve kaydet
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
