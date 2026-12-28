import { Fragment, useEffect, useMemo, useState } from "react";
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts";
import { api, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../../projects/ProjectContext";
import MoneyInput from "../../components/MoneyInput";
import OranInput from "../../components/OranInput";
import EndirekttenAl, { endirektTutarlari } from "./EndirekttenAl";
import ButceTaslaklari, { type Taslak, type TaslakVerisi } from "./ButceTaslaklari";
import { amountToInput, lineTotal, sumMoney, trToNumber } from "../../lib/money";
import KalemTablosu from "./KalemTablosu";
import { fiyatlariDoldur, turet, type Fiyatlar, type KayitliFiyatlar, type KesifKalemi } from "./kalemButce";

type Line = {
  group_code: string;
  line_code: string;
  parent_code: string;
  name: string;
  kind: "amount" | "percent";
  rate_pct: number | null;
  amount: number;
  note: string;
};

type Summary = {
  direct: number; indirect: number; central: number; ara_toplam: number;
  statutory: number; reserves: number; provisional: number; management: number;
  profit: number; grand_total: number;
};

type Current = {
  revision_no: number | null;
  reason: string;
  created_at: string | null;
  lines: Line[];
  summary: Summary;
  is_template: boolean;
  item_prices?: Record<string, number> | null;
  contract_amount?: number | null;
};

type Sekme = "karsilastirma" | "direkt" | "endirekt";
const SEKMELER: [Sekme, string][] = [["karsilastirma", "Karşılaştırma"], ["direkt", "Direkt maliyet"], ["endirekt", "Endirekt ve diğer"]];

type RevisionRow = { revision_no: number; reason: string; created_at: string; summary: Summary };

type EkleForm = { grup: string; ust: string; ad: string; tur: "amount" | "percent"; oran: string };

const GRUPLAR: [string, string][] = [
  ["A", "A — Direkt maliyetler (disiplin bazında)"],
  ["B", "B — Şantiye endirekt giderleri"],
  ["C", "C — Merkez ofis ve finansman"],
  ["D", "D — Kanuni, sözleşmesel ve sigorta giderleri"],
  ["E", "E — Risk ve rezervler"],
  ["P", "P — Provizyonel kalemler (tabana dahil)"],
  ["F", "F — Yönetim rezervi"],
  ["G", "G — Müteahhit karı (ara toplam üzerinden)"],
];

const KISA: Record<string, string> = {
  A: "Direkt maliyet", B: "Şantiye endirekt", C: "Merkez ofis", D: "Kanuni ve sigorta",
  E: "Risk ve rezerv", P: "Provizyonel", F: "Yönetim rezervi", G: "Müteahhit karı",
};

// Modern, birbirinden ayrışan grup renkleri (pasta grafik ve açıklama için ortak).
const RENK: Record<string, string> = {
  A: "#f59e0b", B: "#3b82f6", C: "#10b981", D: "#8b5cf6",
  E: "#ef4444", P: "#14b8a6", F: "#64748b", G: "#ec4899",
};

const inputCls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500 text-right";

const para = (v: number) => v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const oran = (s: string | undefined) => parseFloat((s ?? "0").replace(",", ".")) || 0;

type Hesap = {
  tutar: Record<string, number>; // her satırın hesaplanan tutarı (alt kalemler dâhil)
  grup: Record<string, number>; // ana grup toplamları (yalnızca üst düzey satırlar)
  ara: number;
  toplam: number;
  karKodu: string; // sözleşme bedelinden hesaplanan kar satırı ("" = yok)
};

// Sunucudaki hesapla aynı mantık — yalnızca canlı önizleme için; kaydı sunucu yeniden hesaplar.
// Üst kalemin tutarı alt kalemlerin toplamıdır; genel toplam yalnızca üst düzey satırları sayar.
function hesapla(lines: Line[], amounts: Record<string, string>, rates: Record<string, string>, bedel?: number | null): Hesap {
  const tutar: Record<string, number> = {};
  const girdi = (kod: string) => trToNumber(amounts[kod] ?? "") || 0;
  for (const l of lines) {
    if (l.parent_code) tutar[l.line_code] = l.kind === "amount" ? girdi(l.line_code) : 0;
  }
  for (const l of lines) {
    if (l.parent_code) continue;
    const altlar = lines.filter((c) => c.parent_code === l.line_code);
    if (altlar.length > 0) {
      tutar[l.line_code] = altlar.reduce((s, c) => s + (tutar[c.line_code] ?? 0), 0);
    } else if (l.kind === "amount") {
      tutar[l.line_code] = girdi(l.line_code);
    }
  }
  const ara = lines
    .filter((l) => !l.parent_code && ["A", "B", "C", "P"].includes(l.group_code))
    .reduce((s, l) => s + (tutar[l.line_code] ?? 0), 0);
  for (const l of lines) {
    if (!l.parent_code && l.kind === "percent") tutar[l.line_code] = (ara * oran(rates[l.line_code])) / 100;
  }
  const grup: Record<string, number> = {};
  for (const l of lines) {
    if (l.parent_code) continue;
    grup[l.group_code] = (grup[l.group_code] ?? 0) + (tutar[l.line_code] ?? 0);
  }
  let toplam = ara + (grup.D ?? 0) + (grup.E ?? 0) + (grup.F ?? 0) + (grup.G ?? 0);
  // Sözleşme bedeli varsa kar, bedel eksi diğer her şeydir (sunucu ile aynı).
  const karSatiri = bedel && bedel > 0
    ? lines.find((l) => l.group_code === "G" && !l.parent_code && !lines.some((c) => c.parent_code === l.line_code))
    : undefined;
  if (karSatiri && bedel) {
    const fark = bedel - toplam;
    tutar[karSatiri.line_code] = (tutar[karSatiri.line_code] ?? 0) + fark;
    grup.G = (grup.G ?? 0) + fark;
    toplam = bedel;
  }
  return { tutar, grup, ara, toplam, karKodu: karSatiri?.line_code ?? "" };
}

export default function ButcePage() {
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const canEdit = can("projects.edit");

  const [data, setData] = useState<Current | null>(null);
  const [draft, setDraft] = useState<Line[]>([]);
  const [gecmis, setGecmis] = useState<RevisionRow[]>([]);
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [rates, setRates] = useState<Record<string, string>>({});
  const [names, setNames] = useState<Record<string, string>>({});
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [reason, setReason] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [ekle, setEkle] = useState<EkleForm | null>(null);
  const [taslaklar, setTaslaklar] = useState<TaslakVerisi<Line> | null>(null);
  const [acik, setAcik] = useState<Taslak<Line> | null>(null);
  const [taslakAdi, setTaslakAdi] = useState("");
  const [bilgi, setBilgi] = useState<string | null>(null);
  // Son yüklenen/kaydedilen hâl; kaydedilmemiş değişiklik uyarısı için.
  const [temiz, setTemiz] = useState<string | null>(null);
  // Neyin düzenlendiği: taslak, onaylı bütçenin revizyonu ya da hiçbiri (kilitli).
  const [duzen, setDuzen] = useState<"taslak" | "revizyon" | null>(null);
  const [sekme, setSekme] = useState<Sekme>("karsilastirma");
  const [kalemler, setKalemler] = useState<KesifKalemi[]>([]);
  const [fiyatlar, setFiyatlar] = useState<Fiyatlar | null>(null);

  function fillFrom(d: Current & { item_prices?: KayitliFiyatlar }, liste = kalemler) {
    setFiyatlar(d.item_prices && liste.length ? fiyatlariDoldur(liste, d.item_prices) : null);
    const a: Record<string, string> = {};
    const r: Record<string, string> = {};
    const n: Record<string, string> = {};
    const no: Record<string, string> = {};
    for (const l of d.lines) {
      if (l.kind === "amount") a[l.line_code] = amountToInput(l.amount);
      else r[l.line_code] = l.rate_pct == null ? "" : String(l.rate_pct).replace(".", ",");
      n[l.line_code] = l.name;
      no[l.line_code] = l.note;
    }
    setDraft(d.lines);
    setAmounts(a); setRates(r); setNames(n); setNotes(no);
  }

  async function load() {
    if (!pid) return;
    setLoadErr(null);
    try {
      const [k, d, g] = await Promise.all([
        api<{ items: KesifKalemi[] }>(`/projects/${pid}/survey-items`, { projectId: pid }).then((r) => r.items ?? []).catch(() => []),
        api<Current>(`/projects/${pid}/budget`),
        api<{ revisions: RevisionRow[] }>(`/projects/${pid}/budget/revisions`),
      ]);
      setKalemler(k);
      setData(d);
      fillFrom(d, k);
      setDuzen(null);
      setGecmis(g.revisions);
      setReason("");
      setEkle(null);
      setAcik(null);
      setTaslakAdi("");
      setBilgi(null);
      setTemiz(null);
      setTaslaklar(can("budget.view") ? await api<TaslakVerisi<Line>>(`/projects/${pid}/budget/drafts`) : null);
    } catch (e) {
      setLoadErr(e instanceof RequestError ? e.message : "Bütçe yüklenemedi.");
    }
  }

  useEffect(() => { load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [pid]);

  // Kalem bazında fiyatlanan bütçede disiplin satırları kalemlerden türetilir.
  const fiyatOku = (id: string) => (fiyatlar?.[id]?.trim() ? trToNumber(fiyatlar[id]) : null);
  const eff = useMemo(
    () => fiyatlar && kalemler.length
      ? turet(draft, amounts, kalemler, (k) => fiyatOku(k.id))
      : { satirlar: draft, tutarlar: amounts, turetilen: new Set<string>(), eksik: new Map<string, string>(), dusenAltKalem: 0 },
    [draft, amounts, kalemler, fiyatlar],
  );
  const hesap = useMemo(
    () => hesapla(eff.satirlar, eff.tutarlar, rates, data?.contract_amount),
    [eff, rates, data?.contract_amount],
  );

  function kodVarMi(kod: string) {
    return draft.some((l) => l.line_code === kod);
  }

  function yeniAnaKod(grup: string) {
    const sayilar = draft
      .filter((l) => l.group_code === grup && !l.parent_code)
      .map((l) => Number(/^[A-Za-z](\d+)$/.exec(l.line_code)?.[1] ?? 0));
    let n = Math.max(0, ...sayilar) + 1;
    while (kodVarMi(`${grup}${n}`)) n++;
    return `${grup}${n}`;
  }

  function yeniAltKod(ust: string) {
    let k = draft.filter((l) => l.parent_code === ust).length + 1;
    while (kodVarMi(`${ust}.${k}`)) k++;
    return `${ust}.${k}`;
  }

  function alanEkle() {
    if (!ekle) return;
    const ad = ekle.ad.trim();
    if (!ad) { setErr("Kalem adı zorunlu."); return; }
    const ust = ekle.ust ? draft.find((l) => l.line_code === ekle.ust) : undefined;
    const kod = ust ? yeniAltKod(ust.line_code) : yeniAnaKod(ekle.grup);
    const tur = ust ? "amount" : ekle.tur;
    const yeni: Line = {
      group_code: ust ? ust.group_code : ekle.grup,
      line_code: kod,
      parent_code: ust ? ust.line_code : "",
      name: ad,
      kind: tur,
      rate_pct: tur === "percent" ? oran(ekle.oran) : null,
      amount: 0,
      note: "",
    };
    // Yeni satır, aynı grubun (veya üst kalemin) son satırının arkasına eklenir.
    const hedefGrup = ust ? ust.group_code : ekle.grup;
    let son = -1;
    draft.forEach((l, i) => {
      const ayniHedef = ust
        ? l.line_code === ust.line_code || l.parent_code === ust.line_code
        : l.group_code === hedefGrup;
      if (ayniHedef) son = i;
    });
    const next = [...draft];
    next.splice(son + 1, 0, yeni);
    setDraft(next);
    setAmounts({ ...amounts, [kod]: "" });
    setRates({ ...rates, [kod]: tur === "percent" ? ekle.oran : "" });
    setNames({ ...names, [kod]: ad });
    setNotes({ ...notes, [kod]: "" });
    setEkle(null);
    setErr(null);
  }

  function satirSil(kod: string) {
    const satir = draft.find((l) => l.line_code === kod);
    if (!satir) return;
    const silinecek = new Set([kod, ...draft.filter((l) => l.parent_code === kod).map((l) => l.line_code)]);
    const kalan = draft.filter((l) => !silinecek.has(l.line_code) && l.group_code === satir.group_code);
    if (kalan.length === 0) {
      setErr(`${satir.group_code} grubu boş kalamaz; grupta en az bir kalem olmalı.`);
      return;
    }
    setDraft(draft.filter((l) => !silinecek.has(l.line_code)));
    setErr(null);
  }

  // Düzenlenen bütçenin sunucuya gönderilen hâli.
  function satirGovdesi() {
    return eff.satirlar.map((l) => {
      const altli = eff.satirlar.some((c) => c.parent_code === l.line_code);
      return {
        group_code: l.group_code,
        line_code: l.line_code,
        parent_code: l.parent_code || "",
        name: names[l.line_code] ?? l.name,
        kind: l.kind,
        rate_pct: l.kind === "percent" ? oran(rates[l.line_code]) : null,
        amount: l.kind === "amount" && !altli && l.line_code !== hesap.karKodu ? trToNumber(eff.tutarlar[l.line_code] ?? "") || 0 : 0,
        note: notes[l.line_code] ?? "",
      };
    });
  }

  const fiyatGovdesi = () => fiyatlar && kalemler.length
    ? Object.fromEntries(kalemler.flatMap((k) => { const f = fiyatOku(k.id); return f == null ? [] : [[k.id, f]]; }))
    : null;
  const anlik = () => JSON.stringify([satirGovdesi(), fiyatGovdesi()]);

  // Açılan/kaydedilen hâli bir sonraki çizimde referans al.
  useEffect(() => { if (temiz === null && data) setTemiz(anlik()); });

  const hataMetni = (e: unknown, varsayilan: string) =>
    e instanceof RequestError && e.api?.details
      ? Object.entries(e.api.details as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join(", ")
      : varsayilan;

  async function kaydet() {
    if (!pid || !data) return;
    if (duzen === "taslak" && !data.is_template
      && !window.confirm(`${taslakAdi || "Bu taslak"} onaylı bütçe olacak. Devam edilsin mi?`)) return;
    setErr(null);
    setBusy(true);
    try {
      // İlk onayda gerekçe alanı yoktur; hangi taslaktan geldiği yazılır.
      const gerekce = reason || (acik ? `${acik.name} onaylandı` : "");
      await api(`/projects/${pid}/budget/revisions`, { method: "POST", body: { reason: gerekce, lines: satirGovdesi(), item_prices: fiyatGovdesi() } });
      await load();
    } catch (e) {
      setErr(hataMetni(e, "Bütçe kaydedilemedi."));
    } finally {
      setBusy(false);
    }
  }

  const degisti = () => duzen !== null && temiz !== null && anlik() !== temiz;
  const vazgecilsin = () => !degisti() || window.confirm("Kaydedilmemiş değişiklikler kaybolacak. Devam edilsin mi?");
  const taslaklariYenile = async () => setTaslaklar(await api<TaslakVerisi<Line>>(`/projects/${pid}/budget/drafts`));

  function taslagiAc(t: Taslak<Line>) {
    if (!data || !vazgecilsin()) return;
    fillFrom({ ...data, lines: t.lines, item_prices: (t as { item_prices?: KayitliFiyatlar }).item_prices });
    setDuzen("taslak");
    setSekme("direkt");
    setAcik(t);
    setTaslakAdi(t.name);
    setReason(`${t.name} onaylandı`);
    setTemiz(null);
    setEkle(null);
    setErr(null);
    setBilgi(null);
  }

  // Yeni taslak onaylı bütçenin aynısıyla başlar. Onaylı bütçe yoksa şablondan
  // başlar ve endirektler Endirekt Giderler sayfasından gelir.
  async function yeniTaslak() {
    if (!pid || !data || !vazgecilsin()) return;
    setErr(null);
    fillFrom(data);
    // Yeni taslak onaylıyla aynı tutarlarla başlar; kalem kutuları boş gelir.
    if (kalemler.length) setFiyatlar(fiyatlariDoldur(kalemler, data.item_prices));
    setDuzen("taslak");
    setSekme("direkt");
    setAcik(null);
    setTaslakAdi("");
    setReason("");
    setTemiz(null);
    setEkle(null);
    if (!data.is_template) {
      setBilgi("Yeni taslak onaylı bütçenin tutarlarıyla başladı.");
      return;
    }
    try {
      const a = await endirektTutarlari(pid, data.lines);
      setAmounts((x) => ({ ...x, ...Object.fromEntries(Object.entries(a.tutarlar).map(([k, v]) => [k, amountToInput(v)])) }));
      setBilgi(`Yeni taslak hazırlanıyor. ${a.mesaj}`);
    } catch {
      setBilgi("Yeni taslak hazırlanıyor. Endirekt giderler okunamadı.");
    }
  }

  async function taslakKaydet(yeni: boolean) {
    if (!pid) return;
    setErr(null);
    setBusy(true);
    try {
      const lines = satirGovdesi();
      // Yeni kopyada açık taslağın adı tekrar edilmez; boş adı sunucu numaralandırır.
      const ad = yeni && acik && taslakAdi === acik.name ? "" : taslakAdi;
      const r = await api<{ id: string; name: string }>(`/projects/${pid}/budget/drafts`, {
        method: "POST", body: { id: yeni ? "" : acik?.id ?? "", name: ad, lines, item_prices: fiyatGovdesi() },
      });
      const v = await api<TaslakVerisi<Line>>(`/projects/${pid}/budget/drafts`);
      setTaslaklar(v);
      setAcik(v.drafts.find((t) => t.id === r.id) ?? null);
      setTaslakAdi(r.name);
      setReason(`${r.name} onaylandı`);
      setTemiz(anlik());
      setDuzen("taslak");
      setBilgi(`${r.name} kaydedildi.`);
    } catch (e) {
      setErr(hataMetni(e, "Taslak kaydedilemedi."));
    } finally {
      setBusy(false);
    }
  }

  async function taslakSil(t: Taslak<Line>) {
    if (!pid || !window.confirm(`"${t.name}" silinsin mi?`)) return;
    setErr(null);
    try {
      await api(`/projects/${pid}/budget/drafts/${t.id}`, { method: "DELETE" });
      if (acik?.id === t.id) kapat(true);
      await taslaklariYenile();
    } catch (e) {
      setErr(hataMetni(e, "Taslak silinemedi."));
    }
  }

  // Düzenlemeyi bırakıp onaylı bütçeye döner.
  function kapat(sormadan = false) {
    if (!data || (!sormadan && !vazgecilsin())) return;
    fillFrom(data);
    setDuzen(null); setAcik(null); setTaslakAdi(""); setReason(""); setBilgi(null); setErr(null); setEkle(null); setTemiz(null);
  }

  function revizeEt() {
    if (!data) return;
    fillFrom(data);
    setDuzen("revizyon"); setAcik(null); setReason(""); setBilgi(null); setErr(null); setTemiz(null);
  }

  if (!current) return <p className="p-6 text-beton-400">Önce bir proje seçin.</p>;
  if (loadErr) return <p className="p-6 text-red-400">{loadErr}</p>;
  if (!data) return <p className="p-6 text-beton-400">Yükleniyor…</p>;

  const revizyonVar = !data.is_template;
  const yazilir = canEdit && (!revizyonVar || duzen !== null);

  // Kalem ekleme formu: ana grup altında ya da bir üst kalemin altında açılır.
  function ekleFormu(ustKod: string, grup: string) {
    if (!yazilir || !ekle || ekle.grup !== grup || ekle.ust !== ustKod) return null;
    const altMi = ustKod !== "";
    return (
      <div className={`grid grid-cols-12 gap-3 items-center px-4 py-2 bg-beton-950/40 ${altMi ? "pl-10" : ""}`}>
        <input className={`${inputCls.replace("text-right", "text-left")} col-span-5`}
          placeholder={altMi ? "Alt kalem adı" : "Yeni kalem adı"} autoFocus value={ekle.ad}
          onChange={(e) => setEkle({ ...ekle, ad: e.target.value })} />
        {!altMi && (
          <select className={`${inputCls.replace("text-right", "text-left")} col-span-2`} value={ekle.tur}
            onChange={(e) => setEkle({ ...ekle, tur: e.target.value as "amount" | "percent" })}>
            <option value="amount">Tutar (TL)</option>
            <option value="percent">Oran (%)</option>
          </select>
        )}
        {!altMi && ekle.tur === "percent" && (
          <div className="col-span-2">
            <OranInput className={inputCls} value={ekle.oran} onChange={(v) => setEkle({ ...ekle, oran: v })} />
          </div>
        )}
        <div className="col-span-3 flex justify-end gap-2">
          <button type="button" onClick={alanEkle}
            className="rounded-md bg-emniyet-600 px-3 py-1.5 text-xs font-medium text-white">Ekle</button>
          <button type="button" onClick={() => { setEkle(null); setErr(null); }}
            className="rounded-md border border-beton-700 px-3 py-1.5 text-xs text-beton-300">İptal</button>
        </div>
      </div>
    );
  }

  function satirGoster(l: Line, altMi: boolean) {
    const kod = l.line_code;
    const altlar = eff.satirlar.filter((c) => c.parent_code === kod);
    const turetildi = eff.turetilen.has(kod);
    const otomatikKar = kod === hesap.karKodu;
    const ustVar = altlar.length > 0;
    const tutar = hesap.tutar[kod] ?? 0;
    const girilmedi = !ustVar && !turetildi && !otomatikKar && l.kind === "amount" && !trToNumber(amounts[kod] ?? "");
    return (
      <div className={`grid grid-cols-12 gap-3 items-center px-4 py-2 ${altMi ? "bg-beton-950/40" : ""}`}>
        <div className={`col-span-4 text-sm text-beton-300 flex items-center gap-2 ${altMi ? "pl-6" : ""}`}>
          <span className="text-beton-500 text-xs w-12 shrink-0">{kod}</span>
          {yazilir ? (
            <input className={inputCls.replace("text-right", "text-left")} value={names[kod] ?? ""}
              onChange={(e) => setNames({ ...names, [kod]: e.target.value })} />
          ) : (
            <span>{names[kod] ?? l.name}</span>
          )}
          {girilmedi && <span className="text-[10px] shrink-0 rounded bg-amber-500/15 text-amber-400 px-1.5 py-0.5">girilmedi</span>}
          {eff.eksik.has(kod) && <span className="text-[10px] shrink-0 rounded bg-beton-700/50 text-beton-300 px-1.5 py-0.5">{eff.eksik.get(kod)} kalem fiyatlı</span>}
          {ustVar && <span className="text-[10px] shrink-0 rounded bg-beton-700/50 text-beton-300 px-1.5 py-0.5">{altlar.length} alt kalem</span>}
        </div>
        <div className="col-span-3">
          {otomatikKar ? (
            <div className="text-right text-xs text-beton-500 pr-1">sözleşme bedeli − maliyet</div>
          ) : l.kind === "percent" ? (
            <OranInput className={inputCls} value={rates[kod] ?? ""} disabled={!yazilir}
              onChange={(v) => setRates({ ...rates, [kod]: v })} />
          ) : ustVar ? (
            <div className="text-right text-xs text-beton-500 pr-1">alt kalemlerden</div>
          ) : turetildi ? (
            <div className="text-right text-xs text-beton-500 pr-1">kalemlerden</div>
          ) : !yazilir ? null : (
            <MoneyInput className={inputCls} value={amounts[kod] ?? ""} testId={kod}
              onChange={(v) => setAmounts({ ...amounts, [kod]: v })} />
          )}
        </div>
        <div className="col-span-2 text-right text-sm text-beton-200">{para(tutar)} TL</div>
        <input className={`${inputCls.replace("text-right", "text-left")} col-span-2`} placeholder="Not"
          value={notes[kod] ?? ""} disabled={!yazilir}
          onChange={(e) => setNotes({ ...notes, [kod]: e.target.value })} />
        <div className="col-span-1 flex flex-col items-end gap-1 text-xs">
          {yazilir && !turetildi && !otomatikKar && (
            <button type="button" onClick={() => satirSil(kod)} className="text-red-400 hover:underline">Sil</button>
          )}
          {yazilir && !turetildi && !otomatikKar && !altMi && l.kind === "amount" && (
            <button type="button" onClick={() => setEkle({ grup: l.group_code, ust: kod, ad: "", tur: "amount", oran: "" })}
              className="text-emniyet-400 hover:underline">+ Alt</button>
          )}
        </div>
      </div>
    );
  }

  const dilim = GRUPLAR
    .map(([kod]) => ({ kod, ad: KISA[kod], value: hesap.grup[kod] ?? 0 }))
    .filter((d) => d.value > 0);

  return (
    <div className="p-6 space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-beton-100">Proje Bütçesi</h1>
          <p className="text-sm text-beton-400">
            {data.is_template
              ? "Henüz bütçe kaydedilmedi. Şablonu düzenleyin, kalem ekleyip silin, sonra başlangıç bütçesini kaydedin."
              : `Güncel: ${data.revision_no === 0 ? "Başlangıç bütçesi" : `Revizyon ${data.revision_no}`} — ${data.reason || "gerekçe yok"}`}
          </p>
        </div>
        <div className="text-right">
          <div className="text-xs text-beton-400">Teklif genel toplamı (KDV hariç)</div>
          <div className="text-2xl font-semibold text-beton-100" data-testid="grand-total">
            {para(hesap.toplam)} TL
          </div>
          <div className="text-xs text-beton-500">Taban (A+B+C+P): {para(hesap.ara)} TL</div>
        </div>
      </div>

      <nav className="flex gap-5 border-b border-beton-800">
        {SEKMELER.map(([k, ad]) => (
          <button key={k} type="button" onClick={() => setSekme(k)}
            className={`-mb-px border-b-2 pb-2 text-sm ${sekme === k ? "border-emniyet-500 font-semibold text-beton-100" : "border-transparent text-beton-400"}`}>
            {ad}
          </button>
        ))}
      </nav>

      {/* Neyin görüldüğü/düzenlendiği her sekmede yazar. */}
      <div className={`rounded-lg border px-4 py-3 space-y-2 ${duzen ? "border-emniyet-500/50 bg-emniyet-500/10" : "border-beton-800 bg-beton-900"}`} data-testid="duzen-seridi">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="text-sm text-beton-200">
            {duzen === "taslak" ? (
              <>Düzenlenen: <b>{acik?.name ?? "Yeni taslak (kaydedilmedi)"}</b><span className="text-beton-400"> · onaylı bütçe değişmez</span></>
            ) : duzen === "revizyon" ? (
              <>Düzenlenen: <b>Onaylı bütçenin yeni revizyonu</b></>
            ) : revizyonVar ? (
              <>Görüntülenen: <b>Onaylı bütçe</b><span className="text-beton-400"> · düzenlemeye kapalı</span></>
            ) : (
              <>Düzenlenen: <b>Başlangıç bütçesi</b><span className="text-beton-400"> · henüz onaylanmadı</span></>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {duzen !== "revizyon" && can("budget.edit") && (duzen === "taslak" || !revizyonVar) && (
              <>
                <input className={inputCls.replace("text-right", "text-left").replace("w-full", "w-56")} aria-label="Taslak adı"
                  placeholder="Taslak adı (boşsa numaralanır)" value={taslakAdi} onChange={(e) => setTaslakAdi(e.target.value)} />
                <button type="button" disabled={busy} onClick={() => taslakKaydet(!acik)}
                  className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-200 disabled:opacity-50">
                  {acik ? "Taslağı güncelle" : "Taslak olarak kaydet"}
                </button>
                {acik && (
                  <button type="button" disabled={busy} onClick={() => taslakKaydet(true)}
                    className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-200 disabled:opacity-50">
                    Kopya olarak kaydet
                  </button>
                )}
              </>
            )}
            {canEdit && yazilir && duzen !== "revizyon" && (
              <button type="button" disabled={busy} onClick={kaydet}
                className="rounded-md bg-emniyet-600 px-3 py-1.5 text-sm font-medium text-white disabled:opacity-50">
                {revizyonVar ? "Onaya al" : "Başlangıç bütçesini kaydet"}
              </button>
            )}
            {!duzen && revizyonVar && canEdit && (
              <button type="button" onClick={revizeEt} className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-200">Revize et</button>
            )}
            {!duzen && can("budget.edit") && (
              <button type="button" onClick={yeniTaslak} className="rounded-md border border-beton-700 px-3 py-1.5 text-sm text-beton-200">+ Yeni taslak</button>
            )}
            {duzen && (
              <button type="button" onClick={() => kapat()} className="px-2 py-1.5 text-sm text-beton-400 hover:text-beton-100">Kapat</button>
            )}
          </div>
        </div>
        {duzen === "revizyon" && (
          <div className="flex flex-wrap items-center gap-2">
            <input className={`${inputCls.replace("text-right", "text-left").replace("w-full", "flex-1")} min-w-64`} value={reason}
              aria-label="Revizyon gerekçesi" onChange={(e) => setReason(e.target.value)} placeholder="Revizyon gerekçesi (zorunlu)" />
            <button type="button" disabled={busy} onClick={kaydet}
              className="rounded-md bg-emniyet-600 px-3 py-1.5 text-sm font-medium text-white disabled:opacity-50">Revizyonu kaydet</button>
          </div>
        )}
        {fiyatlar && duzen && revizyonVar && (
          <p className="text-xs text-beton-300">
            Direkt maliyet: bu bütçede {para(hesap.grup.A ?? 0)} TL, onaylıda {para(data.summary.direct)} TL.
            Bir disiplinin tüm kalemleri fiyatlanana kadar o disiplinde girili tutar kalır.
          </p>
        )}
        {eff.dusenAltKalem > 0 && duzen && (
          <p className="text-xs text-beton-400">Kalemlerden hesaplanan disiplinlerin {eff.dusenAltKalem} alt kalemi bu bütçede yer almaz.</p>
        )}
        {bilgi && <p className="text-sm text-beton-300">{bilgi}</p>}
        {err && <p className="text-sm text-red-400">{err}</p>}
      </div>

      {sekme === "karsilastirma" && taslaklar && (
        <ButceTaslaklari veri={taslaklar} onayli={revizyonVar ? data.summary : null}
          kesif={sumMoney(kalemler.map((k) => lineTotal(k.miktar, k.birim_fiyat)))} acikId={acik?.id ?? null}
          duzenler={can("budget.edit")} onAc={taslagiAc} onSil={taslakSil} onYeni={yeniTaslak} />
      )}

      {sekme === "direkt" && (kalemler.length === 0 ? (
        <p className="text-sm text-beton-400">Projede keşif kalemi yok; disiplin tutarlarını aşağıda elle girin.</p>
      ) : (
        <>
          {!fiyatlar && yazilir && (
            <div className="flex flex-wrap items-center gap-3 text-sm text-beton-400">
              <span>Bu bütçe disiplin toplamlarıyla girilmiş.</span>
              <button type="button" onClick={() => setFiyatlar(fiyatlariDoldur(kalemler, data.item_prices))}
                className="rounded-md border border-beton-700 px-3 py-1.5 text-beton-200">
                Kalem bazında fiyatla
              </button>
            </div>
          )}
          {kalemler.some((k) => k.para_birimi !== "TRY") && (
            <p className="text-sm text-amber-400">Keşifte TL dışında fiyatlı kalem var; tutarlar kura çevrilmeden toplanır.</p>
          )}
          <KalemTablosu kalemler={kalemler}
            sutunlar={[
              ...(revizyonVar ? [{ ad: "Onaylı", fiyatlar: data.item_prices }] : []),
              ...(taslaklar?.drafts ?? []).filter((t) => t.id !== acik?.id)
                .map((t) => ({ ad: t.name, fiyatlar: (t as { item_prices?: KayitliFiyatlar }).item_prices })),
            ]}
            duzenlenen={fiyatlar && (duzen || !revizyonVar) ? {
              ad: duzen === "revizyon" ? "Yeni revizyon" : acik?.name ?? "Yeni taslak",
              fiyatlar, oku: fiyatOku,
              yaz: yazilir ? (id, v) => setFiyatlar((f) => ({ ...f, [id]: v })) : undefined,
            } : null}
          />
        </>
      ))}

      {sekme !== "karsilastirma" && GRUPLAR.filter(([kod]) => (sekme === "direkt") === (kod === "A")).map(([kod, baslik]) => {
        const ustSatirlar = eff.satirlar.filter((l) => l.group_code === kod && !l.parent_code);
        return (
          <section key={kod} className="rounded-lg border border-beton-800 bg-beton-900">
            <header className="flex items-center justify-between gap-4 px-4 py-2 border-b border-beton-800">
              <span className="text-sm font-semibold text-beton-200">{baslik}</span>
              <span className="text-sm font-semibold text-beton-100 tabular-nums" data-testid={`grup-toplam-${kod}`}>
                {para(hesap.grup[kod] ?? 0)} TL
              </span>
            </header>
            <div className="divide-y divide-beton-800">
              {ustSatirlar.map((l) => (
                <Fragment key={l.line_code}>
                  {satirGoster(l, false)}
                  {eff.satirlar.filter((c) => c.parent_code === l.line_code).map((c) => (
                    <Fragment key={c.line_code}>{satirGoster(c, true)}</Fragment>
                  ))}
                  {ekleFormu(l.line_code, kod)}
                </Fragment>
              ))}
              {yazilir && !(ekle && ekle.grup === kod && ekle.ust === "") && (
                <div className="px-4 py-2">
                  <button type="button" onClick={() => setEkle({ grup: kod, ust: "", ad: "", tur: "amount", oran: "" })}
                    className="text-xs text-emniyet-400 hover:underline">+ Kalem ekle</button>
                </div>
              )}
              {ekleFormu("", kod)}
            </div>
          </section>
        );
      })}

      {sekme === "endirekt" && yazilir && can("budget.view") && (
        <EndirekttenAl projectId={current.id} satirlar={draft}
          onAl={(t) => setAmounts((a) => ({ ...a, ...Object.fromEntries(Object.entries(t).map(([k, v]) => [k, amountToInput(v)])) }))} />
      )}

      {sekme === "karsilastirma" && (
        <>
      <section className="rounded-lg border border-beton-800 bg-beton-900">
        <header className="px-4 py-2 border-b border-beton-800 text-sm font-semibold text-beton-200">Revizyon geçmişi</header>
        {gecmis.length === 0 ? (
          <p className="px-4 py-3 text-sm text-beton-400">Henüz kayıtlı revizyon yok.</p>
        ) : (
          <div className="divide-y divide-beton-800">
            {gecmis.map((g) => (
              <div key={g.revision_no} className="grid grid-cols-12 gap-3 px-4 py-2 text-sm text-beton-300">
                <div className="col-span-2">{g.revision_no === 0 ? "Başlangıç" : `Revizyon ${g.revision_no}`}</div>
                <div className="col-span-2 text-beton-500">{para(g.summary.grand_total)} TL</div>
                <div className="col-span-6">{g.reason || "—"}</div>
                <div className="col-span-2 text-right text-beton-400">{new Date(g.created_at).toLocaleDateString("tr-TR")}</div>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="rounded-lg border border-beton-800 bg-beton-900 p-4 space-y-4">
        <header className="text-sm font-semibold text-beton-200">Ana grup dağılımı</header>
        {dilim.length === 0 ? (
          <p className="text-sm text-beton-400">Dağılımı görmek için kalem tutarı girin.</p>
        ) : (
          <div className="grid gap-6 md:grid-cols-2 items-center">
            <div className="h-72" data-testid="grup-pasta">
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie data={dilim} dataKey="value" nameKey="ad" innerRadius={70} outerRadius={110}
                    paddingAngle={2} stroke="none">
                    {dilim.map((d) => <Cell key={d.kod} fill={RENK[d.kod]} />)}
                  </Pie>
                  <Tooltip
                    formatter={(v) => `${para(Number(v))} TL`}
                    contentStyle={{ background: "#1a1a1a", border: "1px solid #333", fontSize: 12 }}
                  />
                </PieChart>
              </ResponsiveContainer>
            </div>
            <ul className="space-y-2">
              {dilim.map((d) => (
                <li key={d.kod} className="flex items-center gap-3 text-sm">
                  <span className="h-3 w-3 shrink-0 rounded-sm" style={{ background: RENK[d.kod] }} />
                  <span className="flex-1 text-beton-300">{d.kod} · {d.ad}</span>
                  <span className="w-16 text-right text-beton-400 tabular-nums">
                    %{hesap.toplam > 0 ? ((d.value / hesap.toplam) * 100).toFixed(1).replace(".", ",") : "0"}
                  </span>
                  <span className="w-36 text-right text-beton-100 tabular-nums">{para(d.value)} TL</span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
        </>
      )}
    </div>
  );
}
