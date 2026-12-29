import { useRef, useState } from "react";
import { api } from "../../api/client";

// Doldurulmuş norm listesini Excel'den yükler. İlk sayfada "Poz No",
// "İmalat açıklaması", "Birim", "Adam-saat / birim" (ve isteğe bağlı
// "Norm kategorisi") başlıkları aranır; adam-saati boş satırlar atlanır.

type Norm = { kategori: string; imalat_aciklamasi: string; birim: string; ortalama_adam_saat: number; poz_no: string };

const sayi = (v: unknown) => {
  if (typeof v === "number") return v;
  const s = String(v).trim();
  return Number(s.includes(",") ? s.replace(/\./g, "").replace(",", ".") : s);
};

async function oku(file: File): Promise<{ items: Norm[]; bos: number }> {
  const XLSX = await import("xlsx");
  const wb = XLSX.read(await file.arrayBuffer(), { type: "array" });
  const rows = XLSX.utils.sheet_to_json<Record<string, unknown>>(wb.Sheets[wb.SheetNames[0]], { defval: "" });
  if (rows.length === 0 || !("İmalat açıklaması" in rows[0]) || !("Adam-saat / birim" in rows[0]) || !("Birim" in rows[0])) {
    throw new Error('İlk sayfada "İmalat açıklaması", "Birim" ve "Adam-saat / birim" sütunları olmalı.');
  }
  const items: Norm[] = [];
  let bos = 0;
  rows.forEach((r, i) => {
    if (String(r["Adam-saat / birim"]).trim() === "") { bos++; return; }
    const v = sayi(r["Adam-saat / birim"]);
    if (!(v > 0)) throw new Error(`${i + 2}. satır: adam-saat sıfırdan büyük bir sayı olmalı.`);
    items.push({
      kategori: String(r["Norm kategorisi"] ?? ""),
      imalat_aciklamasi: String(r["İmalat açıklaması"]),
      birim: String(r["Birim"]),
      ortalama_adam_saat: v,
      poz_no: String(r["Poz No"] ?? ""),
    });
  });
  return { items, bos };
}

export default function NormExcelYukle({ onYuklendi }: { onYuklendi: () => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [durum, setDurum] = useState<{ hata: boolean; metin: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function yukle(file: File) {
    setBusy(true);
    setDurum(null);
    try {
      const { items, bos } = await oku(file);
      if (items.length === 0) throw new Error("Adam-saat girilmiş satır yok.");
      const r = await api<{ added: number; updated: number }>("/manhour/norms/bulk", { method: "POST", body: { items } });
      setDurum({ hata: false, metin: `${r.added} norm eklendi, ${r.updated} güncellendi, ${bos} boş satır atlandı.` });
      onYuklendi();
    } catch (e: any) {
      const d = e?.api?.details ? Object.values(e.api.details).join(", ") : "";
      setDurum({ hata: true, metin: d || e?.api?.message || e?.message || "Dosya yüklenemedi." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {durum && <span className={"text-xs " + (durum.hata ? "text-red-400" : "text-green-600")}>{durum.metin}</span>}
      <input
        ref={input} type="file" accept=".xlsx,.xls" className="hidden" data-testid="norm-excel"
        onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) yukle(f); }}
      />
      <button
        type="button" disabled={busy} onClick={() => input.current?.click()}
        className="ml-auto rounded-md border border-beton-700 text-beton-200 hover:bg-beton-800 disabled:opacity-60 px-3 py-1.5 text-xs font-semibold"
      >
        {busy ? "Yükleniyor…" : "Excel'den norm yükle"}
      </button>
    </>
  );
}
