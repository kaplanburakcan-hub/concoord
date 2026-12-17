import { useCallback, useEffect, useState } from "react";
import { api } from "../../api/client";

// Faz 11 — Sözleşme paneli.
//
// Backend'de sözleşme CRUD'u baştan beri vardı ama arayüzü yoktu: avans tutarı,
// teminat oranı, sözleşme süresi ve yıllara sari işareti yalnızca veritabanından
// girilebiliyordu. Oysa bu alanlar hakediş hesabını DOĞRUDAN belirler:
//   · advance_amount / advance_rate_pct → avans mahsubu
//   · retention_pct                     → teminat kesintisi
//   · is_multi_year + withholding_pct   → stopaj (GVK 42-44)
//   · start_date / end_date / revised_end_date → hakediş dönem kontrolleri
//
// Süre uzatımı verildiğinde revised_end_date doldurulur; dönem kontrolleri
// uzatılmış tarihi esas alır.

type Contract = {
  id: string;
  contract_no: string;
  type: string;
  amount: number;
  advance_amount?: number;
  retention_pct: number;
  advance_rate_pct: number;
  sign_date?: string | null;
  start_date?: string | null;
  end_date?: string | null;
  revised_end_date?: string | null;
  is_multi_year: boolean;
  withholding_pct: number;
  // Hakedişe esas vergi oranları (sözleşmeyle kilitlenir; hakedişler varsayılan alır)
  is_turu?: string;
  vat_pct?: number;
  vat_withholding_ratio?: number;
  default_payment_method?: string | null;
  row_version: number;
};

const IS_TURLERI: [string, string][] = [["yapim", "Yapım"], ["hizmet", "Hizmet"], ["kiralama", "Kiralama"], ["diger", "Diğer"]];
const TEVKIFAT_SECENEKLERI: [string, string][] = [
  ["0", "Tevkifat yok"], ["0.2", "2/10"], ["0.3", "3/10"], ["0.4", "4/10"],
  ["0.5", "5/10"], ["0.7", "7/10"], ["0.9", "9/10"], ["1", "Tam tevkifat"],
];

const KDV_ORANLARI = ["1", "10", "20"];

const PAYMENT_METHOD_LABEL: Record<string, string> = { nakit: "Nakit", havale: "Havale", cek: "Çek" };

const inputCls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-2.5 py-1.5 text-sm text-beton-100 outline-none focus:border-emniyet-500";
const labelCls = "block text-[11px] text-beton-400 mb-1";

// Tutarlar Türkçe biçimde yazılır: binlik nokta, ondalık virgül (1.234.567,89).
function tutarBicimle(ham: string): string {
  const temiz = ham.replace(/[^\d,]/g, "");
  const virgul = temiz.indexOf(",");
  const tam = (virgul >= 0 ? temiz.slice(0, virgul) : temiz).replace(/^0+(?=\d)/, "");
  const ondalik = virgul >= 0 ? temiz.slice(virgul + 1).replace(/,/g, "").slice(0, 2) : null;
  const gruplu = tam.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  return ondalik !== null ? `${gruplu},${ondalik}` : gruplu;
}
function tutarSayisi(bicim: string): number {
  return Number(bicim.replace(/\./g, "").replace(",", ".")) || 0;
}
function tutarYaz(n: number | null | undefined): string {
  if (!n) return "";
  return tutarBicimle(String(Math.round(n * 100) / 100).replace(".", ","));
}
function tutarGoster(n: number): string {
  return n.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

// Oranlar 0–100 arası, ondalık virgül.
function oranBicimle(ham: string): string {
  const temiz = ham.replace(/[^\d,]/g, "");
  const virgul = temiz.indexOf(",");
  const s = virgul >= 0 ? temiz.slice(0, virgul) + "," + temiz.slice(virgul + 1).replace(/,/g, "").slice(0, 2) : temiz;
  return Number(s.replace(",", ".")) > 100 ? "100" : s;
}
function oranSayisi(bicim: string): number {
  return Number(bicim.replace(",", ".")) || 0;
}
function oranYaz(n: number | null | undefined): string {
  if (n == null) return "";
  return String(Math.round(n * 100) / 100).replace(".", ",");
}

function TutarAlani({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <input
      className={inputCls}
      inputMode="decimal"
      value={value}
      onChange={(e) => onChange(tutarBicimle(e.target.value))}
    />
  );
}

function OranAlani({
  value,
  onChange,
  disabled,
  title,
}: {
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
  title?: string;
}) {
  return (
    <div className="relative">
      <input
        className={`${inputCls} pr-7 ${disabled ? "opacity-50 cursor-not-allowed" : ""}`}
        inputMode="decimal"
        value={value}
        disabled={disabled}
        title={title}
        onChange={(e) => onChange(oranBicimle(e.target.value))}
      />
      <span className="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-sm text-beton-400">
        %
      </span>
    </div>
  );
}

const empty = {
  contract_no: "",
  type: "Sub",
  amount: "",
  advance_oran: "",
  retention_pct: "5",
  advance_rate_pct: "",
  sign_date: "",
  start_date: "",
  end_date: "",
  revised_end_date: "",
  is_multi_year: false,
  withholding_pct: "5",
  is_turu: "yapim",
  vat_pct: "20",
  vat_withholding_ratio: "0",
  default_payment_method: "",
};

export default function ContractPanel({
  projectId,
  subId,
  canManage,
  canFin,
}: {
  projectId: string;
  subId: string;
  canManage: boolean;
  canFin: boolean;
}) {
  const [list, setList] = useState<Contract[]>([]);
  const [editing, setEditing] = useState<string | null>(null);
  const [f, setF] = useState({ ...empty });
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const avansSifir = oranSayisi(f.advance_oran) <= 0;

  const load = useCallback(async () => {
    try {
      const r = await api<{ contracts: Contract[] }>(
        `/projects/${projectId}/contracts?subcontractor_id=${subId}`,
        { projectId }
      );
      setList((r.contracts ?? []).filter((c) => true));
    } catch {
      setErr("Sözleşmeler yüklenemedi.");
    }
  }, [projectId, subId]);

  useEffect(() => {
    load();
    setEditing(null);
    setF({ ...empty });
  }, [load]);

  function startEdit(c: Contract) {
    setEditing(c.id);
    setF({
      contract_no: c.contract_no,
      type: c.type,
      amount: tutarYaz(c.amount),
      advance_oran: c.amount > 0 ? oranYaz(((c.advance_amount ?? 0) / c.amount) * 100) : "",
      retention_pct: oranYaz(c.retention_pct),
      advance_rate_pct: oranYaz(c.advance_rate_pct),
      sign_date: c.sign_date?.slice(0, 10) ?? "",
      start_date: c.start_date?.slice(0, 10) ?? "",
      end_date: c.end_date?.slice(0, 10) ?? "",
      revised_end_date: c.revised_end_date?.slice(0, 10) ?? "",
      is_multi_year: c.is_multi_year,
      withholding_pct: oranYaz(c.withholding_pct ?? 5),
      is_turu: c.is_turu ?? "yapim",
      vat_pct: oranYaz(c.vat_pct ?? 20),
      vat_withholding_ratio: c.vat_pct === 0 ? "0" : String(c.vat_withholding_ratio ?? 0),
      default_payment_method: c.default_payment_method ?? "",
    });
  }

  async function save() {
    setBusy(true);
    setErr(null);
    const bedel = tutarSayisi(f.amount);
    const avansOran = oranSayisi(f.advance_oran);
    const body: Record<string, unknown> = {
      subcontractor_id: subId,
      contract_no: f.contract_no.trim(),
      type: f.type,
      amount: bedel,
      advance_amount: Math.round(bedel * avansOran) / 100,
      retention_pct: oranSayisi(f.retention_pct),
      advance_rate_pct: avansOran > 0 ? oranSayisi(f.advance_rate_pct) : 0,
      sign_date: f.sign_date || null,
      start_date: f.start_date || null,
      end_date: f.end_date || null,
      revised_end_date: f.revised_end_date || null,
      is_multi_year: f.is_multi_year,
      withholding_pct: oranSayisi(f.withholding_pct),
      is_turu: f.is_turu,
      vat_pct: oranSayisi(f.vat_pct),
      vat_withholding_ratio: Number(f.vat_withholding_ratio) || 0,
      default_payment_method: f.default_payment_method || "",
    };
    try {
      if (editing) {
        const cur = list.find((c) => c.id === editing);
        body.row_version = cur?.row_version ?? 0;
        await api(`/projects/${projectId}/contracts/${editing}`, {
          method: "PATCH",
          body,
          projectId,
        });
      } else {
        await api(`/projects/${projectId}/contracts`, { method: "POST", body, projectId });
      }
      setEditing(null);
      setF({ ...empty });
      await load();
    } catch (e: any) {
      setErr(e?.message ?? "Sözleşme kaydedilemedi.");
    } finally {
      setBusy(false);
    }
  }

  const kdvIstisna = Number(f.vat_pct) === 0;
  // Eski kayıtlarda farklı bir oran varsa (ör. 18) düzenlerken sessizce değişmesin.
  const kdvSecenekleri = kdvIstisna || KDV_ORANLARI.includes(f.vat_pct) ? KDV_ORANLARI : [...KDV_ORANLARI, f.vat_pct];


  return (
    <div className="rounded-lg border border-beton-800 bg-beton-900 p-4">
      <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">
        Sözleşmeler
      </h2>
      <p className="text-xs text-beton-500 mt-1">
        Avans, teminat ve stopaj ayarları hakediş hesabını doğrudan belirler.
      </p>

      {list.length === 0 ? (
        <p className="mt-3 text-xs text-beton-500 italic">Bu taşeron için kayıtlı sözleşme yok.</p>
      ) : (
        <table className="mt-3 w-full text-sm">
          <thead className="text-beton-400 text-xs">
            <tr className="text-left">
              <th className="py-1 pr-2">Sözleşme No</th>
              {canFin && <th className="py-1 pr-2 text-right">Bedel</th>}
              <th className="py-1 pr-2 text-right">Avans %</th>
              <th className="py-1 pr-2 text-right">Teminat %</th>
              <th className="py-1 pr-2">Süre</th>
              <th className="py-1 pr-2">Stopaj</th>
              <th className="py-1 pr-2">KDV</th>
              <th className="py-1 pr-2">Ödeme</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {list.map((c) => {
              const bitis = c.revised_end_date ?? c.end_date;
              return (
                <tr key={c.id} className="border-t border-beton-800">
                  <td className="py-1.5 pr-2 text-beton-200">{c.contract_no}</td>
                  {canFin && (
                    <td className="py-1.5 pr-2 text-right tabular-nums">
                      {c.amount?.toLocaleString("tr-TR")}
                    </td>
                  )}
                  <td className="py-1.5 pr-2 text-right tabular-nums">{c.advance_rate_pct}</td>
                  <td className="py-1.5 pr-2 text-right tabular-nums">{c.retention_pct}</td>
                  <td className="py-1.5 pr-2 text-xs text-beton-400">
                    {c.start_date ? c.start_date.slice(0, 10) : "—"} /{" "}
                    {bitis ? bitis.slice(0, 10) : "—"}
                    {c.revised_end_date && (
                      <span className="ml-1 text-amber-400" title="Süre uzatımı uygulandı">
                        ↻
                      </span>
                    )}
                  </td>
                  <td className="py-1.5 pr-2 text-xs">
                    {c.is_multi_year ? (
                      <span className="text-emniyet-500">Yıllara sari · %{c.withholding_pct}</span>
                    ) : (
                      <span className="text-beton-500">Yok</span>
                    )}
                  </td>
                  <td className="py-1.5 pr-2 text-xs text-beton-400">
                    %{c.vat_pct ?? 20}
                    {(c.vat_withholding_ratio ?? 0) > 0 && (
                      <span className="ml-1 text-beton-500" title="KDV tevkifat oranı">
                        · {TEVKIFAT_SECENEKLERI.find(([v]) => Number(v) === c.vat_withholding_ratio)?.[1] ?? `${c.vat_withholding_ratio}`}
                      </span>
                    )}
                  </td>
                  <td className="py-1.5 pr-2 text-xs text-beton-400">
                    {c.default_payment_method ? PAYMENT_METHOD_LABEL[c.default_payment_method] : "—"}
                  </td>
                  <td className="py-1.5 text-right">
                    {canManage && (
                      <button
                        onClick={() => startEdit(c)}
                        className="text-xs text-emniyet-500 hover:underline"
                      >
                        Düzenle
                      </button>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}

      {canManage && (
        <div className="mt-4 border-t border-beton-800 pt-3">
          <p className="text-xs text-beton-300 mb-2">
            {editing ? "Sözleşmeyi düzenle" : "Yeni sözleşme"}
          </p>
          <div className="grid gap-2 sm:grid-cols-3">
            <div>
              <label className={labelCls}>Sözleşme No</label>
              <input
                className={inputCls}
                value={f.contract_no}
                onChange={(e) => setF({ ...f, contract_no: e.target.value })}
              />
            </div>
            <div>
              <label className={labelCls}>Tür</label>
              <select
                className={inputCls}
                value={f.type}
                onChange={(e) => setF({ ...f, type: e.target.value })}
              >
                <option value="Sub">Taşeron sözleşmesi</option>
                <option value="Main">Ana sözleşme</option>
                <option value="Addendum">Zeyilname</option>
              </select>
            </div>
            <div>
              <label className={labelCls}>Sözleşme bedeli</label>
              <TutarAlani value={f.amount} onChange={(v) => setF({ ...f, amount: v })} />
            </div>

            <div>
              <label className={labelCls}>Avans oranı %</label>
              <OranAlani value={f.advance_oran} onChange={(v) => setF({ ...f, advance_oran: v })} />
              <p className="mt-1 text-[11px] text-beton-400">
                Avans tutarı: {tutarGoster((tutarSayisi(f.amount) * oranSayisi(f.advance_oran)) / 100)} TL
              </p>
            </div>
            <div>
              <label className={labelCls}>Avans mahsup oranı %</label>
              <OranAlani
                value={avansSifir ? "" : f.advance_rate_pct}
                onChange={(v) => setF({ ...f, advance_rate_pct: v })}
                disabled={avansSifir}
                title={avansSifir ? "Avans oranı 0 olduğu için mahsup pasif" : undefined}
              />
            </div>
            <div>
              <label className={labelCls}>Teminat kesinti oranı %</label>
              <OranAlani value={f.retention_pct} onChange={(v) => setF({ ...f, retention_pct: v })} />
            </div>

            <div>
              <label className={labelCls}>İmza tarihi</label>
              <input
                type="date"
                className={inputCls}
                value={f.sign_date}
                onChange={(e) => setF({ ...f, sign_date: e.target.value })}
              />
            </div>
            <div>
              <label className={labelCls}>İşe başlama</label>
              <input
                type="date"
                className={inputCls}
                value={f.start_date}
                onChange={(e) => setF({ ...f, start_date: e.target.value })}
              />
            </div>
            <div>
              <label className={labelCls}>Sözleşme bitişi</label>
              <input
                type="date"
                className={inputCls}
                value={f.end_date}
                onChange={(e) => setF({ ...f, end_date: e.target.value })}
              />
            </div>

            <div>
              <label className={labelCls}>Uzatılmış bitiş (süre uzatımı)</label>
              <input
                type="date"
                className={inputCls}
                value={f.revised_end_date}
                onChange={(e) => setF({ ...f, revised_end_date: e.target.value })}
              />
            </div>
            <div>
              <label className={labelCls}>Stopaj oranı %</label>
              <OranAlani value={f.withholding_pct} onChange={(v) => setF({ ...f, withholding_pct: v })} />
            </div>
            <div>
              <label className={labelCls}>Varsayılan ödeme şekli</label>
              <select
                className={inputCls}
                value={f.default_payment_method}
                onChange={(e) => setF({ ...f, default_payment_method: e.target.value })}
              >
                <option value="">Belirtilmemiş</option>
                <option value="nakit">Nakit</option>
                <option value="havale">Havale</option>
                <option value="cek">Çek</option>
              </select>
            </div>

            <div className="sm:col-span-3 mt-2 border-t border-beton-800 pt-2">
              <p className="text-[11px] text-beton-400">
                Hakedişe esas vergi oranları — sözleşmeyle kilitlenir; hakedişler bunları varsayılan alır.
                (Teminat ve stopaj oranları yukarıdadır.) Hakedişte farklı oran girmek için "Hakediş
                oranlarını değiştir" yetkisi gerekir.
              </p>
            </div>
            <div>
              <label className={labelCls}>İş türü</label>
              <select
                className={inputCls}
                value={f.is_turu}
                onChange={(e) => setF({ ...f, is_turu: e.target.value })}
              >
                {IS_TURLERI.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
              </select>
            </div>
            <div>
              <label className={labelCls}>KDV oranı %</label>
              <select
                className={`${inputCls} disabled:opacity-50`}
                data-testid="kdv-orani"
                disabled={kdvIstisna}
                value={f.vat_pct}
                onChange={(e) => setF({ ...f, vat_pct: e.target.value })}
              >
                {kdvIstisna && <option value="0">İstisna (%0)</option>}
                {kdvSecenekleri.map((v) => <option key={v} value={v}>%{v}</option>)}
              </select>
            </div>
            <div className={kdvIstisna ? "opacity-50" : ""}>
              <label className={labelCls}>KDV tevkifat oranı</label>
              <select
                className={`${inputCls} disabled:cursor-not-allowed`}
                data-testid="kdv-tevkifat"
                disabled={kdvIstisna}
                value={f.vat_withholding_ratio}
                onChange={(e) => setF({ ...f, vat_withholding_ratio: e.target.value })}
              >
                {TEVKIFAT_SECENEKLERI.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
              </select>
            </div>
            <label className="flex items-start gap-2 sm:col-span-1 mt-5">
              <input
                type="checkbox"
                className="mt-0.5 accent-emniyet-500"
                checked={f.is_multi_year}
                onChange={(e) => setF({ ...f, is_multi_year: e.target.checked })}
              />
              <span className="text-xs">
                <span className="text-beton-200">Yıllara sari iş</span>
                <span className="block text-beton-500">
                  Sonraki yıla sarkan işlerde stopaj kesilir (GVK 42-44).
                </span>
              </span>
            </label>
            <div className="mt-5">
              <button
                type="button"
                aria-pressed={kdvIstisna}
                onClick={() => setF({ ...f, vat_pct: kdvIstisna ? "20" : "0", vat_withholding_ratio: "0" })}
                className={`rounded-md border border-emniyet-500 text-xs font-semibold px-3 py-2 ${
                  kdvIstisna ? "bg-emniyet-500 text-white-solid" : "text-emniyet-500"
                }`}
              >
                {kdvIstisna ? "✓ " : ""}KDV muafiyeti var
              </button>
            </div>
          </div>

          <p className="mt-2 text-[11px] text-beton-500">
            Dönem kontrolleri, süre uzatımı varsa uzatılmış bitiş tarihini esas alır.
          </p>

          <div className="mt-3 flex gap-2">
            <button
              disabled={busy || !f.contract_no.trim()}
              onClick={save}
              className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid text-sm font-medium px-4 py-2"
            >
              {editing ? "Güncelle" : "Sözleşme Ekle"}
            </button>
            {editing && (
              <button
                onClick={() => {
                  setEditing(null);
                  setF({ ...empty });
                }}
                className="rounded-md border border-beton-700 text-beton-300 text-sm px-4 py-2"
              >
                Vazgeç
              </button>
            )}
          </div>
        </div>
      )}

      {err && <p className="mt-2 text-sm text-red-400">{err}</p>}
    </div>
  );
}
