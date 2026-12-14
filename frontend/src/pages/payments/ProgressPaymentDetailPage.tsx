import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { useParams, Link } from "react-router-dom";
import { api, apiDownload, apiFetchBlob, apiUpload, describeLoadError, RequestError } from "../../api/client";
import ApprovalChain from "./ApprovalChain";
import PaymentHero from "./PaymentHero";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../ProjectContext";
import { useUndoable, useUndoShortcuts } from "../../hooks/useUndoable";
import { round2 } from "../../lib/money";

type Payment = {
  id: string; subcontractor_id: string; period_no: number; status: string;
  period_start?: string; period_end?: string; vat_pct: number; row_version: number;
  gross_cum?: number; gross_prev?: number; gross_this?: number;
  total_deductions?: number; net_payable?: number;
  withholding_applied?: boolean | null;
  vat_amount?: number; vat_withheld?: number; vat_collected?: number;
  payable_gross?: number; actual_cost?: number;
  vat_withholding_ratio?: number; vat_exemption_code?: string | null;
  total_additions?: number;
  // Kesin hakediş: hesabı kapatır; geçici kabul belgesi zorunludur.
  is_final?: boolean;
  provisional_acceptance_document_id?: string | null;
  provisional_acceptance_date?: string | null;
};
type ItemView = {
  work_item_id: string; poz_no: string; description: string; unit: string;
  unit_price?: number; prev_cum_qty: number; this_period_qty: number; cum_qty: number;
  cum_amount?: number; this_amount?: number;
  tutanak_id?: string; tutanak_baslik?: string;
};
// "Tutanaklı imalat": bu dönemki metraja dayanak gösterilebilecek, aynı
// taşerona ait onaylanmış Saha Tutanakları.
type TutanakOption = { id: string; baslik: string; tip: string };
// Faz 11 — kesinti kataloğu (gruplu kalem listesi). Kalem seçilince türü, KDV
// oranı ve niteliği otomatik gelir; böylece hakediş girişinde kalem atlanmaz.
type CatalogItem = {
  group_code: string; code: string; label: string; deduction_type: string;
  nature: string; reduces_cost: boolean; default_rate_pct?: number;
  default_vat_pct?: number; budget_code?: string; note?: string;
};
type CatalogGroup = { code: string; label: string; hint: string };

type DeductionView = {
  type: string; description: string; rate_pct?: number; amount?: number;
  nature?: string; reduces_cost?: boolean;
  source_entity?: string; source_id?: string;
  catalog_code?: string; group_code?: string; vat_pct?: number;
  auto?: boolean; // sistemin hesapladığı kalem (avans, teminat, stopaj kutusu)
};
// Kesinti satırı (elle girilen). done=false: veri girişi açık; done=true:
// onaylanmış (özet görünümü + "Değiştir"). snap: düzenlemeye başlarken alınan
// kopya — "Vazgeç" bununla geri döner.
type Extra = {
  type: string; description: string; amount: string;
  source_entity?: string; source_id?: string;
  catalog_code?: string; group_code?: string; vat_pct?: number;
  // Tutar'a alternatif: sözleşme bedelinin %'si (yalnızca istemci tarafı
  // yardımcı alan — sunucuya hep hesaplanmış "amount" gönderilir).
  pct?: string;
  done?: boolean;
  snap?: Omit<Extra, "snap">;
};
// Avans/teminat kalemleri sistem tarafından hesaplanır; elle girilenler sunucuda
// sessizce atılıyordu, bu yüzden listede seçilemez.
// Hakedişe esas oranlar: sözleşmedeki değerler, bu hakedişte geçerli olanlar ve
// kullanıcının değiştirme yetkisi (sunucudan gelir).
type RateSet = { vat_pct: number; vat_withholding_ratio: number; retention_pct: number; withholding_pct: number };
type RatesInfo = { contract_found: boolean; is_turu: string; contract: RateSet; effective: RateSet; can_edit: boolean };
const IS_TURU_LABEL: Record<string, string> = { yapim: "Yapım", hizmet: "Hizmet", kiralama: "Kiralama", diger: "Diğer" };
const TEVKIFAT_SECENEKLERI: [number, string][] = [
  [0, "Tevkifat yok"], [0.2, "2/10"], [0.3, "3/10"], [0.4, "4/10"], [0.5, "5/10"], [0.7, "7/10"], [0.9, "9/10"], [1, "Tam tevkifat"],
];
const fmtDate = (d: string) => {
  const t = new Date(d);
  return isNaN(t.getTime()) ? d : t.toLocaleDateString("tr-TR");
};
const rateTxt =(v: number) => String(v).replace(".", ",");
const rateNum = (s: string) => Number(String(s).replace(",", ".")) || 0;

type PdfLayout = "resmi" | "panel" | "akis";
const PDF_LAYOUTS: { id: PdfLayout; label: string; hint: string }[] = [
  { id: "resmi", label: "Resmi rapor", hint: "Klasik düzen, imza kutulu" },
  { id: "panel", label: "Özet panel", hint: "Ana rakamlar, ilerleme çubuğu, ödeme yolu" },
  { id: "akis", label: "İzlenebilir akış", hint: "Onay zinciri, dönem geçmişi, ödeme planı" },
];

const AUTO_TYPES = new Set(["AdvanceOffset", "Retention"]);
type PenaltySuggestion = {
  penalty_id: string; penalty_no: string; violation_type: string;
  issued_at: string; amount: number; already_added: boolean;
};
type WorkItem = { id: string; poz_no: string; description: string; unit: string; unit_price?: number };
// Faz B (Nakit Akış) — hakediş ödeme planı (kısmi ödeme).
type Disbursement = {
  id: string; amount: number; payment_method: string; event_date: string;
  cek_keside_tarihi?: string | null; note?: string | null; created_at: string;
  pending_approval?: boolean;
};

const PAYMENT_METHOD_LABEL: Record<string, string> = { nakit: "Nakit", havale: "Havale", cek: "Çek" };

const STATUS_LABEL: Record<string, string> = {
  Draft: "Taslak", Submitted: "Gönderildi", SiteApproved: "Saha Onaylı",
  Finalized: "Kesinleşti", Rejected: "Reddedildi",
};
const DED_LABEL: Record<string, string> = {
  AdvanceOffset: "Avans mahsubu", Retention: "Teminat kesintisi",
  Withholding: "Stopaj (yıllara sari)", Tax: "Vergi", OHSPenalty: "İSG ceza", Other: "Diğer",
};

// Kesinti niteliği (Faz 11): Mahsup / Geçici (iade edilecek) / Kâti.
// Geçici kesintiler kabulde taşerona iade edilir; bu ayrım hem hakediş
// takibinde hem EVM maliyet hesabında belirleyicidir.
const NATURE_LABEL: Record<string, string> = {
  Offset: "Mahsup",
  Temporary: "Geçici · iade edilecek",
  Permanent: "Kâti",
};
const NATURE_CLS: Record<string, string> = {
  Offset: "text-blue-300 border-blue-500/40",
  Temporary: "text-amber-400 border-amber-500/40",
  Permanent: "text-beton-400 border-beton-700",
};

// Kesinti Tutar/% alanları: kullanıcı yazarken binlik ayraçlı gösterim
// (ör. "200.000"), sunucuya gönderirken/parse ederken ayraçsız sayıya çevrilir.
// Number("200.000") JS'te noktayı ondalık sanıp 200 döner — bu yüzden ham
// Number() değil bu iki yardımcı kullanılmalı.
function formatTRAmount(raw: string): string {
  const neg = /^\s*-/.test(raw) ? "-" : "";
  const s = raw.replace(/[^\d,]/g, "");
  const commaIdx = s.indexOf(",");
  let intPart = commaIdx >= 0 ? s.slice(0, commaIdx) : s;
  const decPart = commaIdx >= 0 ? s.slice(commaIdx + 1).replace(/,/g, "").slice(0, 2) : undefined;
  intPart = intPart.replace(/^0+(?=\d)/, "").replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  if (!intPart && !decPart) return "";
  return neg + (decPart !== undefined ? `${intPart || "0"},${decPart}` : intPart);
}
function trToNumber(s: string): number {
  return Number((s || "").replace(/\./g, "").replace(",", ".")) || 0;
}

export default function ProgressPaymentDetailPage() {
  const { id } = useParams();
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const canFin = can("progress_payments.view_financials");
  const canEdit = can("progress_payments.edit_draft");

  const [pmt, setPmt] = useState<Payment | null>(null);
  const [catalog, setCatalog] = useState<{ groups: CatalogGroup[]; items: CatalogItem[] }>({
    groups: [], items: [],
  });
  // Kesin hakediş dayanağı: geçici kabul tutanağı
  const [paFile, setPaFile] = useState<File | null>(null);
  const [items, setItems] = useState<ItemView[]>([]);
  const [deductions, setDeductions] = useState<DeductionView[]>([]);
  const [workItems, setWorkItems] = useState<WorkItem[]>([]);
  const [qty, setQty] = useState<Record<string, string>>({});
  const [tutanakId, setTutanakId] = useState<Record<string, string>>({});
  const [onayliTutanaklar, setOnayliTutanaklar] = useState<TutanakOption[]>([]);
  // Kesinti satırları geri al / yinele geçmişiyle tutulur (silme, ekleme, düzenleme).
  const {
    state: extras, set: setExtrasH, undo: undoExtras, redo: redoExtras, reset: resetExtras,
    canUndo: canUndoExtras, canRedo: canRedoExtras,
  } = useUndoable<Extra[]>([]);
  const setExtras = (v: Extra[] | ((p: Extra[]) => Extra[]), key?: string) => setExtrasH(v, key);
  const [rates, setRates] = useState<RatesInfo | null>(null);
  const [rateForm, setRateForm] = useState({ vat_pct: "", retention_pct: "", withholding_pct: "" });
  // Yüzde bazlı kesinti hesaplaması için taban: bu taşeronun bu projedeki
  // sözleşmelerinin toplam bedeli (finansal görüntüleme yetkisi olmayanlara
  // sunucu zaten null döner).
  const [contractAmount, setContractAmount] = useState<number | null>(null);
  // Özet bandı başlığı için taşeron adı ve sözleşme numarası.
  const [subName, setSubName] = useState("");
  const [contractNo, setContractNo] = useState("");
  const [suggestions, setSuggestions] = useState<PenaltySuggestion[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);

  // Faz B (Nakit Akış) — ödeme planı.
  const [disbursements, setDisbursements] = useState<Disbursement[]>([]);
  const [defaultMethod, setDefaultMethod] = useState<string | null>(null);
  const [dForm, setDForm] = useState({
    amount: "", payment_method: "", event_date: "", cek_keside_tarihi: "", note: "",
  });
  const [dErr, setDErr] = useState<string | null>(null);
  const canPay = can("progress_payments.finalize");

  const load = useCallback(async () => {
    if (!pid || !id) return;
    setErr(null);
    try {
      const r = await api<{
        payment: Payment; items: ItemView[]; deductions: DeductionView[];
        ohs_penalty_suggestions?: PenaltySuggestion[];
        rates?: RatesInfo;
      }>(`/projects/${pid}/payments/${id}`, { projectId: pid });
      setSuggestions(r.ohs_penalty_suggestions ?? []);
      setRates(r.rates ?? null);
      if (r.rates) {
        setRateForm({
          vat_pct: rateTxt(r.rates.effective.vat_pct),
          retention_pct: rateTxt(r.rates.effective.retention_pct),
          withholding_pct: rateTxt(r.rates.effective.withholding_pct),
        });
      }
      setPmt(r.payment);
      setItems(r.items);
      setDeductions(r.deductions);
      const q: Record<string, string> = {};
      const t: Record<string, string> = {};
      r.items.forEach((it) => {
        q[it.work_item_id] = String(it.cum_qty);
        if (it.tutanak_id) t[it.work_item_id] = it.tutanak_id;
      });
      setQty(q);
      setTutanakId(t);
      // Otomatik kalemler (avans, teminat, stopaj kutusu) elle düzenlenmez;
      // geri kalanı onaylanmış (özet) satır olarak gelir. Katalog kodu, grup ve
      // KDV oranı da taşınır — aksi halde yeniden yükleyip kaydetmek KDV'yi
      // sıfırlıyor, tekrar-seçim kontrolü de çalışmıyordu.
      resetExtras(r.deductions
        .filter((d) => !d.auto)
        .map((d) => ({
          type: d.type, description: d.description, amount: formatTRAmount(String(d.amount ?? 0)),
          source_entity: d.source_entity, source_id: d.source_id,
          catalog_code: d.catalog_code, group_code: d.group_code, vat_pct: d.vat_pct ?? 0,
          done: true,
        })));
      const wi = await api<{ work_items: WorkItem[] }>(
        `/projects/${pid}/subcontractors/${r.payment.subcontractor_id}/work-items`, { projectId: pid });
      setWorkItems(wi.work_items);
      try {
        const sl = await api<{ subcontractors: { id: string; company_name: string }[] }>(
          `/projects/${pid}/subcontractors`, { projectId: pid });
        setSubName(sl.subcontractors.find((x) => x.id === r.payment.subcontractor_id)?.company_name ?? "");
      } catch { setSubName(""); }
      // "Tutanaklı imalat": aynı taşerona ait, onaylanmış tutanaklar —
      // metraj satırlarına dayanak olarak seçilebilir.
      try {
        const tt = await api<{ tutanaklar: TutanakOption[] }>(
          `/projects/${pid}/tutanaklar?taseron_id=${r.payment.subcontractor_id}&durum=onaylandi`, { projectId: pid });
        setOnayliTutanaklar(tt.tutanaklar ?? []);
      } catch { setOnayliTutanaklar([]); }
      // Faz B — sözleşmedeki varsayılan ödeme şekli (formu önceden doldurur).
      // Aynı sorgu, yüzde bazlı kesinti hesaplaması için taşeronun bu
      // projedeki toplam sözleşme bedelini de sağlar (birden fazla
      // sözleşmesi varsa toplamı alınır).
      try {
        const cs = await api<{ contracts: { default_payment_method?: string | null; amount?: number | null; contract_no?: string }[] }>(
          `/projects/${pid}/contracts?subcontractor_id=${r.payment.subcontractor_id}`, { projectId: pid });
        setContractNo(cs.contracts.find((c) => c.contract_no)?.contract_no ?? "");
        const m = cs.contracts.find((c) => c.default_payment_method)?.default_payment_method ?? null;
        setDefaultMethod(m);
        setDForm((f) => ({ ...f, payment_method: f.payment_method || m || "" }));
        const total = cs.contracts.reduce((sum, c) => sum + (c.amount ?? 0), 0);
        setContractAmount(total > 0 ? total : null);
      } catch { setContractAmount(null); /* sözleşme yoksa serbest seçim yine çalışır */ }
    } catch (e) { setErr(describeLoadError(e, "Hakediş")); }
  }, [pid, id]);

  const loadDisbursements = useCallback(async () => {
    if (!pid || !id) return;
    try {
      const r = await api<{ disbursements: Disbursement[] }>(
        `/projects/${pid}/payments/${id}/disbursements`, { projectId: pid });
      setDisbursements(r.disbursements ?? []);
    } catch { setDisbursements([]); }
  }, [pid, id]);

  useEffect(() => { loadDisbursements(); }, [loadDisbursements]);

  async function addDisbursement() {
    if (!pid || !id) return;
    setDErr(null);
    try {
      await api(`/projects/${pid}/payments/${id}/disbursements`, {
        method: "POST", projectId: pid,
        body: {
          amount: Number(dForm.amount) || 0,
          payment_method: dForm.payment_method,
          event_date: dForm.event_date,
          cek_keside_tarihi: dForm.payment_method === "cek" ? dForm.cek_keside_tarihi : undefined,
          note: dForm.note || undefined,
        },
      });
      setDForm({ amount: "", payment_method: defaultMethod || "", event_date: "", cek_keside_tarihi: "", note: "" });
      loadDisbursements();
    } catch { setDErr("Ödeme eklenemedi. Alanları kontrol edin."); }
  }

  async function deleteDisbursement(did: string) {
    if (!pid) return;
    try {
      await api(`/projects/${pid}/disbursements/${did}`, { method: "DELETE", projectId: pid });
      loadDisbursements();
    } catch { setDErr("Ödeme silinemedi."); }
  }

  useEffect(() => { load(); }, [load]);

  // Kesinti kataloğu proje bağımsızdır; bir kez yüklenir.
  useEffect(() => {
    api<{ groups: CatalogGroup[]; items: CatalogItem[] }>("/deduction-catalog")
      .then(setCatalog)
      .catch(() => { /* katalog yoksa serbest giriş yine çalışır */ });
  }, []);

  const editable = pmt?.status === "Draft" && canEdit;
  useUndoShortcuts(undoExtras, redoExtras, !!editable);

  async function save() {
    if (!pmt) return;

    setMsg(null); setErr(null);
    // Açık (onaylanmamış) kesinti satırı sessizce atlanmasın ya da yarım
    // kaydedilmesin: önce "Ekle" / "Değişikliği onayla" ya da satır silinmeli.
    if (extras.some((x) => !x.done)) {
      setErr("Onaylanmamış kesinti satırı var: satırdaki 'Ekle' / 'Değişikliği onayla' düğmesine basın ya da satırı silin.");
      return;
    }
    // Kesin hakediş işaretliyse geçici kabul tutanağı yüklenir (zorunlu).
    let paDocId: string | undefined;
    if (pmt.is_final && paFile) {
      const doc = await api<{ document: { id: string } }>(`/projects/${pid}/documents`, {
        method: "POST", projectId: pid,
        body: { title: `Geçici kabul tutanağı — ${pmt.period_no}. hakediş`, doc_category: "Contract" },
      });
      const fd = new FormData();
      fd.append("file", paFile);
      await apiUpload(`/projects/${pid}/documents/${doc.document.id}/versions`, fd);
      paDocId = doc.document.id;
    }

    const body = {
      row_version: pmt.row_version,
      withholding_applied: pmt.withholding_applied ?? null,
      vat_withholding_ratio: pmt.vat_withholding_ratio ?? null,
      // Oranlar yalnızca değiştirme yetkisi olana gönderilir (sunucu da denetler).
      ...(rates?.can_edit ? {
        vat_pct: rateNum(rateForm.vat_pct),
        retention_pct: rateNum(rateForm.retention_pct),
        withholding_pct: rateNum(rateForm.withholding_pct),
      } : {}),
      is_final: pmt.is_final ?? false,
      provisional_acceptance_document_id: paDocId ?? undefined,
      items: workItems
        .filter((w) => qty[w.id] !== undefined && qty[w.id] !== "")
        .map((w) => ({
          work_item_id: w.id, cum_qty: Number(qty[w.id]) || 0,
          tutanak_id: tutanakId[w.id] || undefined,
        })),
      deductions: extras
        .filter((e) => e.type && trToNumber(e.amount))
        .map((e) => ({
          type: e.type, description: e.description, amount: trToNumber(e.amount),
          source_entity: e.source_entity, source_id: e.source_id,
          catalog_code: e.catalog_code ?? "", group_code: e.group_code ?? "",
          vat_pct: e.vat_pct ?? 0,
        })),
    };
    try {
      await api(`/projects/${pid}/payments/${id}`, { method: "PATCH", projectId: pid, body });
      setMsg("Hesaplandı ve kaydedildi.");
      load();
    } catch (e) {
      // Sunucunun doğrulama mesajı (ör. aynı kesinti kaleminin tekrarı) varsa onu göster.
      const det = e instanceof RequestError ? (e.api?.details as Record<string, string> | undefined) : undefined;
      setErr(det && typeof det === "object" && Object.keys(det).length
        ? Object.values(det).join(" ")
        : "Kaydedilemedi. Durum taslak olmalı ve satır sürümü güncel olmalı.");
    }
  }

  async function doTransition(action: string, label: string) {
    if (!pmt) return;
    setMsg(null); setErr(null);
    try {
      await api(`/projects/${pid}/payments/${id}/${action}`, {
        method: "POST", projectId: pid, body: { row_version: pmt.row_version },
      });
      setMsg(`${label} tamamlandı.`);
      load();
    } catch { setErr(`${label} başarısız (durum geçişi veya yetki uygun değil).`); }
  }

  // Özet PDF düzeni: resmi rapor / özet panel / izlenebilir akış (seçim hatırlanır).
  const [pdfLayout, setPdfLayoutState] = useState<PdfLayout>(() => {
    try {
      const v = localStorage.getItem("hakedis.pdfLayout");
      return v === "panel" || v === "akis" ? v : "resmi";
    } catch { return "resmi"; }
  });
  function setPdfLayout(v: PdfLayout) {
    setPdfLayoutState(v);
    try { localStorage.setItem("hakedis.pdfLayout", v); } catch { /* tercih saklanamadı */ }
  }
  const pdfPath = `/projects/${pid}/payments/${id}/summary.pdf?layout=${pdfLayout}`;

  async function viewPdf() {
    // Sekmeyi tıklamayla eşzamanlı aç (açılır pencere engelleyicisine takılmasın), PDF gelince yönlendir.
    const w = window.open("", "_blank");
    try {
      const url = await apiFetchBlob(pdfPath);
      if (w) w.location.href = url;
      else window.location.href = url;
    } catch {
      w?.close();
      setErr("PDF görüntülenemedi (finansal görüntüleme yetkisi gerekli).");
    }
  }

  async function downloadPdf() {
    try {
      await apiDownload(pdfPath, `hakedis-${id}.pdf`);
    } catch { setErr("PDF indirilemedi (finansal görüntüleme yetkisi gerekli)."); }
  }

  const vatAmount = useMemo(() => {
    // Faz 11: KDV artık sunucuda dönem brütü üzerinden hesaplanıyor.
    return pmt?.vat_amount ?? 0;
  }, [pmt]);

  // ── Kesinti satırı kuralları ─────────────────────────────────────────────
  // Stopaj kutusu işaretliyse (ya da sözleşmeden varsayılan olarak uygulanıyorsa)
  // sistem stopajı zaten hesaplar; aynı kalem elle ikinci kez eklenemez.
  const stopajOn = pmt?.withholding_applied ?? deductions.some((d) => d.auto && d.type === "Withholding");
  const stopajManuelVar = extras.some((x) => x.catalog_code === "WHT_INCOME");
  const autoCodes = new Set(deductions.filter((d) => d.auto && d.catalog_code).map((d) => d.catalog_code as string));
  // Katalog kalemi i. satır için seçilemiyorsa nedenini döner (liste solukta gösterilir).
  function takenReason(i: number, code: string): string | null {
    const item = catalog.items.find((c) => c.code === code);
    if (item && AUTO_TYPES.has(item.deduction_type)) return "otomatik hesaplanır";
    if (code === "WHT_INCOME" && stopajOn) return "stopaj kutusu işaretli";
    if (autoCodes.has(code)) return "otomatik hesaplanır";
    if (extras.some((x, j) => j !== i && x.catalog_code === code && !x.source_id)) return "eklendi";
    return null;
  }
  const isValidExtra = (x: Extra) => !!x.catalog_code && x.description.trim() !== "" && trToNumber(x.amount) > 0;
  const hasOpenExtra = extras.some((x) => !x.done);


  if (!current) return <p className="text-beton-400">Önce bir proje seçin.</p>;
  if (!pmt) return <p className="text-beton-400">{err || "Yükleniyor…"}</p>;

  // Hakedişe esas oranlar: sözleşmeden gelir; farklı girmek yetki ister.
  const ratesBlock = rates ? (() => {
            const lock = !(editable && rates.can_edit);
            const diff = (cur: number, con: number) => Math.abs(cur - con) > 1e-9;
            const field = (label: string, key: "vat_pct" | "retention_pct" | "withholding_pct", con: number) => (
              <label className="text-[11px] text-beton-400">
                {label}
                <input disabled={lock} inputMode="decimal" value={rateForm[key]}
                  onChange={(e) => setRateForm({ ...rateForm, [key]: e.target.value })}
                  className="mt-0.5 w-full rounded bg-beton-900 border border-beton-800 px-2 py-1 text-sm text-beton-100 text-right disabled:opacity-60" />
                {diff(rateNum(rateForm[key]), con) && (
                  <span className="block text-[10px] text-amber-400 mt-0.5">sözleşmede %{rateTxt(con)}</span>
                )}
              </label>
            );
            return (
              <div>
                <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">
                  Hakediş oranları
                  <span className="ml-2 normal-case font-normal text-beton-400">
                    · {IS_TURU_LABEL[rates.is_turu] ?? rates.is_turu} sözleşmesi
                    {!rates.contract_found && " (sözleşme girilmemiş — varsayılan oranlar)"}
                  </span>
                </h2>
                <div className="mt-3 grid grid-cols-2 gap-2">
                  {field("KDV oranı %", "vat_pct", rates.contract.vat_pct)}
                  <label className="text-[11px] text-beton-400">
                    KDV tevkifat oranı
                    <select disabled={lock} value={String(pmt.vat_withholding_ratio ?? 0)}
                      onChange={(e) => setPmt({ ...pmt, vat_withholding_ratio: Number(e.target.value) })}
                      className="mt-0.5 w-full rounded bg-beton-900 border border-beton-800 px-1 py-1 text-sm text-beton-100 disabled:opacity-60">
                      {TEVKIFAT_SECENEKLERI.map(([v, l]) => <option key={v} value={String(v)}>{l}</option>)}
                    </select>
                    {diff(pmt.vat_withholding_ratio ?? 0, rates.contract.vat_withholding_ratio) && (
                      <span className="block text-[10px] text-amber-400 mt-0.5">
                        sözleşmede {TEVKIFAT_SECENEKLERI.find(([v]) => v === rates.contract.vat_withholding_ratio)?.[1] ?? rates.contract.vat_withholding_ratio}
                      </span>
                    )}
                  </label>
                  {field("Teminat kesintisi %", "retention_pct", rates.contract.retention_pct)}
                  {field("Stopaj oranı %", "withholding_pct", rates.contract.withholding_pct)}
                </div>
                <p className="mt-1.5 text-[10px] text-beton-500">
                  {pmt.status !== "Draft"
                    ? "🔒 Hakediş taslak durumunda değil; oranlar değiştirilemez."
                    : !canEdit
                      ? "🔒 Taslağı düzenleme yetkiniz olmadığı için oranlar değiştirilemez."
                      : rates.can_edit
                        ? "Sözleşmedeki oranlardan farklı değer girebilirsiniz (yetkiniz var)."
                        : "🔒 Oranlar sözleşmeden gelir; değiştirmek için \"Hakediş oranlarını değiştir\" yetkisi gerekir."}
                </p>
              </div>
            );
  })() : null;

  return (
    <div>
      <div className="flex items-center gap-3">
        <Link to="/hakedis" className="text-beton-400 hover:text-white text-sm">← Hakedişler</Link>
      </div>
      <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100 mt-1">
        Hakediş #{pmt.period_no}
        <span className="ml-3 rounded bg-beton-800 px-2 py-0.5 text-sm text-beton-200 align-middle">
          {STATUS_LABEL[pmt.status] || pmt.status}
        </span>
      </h1>
      {err && <p className="mt-3 text-sm text-red-400">{err}</p>}
      {msg && <p className="mt-3 text-sm text-emniyet-500">{msg}</p>}

      <div className="mt-4">
        <PaymentHero
          title={`Hakediş #${pmt.period_no} · ${subName || "Taşeron"}`}
          subtitle={[contractNo, pmt.period_start && pmt.period_end ? `${fmtDate(pmt.period_start)} – ${fmtDate(pmt.period_end)}` : ""].filter(Boolean).join(" · ")}
          status={<span className="rounded px-2.5 py-0.5 text-xs font-bold" style={{ background: "#e0b400", color: "#0b2545" }}>{STATUS_LABEL[pmt.status] || pmt.status}</span>}
          contract={contractAmount} cum={pmt.gross_cum} prev={pmt.gross_prev} thisGross={pmt.gross_this} payable={pmt.net_payable}
          canFin={canFin}
        />
      </div>

      <div className="mt-4 grid gap-4 md:grid-cols-[1.1fr_1fr]">
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3">
          {!ratesBlock && <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Hakediş işlemleri</h2>}
          {ratesBlock}
          <div className="mt-3">
      <div className="flex flex-wrap gap-2">
        {editable && (
          <button onClick={save}
            className="rounded bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold text-sm px-4 py-2">
            Kaydet & Hesapla
          </button>
        )}
        {pmt.status === "Draft" && can("progress_payments.submit") && (
          <ActionBtn onClick={() => doTransition("submit", "Gönderim")}>Saha Onayına Gönder</ActionBtn>
        )}
        {pmt.status === "Submitted" && can("progress_payments.approve") && (
          <>
            <ActionBtn onClick={() => doTransition("approve", "Saha onayı")}>Saha Onayı Ver</ActionBtn>
            <ActionBtn danger onClick={() => doTransition("reject", "Reddetme")}>Reddet</ActionBtn>
          </>
        )}
        {pmt.status === "SiteApproved" && can("progress_payments.finalize") && (
          <ActionBtn onClick={() => doTransition("finalize", "Kesinleştirme")}>Kesinleştir (Kilitle)</ActionBtn>
        )}
        {canFin && (
          <>
            <div role="group" aria-label="Özet PDF düzeni"
              className="flex rounded border border-beton-700 overflow-hidden text-sm">
              {PDF_LAYOUTS.map((l) => (
                <button key={l.id} onClick={() => setPdfLayout(l.id)} aria-pressed={pdfLayout === l.id}
                  title={l.hint}
                  className={`px-3 py-2 ${pdfLayout === l.id
                    ? "bg-emniyet-500 text-white-solid font-semibold"
                    : "text-beton-200 hover:bg-beton-800"}`}>
                  {l.label}
                </button>
              ))}
            </div>
            <button onClick={viewPdf}
              className="rounded border border-beton-700 text-beton-200 hover:bg-beton-800 text-sm px-4 py-2">
              Özet PDF — Görüntüle
            </button>
            <button onClick={downloadPdf}
              className="rounded border border-beton-700 text-beton-200 hover:bg-beton-800 text-sm px-4 py-2">
              PDF İndir
            </button>
          </>
        )}
      </div>
          </div>
        </div>
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3">
          {/* Faz 11 — çok adımlı onay zinciri (teknik ofis → ... → finansal kontrol) */}
          <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Onay Zinciri</h2>
          <div className="mt-2">
            {id && <ApprovalChain paymentId={id} onChanged={load} />}
          </div>
        </div>
      </div>

      {/* Metraj tablosu */}
      <div className="mt-4 rounded-lg border border-beton-800 bg-beton-900 p-3">
        <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">İmalat Kalemleri (Kümülatif Metraj)</h2>
        <table className="mt-2 w-full text-sm">
          <thead>
            <tr className="text-beton-400 text-left border-b border-beton-800">
              <th className="py-1 pr-2">Poz</th>
              <th className="py-1 pr-2">Açıklama</th>
              <th className="py-1 pr-2">Birim</th>
              {canFin && <th className="py-1 pr-2 text-right">B. Fiyat</th>}
              <th className="py-1 pr-2 text-right">Önceki Küm.</th>
              <th className="py-1 pr-2 text-right">Kümülatif</th>
              <th className="py-1 pr-2 text-right">Bu Dönem</th>
              <th className="py-1 pr-2">Tutanak</th>
              {canFin && <th className="py-1 pr-2 text-right">Bu Dönem Tutar</th>}
            </tr>
          </thead>
          <tbody>
            {workItems.map((w) => {
              const iv = items.find((it) => it.work_item_id === w.id);
              const prev = iv?.prev_cum_qty ?? 0;
              const cur = Number(qty[w.id] ?? iv?.cum_qty ?? 0);
              const thisQty = round2(round2(cur) - round2(prev));
              return (
                <tr key={w.id} className="border-b border-beton-800/50 text-beton-200">
                  <td className="py-1 pr-2 font-mono">{w.poz_no}</td>
                  <td className="py-1 pr-2">{w.description}</td>
                  <td className="py-1 pr-2">{w.unit}</td>
                  {canFin && <td className="py-1 pr-2 text-right tabular-nums">{w.unit_price?.toLocaleString("tr-TR")}</td>}
                  <td className="py-1 pr-2 text-right tabular-nums">{prev}</td>
                  <td className="py-1 pr-2 text-right">
                    {editable ? (
                      <input
                        value={qty[w.id] ?? ""} inputMode="decimal"
                        onChange={(e) => setQty({ ...qty, [w.id]: e.target.value })}
                        className="w-24 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-right text-white"
                      />
                    ) : (
                      <span className="tabular-nums">{iv?.cum_qty ?? 0}</span>
                    )}
                  </td>
                  <td className="py-1 pr-2 text-right tabular-nums">{thisQty}</td>
                  <td className="py-1 pr-2">
                    {editable ? (
                      <select
                        value={tutanakId[w.id] ?? ""}
                        onChange={(e) => setTutanakId({ ...tutanakId, [w.id]: e.target.value })}
                        title="Bu dönemki miktarı belgeleyen tutanak (opsiyonel)"
                        className="w-28 rounded bg-beton-950 border border-beton-800 px-1.5 py-1 text-[11.5px] text-beton-200"
                      >
                        <option value="">—</option>
                        {onayliTutanaklar.map((t) => (
                          <option key={t.id} value={t.id}>{t.baslik}</option>
                        ))}
                      </select>
                    ) : iv?.tutanak_baslik ? (
                      <span className="inline-flex items-center gap-1 text-[11px] text-beton-400" title={iv.tutanak_baslik}>
                        📎 {iv.tutanak_baslik}
                      </span>
                    ) : (
                      <span className="text-beton-600">—</span>
                    )}
                  </td>
                  {/* Miktar (kümülatif) girilir girilmez birim fiyatla çarpılıp burada
                      anında görünür — sunucudan gelen iv?.this_amount'ı beklemez,
                      kaydetmeden önce de doğru tutarı gösterir. */}
                  {canFin && <td className="py-1 pr-2 text-right tabular-nums">{(thisQty * (w.unit_price ?? 0)).toLocaleString("tr-TR")}</td>}
                </tr>
              );
            })}
            {!workItems.length && (
              <tr><td colSpan={8} className="py-3 text-beton-400 text-center">Bu taşeronun birim fiyat cetveli boş.</td></tr>
            )}
          </tbody>
        </table>
      </div>

      {/* Kesintiler + özet */}
      <div className="mt-4 grid gap-4 md:grid-cols-2">
        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3">
          <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Kesintiler</h2>
          <p className="text-xs text-beton-400 mt-1">Avans ve teminat otomatik hesaplanır. Aşağıya vergi/İSG/diğer ekleyin.</p>


          {editable && (
            <div className="mt-2 flex items-center justify-end gap-2">
              <button onClick={undoExtras} disabled={!canUndoExtras} title="Kesinti satırlarında geri al (Ctrl+Z)"
                className="rounded border border-beton-700 px-2 py-0.5 text-[11px] text-beton-300 hover:border-emniyet-500 disabled:opacity-40 disabled:cursor-not-allowed">
                ↶ Geri al
              </button>
              <button onClick={redoExtras} disabled={!canRedoExtras} title="Yinele (Ctrl+Y)"
                className="rounded border border-beton-700 px-2 py-0.5 text-[11px] text-beton-300 hover:border-emniyet-500 disabled:opacity-40 disabled:cursor-not-allowed">
                ↷ Yinele
              </button>
            </div>
          )}

          {/* Faz 11 — Stopaj (GVK Md. 42-44, yıllara sari inşaat işleri).
              Aynı takvim yılında başlayıp biten işlerde kesilmez; sonraki yıla
              sarkan işlerde kesilir. Varsayılan sözleşmenin "yıllara sari"
              işaretinden gelir, burada hakediş bazında geçersiz kılınabilir. */}
          {editable && (
            <label className={"mt-3 flex items-start gap-2 rounded-md border border-beton-800 bg-beton-950 p-2 " +
              (stopajManuelVar ? "opacity-60" : "cursor-pointer")}>
              <input
                type="checkbox"
                className="mt-0.5 accent-emniyet-500"
                checked={stopajOn}
                disabled={stopajManuelVar && !stopajOn}
                onChange={(e) =>
                  setPmt({ ...pmt, withholding_applied: e.target.checked })
                }
              />
              <span className="text-xs">
                <span className="text-beton-200">Stopaj kesintisi uygula</span>
                <span className="block text-beton-500 mt-0.5">
                  {stopajManuelVar && !stopajOn
                    ? "Aşağıda elle eklenmiş bir stopaj kalemi var; ikisi birlikte kullanılamaz."
                    : stopajOn
                      ? "Stopaj sistem tarafından hesaplanır; aşağıdaki listeden ayrıca eklenemez."
                      : "Yıllara sari işlerde zorunlu. Kaydettiğinizde hesaba dahil edilir."}
                </span>
              </span>
            </label>
          )}

          {/* Faz 11 — Kesin hakediş. İşin tamamlandığını ve hesabın kapandığını
              belirtir; teminat iadeleri bu hakedişte sonuçlandırılır. Geçici
              kabul yapılmadan kesin hakediş düzenlenemez, bu yüzden tutanak
              zorunludur. */}
          {editable && (
            <div className="mt-2 rounded-md border border-beton-800 bg-beton-950 p-2">
              <label className="flex items-start gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  className="mt-0.5 accent-emniyet-500"
                  checked={!!pmt.is_final}
                  onChange={(e) => setPmt({ ...pmt, is_final: e.target.checked })}
                />
                <span className="text-xs">
                  <span className="text-beton-200">Kesin hakediş</span>
                  <span className="block text-beton-500 mt-0.5">
                    Hesap kapanır; teminat iadeleri ve kalan mahsuplar bu hakedişte sonuçlandırılır.
                  </span>
                </span>
              </label>

              {pmt.is_final && (
                <div className="mt-2 pl-6">
                  <label className="block text-[11px] text-beton-400 mb-1">
                    Geçici kabul tutanağı <span className="text-red-400">*</span>
                    {pmt.provisional_acceptance_document_id && (
                      <span className="ml-2 text-green-300">· belge yüklü</span>
                    )}
                  </label>
                  <input
                    type="file"
                    accept="image/*,application/pdf"
                    onChange={(e) => setPaFile(e.target.files?.[0] ?? null)}
                    className="block w-full text-xs text-beton-400 file:mr-2 file:rounded file:border-0 file:bg-beton-800 file:px-2 file:py-1 file:text-beton-200"
                  />
                  {!paFile && !pmt.provisional_acceptance_document_id && (
                    <p className="mt-1 text-[11px] text-amber-400">
                      Kesin hakediş için geçici kabul tutanağı zorunludur.
                    </p>
                  )}
                </div>
              )}
            </div>
          )}
          {/* Düzenlenebilir taslakta yalnızca sistemin hesapladıkları burada listelenir;
              elle girilenler aşağıda satır olarak görünür (aynı kalem iki kez görünmesin). */}
          {editable && deductions.some((d) => d.auto) && (
            <p className="mt-2 text-[10px] uppercase tracking-wider text-beton-500">Otomatik hesaplananlar</p>
          )}
          <ul className="mt-1 space-y-1 text-sm">
            {(editable ? deductions.filter((d) => d.auto) : deductions).map((d, i) => (
              <li key={i} className="flex items-center justify-between gap-2 text-beton-200">
                <span className="flex items-center gap-2 min-w-0">
                  <span className="truncate">
                    {DED_LABEL[d.type] || d.type}{d.description ? ` — ${d.description}` : ""}
                  </span>
                  {d.nature && (
                    <span
                      className={
                        "flex-none text-[10px] px-1.5 py-0.5 rounded border " +
                        (NATURE_CLS[d.nature] || "text-beton-400 border-beton-700")
                      }
                      title={
                        d.reduces_cost
                          ? "Maliyeti azaltır (mal/hizmet bedeli) — EVM AC hesabından düşülür"
                          : "Maliyeti azaltmaz (finansman/vergi kalemi)"
                      }
                    >
                      {NATURE_LABEL[d.nature] || d.nature}
                    </span>
                  )}
                </span>
                {canFin && <span className="tabular-nums flex-none">{d.amount?.toLocaleString("tr-TR")}</span>}
              </li>
            ))}
            {!(editable ? deductions.filter((d) => d.auto) : deductions).length && (
              <li className="text-beton-400">{editable ? "Otomatik kesinti yok." : "Kesinti yok."}</li>
            )}
          </ul>

          {/* Faz 8: bekleyen İSG para cezaları → kesinti önerisi (PY onayıyla
              taslağa eklenir; source_id ile tutanağa izlenebilir bağ kurulur). */}
          {editable && suggestions.length > 0 && (
            <div className="mt-3 rounded-md border border-red-500/30 bg-red-500/5 p-2 space-y-1">
              <p className="text-xs font-semibold text-red-300">
                Bekleyen İSG ceza kesintisi önerileri
              </p>
              {suggestions.map((s) => {
                const added = s.already_added ||
                  extras.some((e) => e.source_id === s.penalty_id);
                return (
                  <div key={s.penalty_id} className="flex items-center gap-2 text-xs text-beton-200">
                    <span>{s.penalty_no} — {s.violation_type} ({s.issued_at})</span>
                    <span className="tabular-nums">{s.amount.toLocaleString("tr-TR")} TL</span>
                    {added ? (
                      <span className="ml-auto text-green-300">eklendi</span>
                    ) : (
                      <button
                        onClick={() => setExtras([...extras, {
                          type: "OHSPenalty",
                          description: `${s.penalty_no} — ${s.violation_type}`,
                          amount: formatTRAmount(String(s.amount)),
                          source_entity: "ohs_penalties",
                          source_id: s.penalty_id,
                          vat_pct: 0,
                          done: true,
                        }])}
                        className="ml-auto text-emniyet-500 hover:underline">
                        Kesintiye ekle
                      </button>
                    )}
                  </div>
                );
              })}
              <p className="text-[10px] text-beton-500">
                Ekledikten sonra “Hesapla ve Kaydet”; hakediş kesinleşince tutanak otomatik
                “Hakedişe Uygulandı” olur.
              </p>
            </div>
          )}

          {editable && (
            <div className="mt-3 border-t border-beton-800 pt-3 space-y-2">
              {extras.map((e, i) => {
                const open = !e.done;
                const upd = (patch: Partial<Extra>) =>
                  setExtras(extras.map((x, j) => (j === i ? { ...x, ...patch } : x)),
                    "x:" + i + ":" + Object.keys(patch).join(","));
                const catItem = catalog.items.find((c) => c.code === e.catalog_code);
                const valid = isValidExtra(e);

                // Onaylanmış satır: özet + Değiştir
                if (!open) {
                  const title = catItem?.label ?? DED_LABEL[e.type] ?? e.type;
                  return (
                    <div key={i} className="rounded-md border border-beton-800/70 bg-beton-950/40 p-2 flex items-center gap-2">
                      <div className="min-w-0 flex-1">
                        <p className="text-sm text-beton-100 truncate">{title}</p>
                        <p className="text-[11px] text-beton-500 truncate">
                          {e.description && e.description !== title ? `${e.description} · ` : ""}KDV %{e.vat_pct ?? 0}
                        </p>
                      </div>
                      <span className="tabular-nums text-sm text-beton-100 flex-none">{e.amount} TL</span>
                      <button
                        onClick={() => {
                          const copy: Extra = { ...e };
                          delete copy.snap;
                          upd({ done: false, snap: copy });
                        }}
                        className="flex-none rounded border border-beton-700 px-2 py-1 text-xs text-beton-200 hover:border-emniyet-500">
                        Değiştir
                      </button>
                      <button onClick={() => setExtras(extras.filter((_, j) => j !== i))}
                        className="flex-none text-red-400 hover:text-red-300 text-xs px-1">Sil</button>
                    </div>
                  );
                }

                // Açık satır: veri girişi
                const pctActive = !!e.pct?.trim();
                const amountDisabled = pctActive;
                const pctDisabled = !!e.amount?.trim() && !pctActive;
                const missing = [
                  !e.catalog_code && "kalem seçin",
                  e.description.trim() === "" && "açıklama girin",
                  !(trToNumber(e.amount) > 0) && "tutar girin",
                ].filter(Boolean) as string[];
                return (
                <div key={i} className="rounded-md border border-emniyet-500/40 p-2 space-y-2">
                  {/* Katalogdan kalem seçimi: tür, KDV oranı ve nitelik otomatik gelir.
                      Zaten eklenmiş / sistemce hesaplanan kalemler solukta ve seçilemez.
                      minmax(0,1fr) şart: düz 1fr kullanılırsa select'in uzun seçenek
                      metni grid sütununu zorlayıp satırı kart dışına taşırıyordu. */}
                  <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-2">
                    <select
                      value={e.catalog_code ?? ""}
                      onChange={(ev) => {
                        const it = catalog.items.find((c) => c.code === ev.target.value);
                        upd({
                          catalog_code: it?.code ?? "",
                          group_code: it?.group_code ?? "",
                          type: it?.deduction_type ?? e.type,
                          vat_pct: it?.default_vat_pct ?? 0,
                          description: it ? it.label : e.description,
                        });
                      }}
                      className="min-w-0 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100">
                      <option value="">— kalem seçin —</option>
                      {catalog.groups.map((g) => (
                        <optgroup key={g.code} label={`${g.label} · ${g.hint}`}>
                          {catalog.items.filter((c) => c.group_code === g.code).map((c) => {
                            const reason = takenReason(i, c.code);
                            return (
                              <option key={c.code} value={c.code} disabled={!!reason}>
                                {c.label}{reason ? ` — ${reason}` : ""}
                              </option>
                            );
                          })}
                        </optgroup>
                      ))}
                    </select>
                    <input value={e.description} placeholder="Açıklama / dayanak"
                      onChange={(ev) => upd({ description: ev.target.value })}
                      className="min-w-0 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100" />
                  </div>

                  {/* Sabit tutar / sözleşme bedelinin yüzdesi: biri doluyken diğeri kilitlenir. */}
                  {contractAmount ? (
                    <div className="rounded border border-emerald-800/40 bg-emerald-500/5 p-2 space-y-1.5">
                      <p className="text-[10px] font-semibold uppercase tracking-wide text-emerald-500">
                        Tutar nasıl belirlensin
                      </p>
                      <div className="grid grid-cols-[minmax(0,1fr)_100px] gap-2 items-center">
                        <label className="text-xs text-beton-300">Sabit tutar (TL)</label>
                        <input value={e.amount} placeholder="0,00" inputMode="decimal"
                          disabled={amountDisabled}
                          onChange={(ev) => upd({ amount: formatTRAmount(ev.target.value) })}
                          className="min-w-0 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 text-right disabled:opacity-40 disabled:cursor-not-allowed" />
                      </div>
                      <div className="grid grid-cols-[minmax(0,1fr)_100px] gap-2 items-center">
                        <label className="text-xs text-beton-300">Sözleşme bedelinin %'si</label>
                        <div className="relative">
                          <input value={e.pct ?? ""} placeholder="0" inputMode="decimal"
                            disabled={pctDisabled}
                            onChange={(ev) => {
                              const pctRaw = ev.target.value.replace(/[^\d,]/g, "");
                              const pctNum = trToNumber(pctRaw);
                              const computed = Math.round((contractAmount * pctNum) / 100);
                              upd({ pct: pctRaw, amount: pctRaw ? formatTRAmount(String(computed)) : "" });
                            }}
                            className="min-w-0 w-full rounded bg-beton-950 border border-beton-800 pl-2 pr-5 py-1 text-sm text-beton-100 text-right disabled:opacity-40 disabled:cursor-not-allowed" />
                          <span className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 text-xs text-beton-500">%</span>
                        </div>
                      </div>
                      {pctActive && (
                        <p className="text-[10px] text-beton-500">
                          Sözleşme bedeli ({contractAmount.toLocaleString("tr-TR")} TL) üzerinden hesaplanan tutar:{" "}
                          <span className="text-beton-300 tabular-nums">{e.amount || "0"} TL</span>
                        </p>
                      )}
                    </div>
                  ) : (
                    <input value={e.amount} placeholder="Tutar" inputMode="decimal"
                      onChange={(ev) => upd({ amount: formatTRAmount(ev.target.value) })}
                      className="min-w-0 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 text-right" />
                  )}

                  <div className="flex items-end justify-between gap-2 flex-wrap">
                    <label className="text-xs text-beton-400">
                      <span className="block text-[10px] text-beton-500 mb-0.5">KDV oranı</span>
                      <select
                        value={String(e.vat_pct ?? 0)}
                        onChange={(ev) => upd({ vat_pct: Number(ev.target.value) })}
                        title="Kesintinin kendi KDV oranı (tutar KDV dahil girilir)"
                        className="min-w-0 rounded bg-beton-950 border border-beton-800 px-1 py-1 text-sm text-beton-100">
                        <option value="0">%0</option>
                        <option value="10">%10</option>
                        <option value="20">%20</option>
                      </select>
                    </label>
                    <div className="flex items-center gap-2">
                      {!valid && (
                        <span className="text-[10px] text-amber-400">Eksik: {missing.join(", ")}</span>
                      )}
                      <button
                        onClick={() => upd({ done: true, snap: undefined })}
                        disabled={!valid}
                        className="rounded bg-emniyet-500 px-3 py-1 text-xs font-semibold text-white-solid hover:bg-emniyet-600 disabled:opacity-40 disabled:cursor-not-allowed">
                        {e.snap ? "Değişikliği onayla" : "Ekle"}
                      </button>
                      {e.snap ? (
                        <button
                          onClick={() => setExtras(extras.map((x, j) => (j === i ? { ...(e.snap as Extra), done: true } : x)))}
                          className="rounded border border-beton-700 px-2 py-1 text-xs text-beton-200 hover:border-beton-500">
                          Vazgeç
                        </button>
                      ) : (
                        <button onClick={() => setExtras(extras.filter((_, j) => j !== i))}
                          className="text-red-400 hover:text-red-300 text-xs px-1">İptal</button>
                      )}
                    </div>
                  </div>
                </div>
                );
              })}
              <button
                onClick={() => setExtras([...extras, { type: "Other", description: "", amount: "", vat_pct: 0, done: false }])}
                disabled={hasOpenExtra}
                title={hasOpenExtra ? "Önce açık olan satırı onaylayın ya da iptal edin" : undefined}
                className="text-emniyet-500 hover:underline text-xs disabled:opacity-40 disabled:no-underline disabled:cursor-not-allowed">
                + Kesinti satırı ekle
              </button>
              <p className="text-[10px] text-beton-500">
                Mal/hizmet kesintileri KDV DAHİL girilir; maliyet hesabında KDV hariç tutar kullanılır.
                Her kesinti kalemi bir hakedişte yalnızca bir kez eklenebilir.
              </p>
            </div>
          )}
        </div>


        <div className="rounded-lg border border-beton-800 bg-beton-900 p-3">
          <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Özet</h2>
          {canFin ? (
            <dl className="mt-2 space-y-1 text-sm">
              <Row label="A) Kümülatif imalat" v={pmt.gross_cum} />
              <Row label="B) Önceki dönem" v={pmt.gross_prev} />
              <Row label="C) Bu dönem brüt" v={pmt.gross_this} bold />
              <Row label="Toplam kesinti" v={pmt.total_deductions} />
              {/* Faz 11 — gerçek hakediş akışı:
                  brüt → KDV ekle (tevkifat düş) → kesintileri KDV dahil düş */}
              <Row label={`KDV (%${pmt.vat_pct})`} v={pmt.vat_amount} />
              {(pmt.vat_withheld ?? 0) > 0 && (
                <Row label="Tevkif edilen KDV (vergi dairesine)" v={pmt.vat_withheld} />
              )}
              <Row label="Tahsil edilen KDV" v={pmt.vat_collected} />
              <Row label="Ödenebilir toplam (KDV dahil)" v={pmt.payable_gross} bold />
              {(pmt.total_additions ?? 0) > 0 && (
                <Row label="İlaveler (teminat iadesi)" v={pmt.total_additions} />
              )}
              <Row label="Kesintiler toplamı (KDV dahil)" v={pmt.total_deductions} />
              <Row label="Yükleniciye ödenecek" v={pmt.net_payable} bold />
              {(pmt.actual_cost ?? 0) > 0 && (
                <Row label="Gerçekleşen maliyet (EVM · KDV hariç)" v={pmt.actual_cost} />
              )}
            </dl>
          ) : (
            <p className="mt-2 text-sm text-beton-400">Finansal değerleri görüntüleme yetkiniz yok (yalnızca metraj).</p>
          )}
        </div>
      </div>

      {/* Faz B (Nakit Akış) — Ödeme Planı */}
      <div className="mt-4 rounded-lg border border-beton-800 bg-beton-900 p-3">
        <h2 className="font-display text-sm font-bold uppercase tracking-wide text-beton-100">Ödeme Planı</h2>
        <p className="text-xs text-beton-400 mt-1">
          Bu hakedişe yapılan kısmi ödemeler. Çekte nakit çıkışı keşide tarihinde,
          diğerlerinde ödeme tarihinde nakit akışına yansır.
        </p>
        {dErr && <p className="mt-2 text-sm text-red-400">{dErr}</p>}
        <table className="mt-2 w-full text-sm">
          <thead>
            <tr className="text-beton-400 text-left border-b border-beton-800">
              <th className="py-1 pr-2 text-right">Tutar</th>
              <th className="py-1 pr-2">Ödeme Şekli</th>
              <th className="py-1 pr-2">Ödeme Tarihi</th>
              <th className="py-1 pr-2">Keşide Tarihi</th>
              <th className="py-1 pr-2">Not</th>
              {canPay && <th className="py-1 pr-2" />}
            </tr>
          </thead>
          <tbody>
            {disbursements.map((d) => (
              <tr key={d.id} className="border-b border-beton-800/50 text-beton-200">
                <td className="py-1 pr-2 text-right tabular-nums">{d.amount.toLocaleString("tr-TR")}</td>
                <td className="py-1 pr-2">
                  {PAYMENT_METHOD_LABEL[d.payment_method] || d.payment_method}
                  {d.pending_approval && (
                    <span className="ml-2 rounded bg-amber-500/15 text-amber-400 text-[10px] px-1.5 py-0.5 align-middle">
                      Onay Bekliyor
                    </span>
                  )}
                </td>
                <td className="py-1 pr-2">{d.event_date}</td>
                <td className="py-1 pr-2">{d.cek_keside_tarihi || "—"}</td>
                <td className="py-1 pr-2 text-beton-400">{d.note || "—"}</td>
                {canPay && (
                  <td className="py-1 pr-2">
                    <button onClick={() => deleteDisbursement(d.id)} className="text-red-400 hover:text-red-300 text-xs">Sil</button>
                  </td>
                )}
              </tr>
            ))}
            {!disbursements.length && (
              <tr><td colSpan={6} className="py-3 text-beton-400 text-center">Henüz ödeme kaydedilmedi.</td></tr>
            )}
          </tbody>
        </table>
        {canPay && (
          <div className="mt-3 border-t border-beton-800 pt-3 flex flex-wrap gap-2 items-center">
            <input value={dForm.amount} placeholder="Tutar" inputMode="decimal"
              onChange={(e) => setDForm({ ...dForm, amount: e.target.value })}
              className="w-24 rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 text-right" />
            <select value={dForm.payment_method}
              onChange={(e) => setDForm({ ...dForm, payment_method: e.target.value })}
              className="rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100">
              <option value="">— şekil —</option>
              <option value="nakit">Nakit</option>
              <option value="havale">Havale</option>
              <option value="cek">Çek</option>
            </select>
            <input type="date" value={dForm.event_date}
              onChange={(e) => setDForm({ ...dForm, event_date: e.target.value })}
              title="Ödeme tarihi"
              className="rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100" />
            <input type="date" value={dForm.cek_keside_tarihi}
              onChange={(e) => setDForm({ ...dForm, cek_keside_tarihi: e.target.value })}
              disabled={dForm.payment_method !== "cek"}
              title="Çek keşide tarihi"
              className="rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100 disabled:opacity-40" />
            <input value={dForm.note} placeholder="Not (opsiyonel)"
              onChange={(e) => setDForm({ ...dForm, note: e.target.value })}
              className="flex-1 min-w-[140px] rounded bg-beton-950 border border-beton-800 px-2 py-1 text-sm text-beton-100" />
            <button onClick={addDisbursement}
              className="rounded bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold text-xs px-3 py-1.5">
              Ekle
            </button>
          </div>
        )}
        {defaultMethod && (
          <p className="mt-1 text-[10px] text-beton-500">
            Sözleşme varsayılan ödeme şekli: {PAYMENT_METHOD_LABEL[defaultMethod] || defaultMethod}
          </p>
        )}
      </div>

    </div>
  );
}

function Row({ label, v, bold }: { label: string; v?: number; bold?: boolean }) {
  return (
    <div className={`flex justify-between ${bold ? "text-white font-semibold" : "text-beton-200"}`}>
      <dt>{label}</dt>
      <dd className="tabular-nums">{(v ?? 0).toLocaleString("tr-TR", { minimumFractionDigits: 2 })}</dd>
    </div>
  );
}

function ActionBtn({ children, onClick, danger }: { children: ReactNode; onClick: () => void; danger?: boolean }) {
  return (
    <button onClick={onClick}
      className={`rounded text-sm font-semibold px-4 py-2 ${
        danger ? "bg-red-500/20 text-red-300 hover:bg-red-500/30" : "bg-beton-800 text-beton-100 hover:bg-beton-700"
      }`}>
      {children}
    </button>
  );
}
