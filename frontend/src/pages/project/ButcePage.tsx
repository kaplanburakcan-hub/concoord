import { useEffect, useMemo, useState } from "react";
import { api, RequestError } from "../../api/client";
import { useAuth } from "../../auth/AuthContext";
import { useProjects } from "../../projects/ProjectContext";
import MoneyInput from "../../components/MoneyInput";
import OranInput from "../../components/OranInput";
import { amountToInput, trToNumber } from "../../lib/money";

type Line = {
  group_code: string;
  line_code: string;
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
};

type RevisionRow = { revision_no: number; reason: string; created_at: string; summary: Summary };

const GRUPLAR: [string, string][] = [
  ["A", "A — Direkt maliyetler (disiplin bazında)"],
  ["B", "B — Şantiye endirekt giderleri"],
  ["C", "C — Merkez ofis ve finansman"],
  ["D", "D — Kanuni, sözleşmesel ve sigorta giderleri"],
  ["E", "E — Risk ve rezervler"],
  ["P", "P — Provizyonel kalemler (ayrı satır)"],
  ["F", "F — Yönetim rezervi"],
  ["G", "G — Müteahhit karı (ara toplam üzerinden)"],
];

const inputCls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500 text-right";

const para = (v: number) => v.toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

// Sunucudaki hesapla aynı mantık — yalnızca canlı önizleme için; kaydı sunucu yeniden hesaplar.
function canliOzet(lines: Line[], rates: Record<string, string>, amounts: Record<string, string>) {
  const tutar = (l: Line) => (l.kind === "amount" ? trToNumber(amounts[l.line_code] ?? "") || 0 : 0);
  const ara = lines.filter((l) => ["A", "B", "C"].includes(l.group_code)).reduce((s, l) => s + tutar(l), 0);
  const tut = (l: Line) => {
    if (l.kind === "amount") return tutar(l);
    const oran = parseFloat((rates[l.line_code] ?? "0").replace(",", ".")) || 0;
    return (ara * oran) / 100;
  };
  const grup = (g: string) => lines.filter((l) => l.group_code === g).reduce((s, l) => s + tut(l), 0);
  const toplam = ara + grup("D") + grup("E") + grup("P") + grup("F") + grup("G");
  return { ara, toplam };
}

export default function ButcePage() {
  const { current } = useProjects();
  const { can } = useAuth();
  const pid = current?.id;
  const canEdit = can("projects.edit");

  const [data, setData] = useState<Current | null>(null);
  const [gecmis, setGecmis] = useState<RevisionRow[]>([]);
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [rates, setRates] = useState<Record<string, string>>({});
  const [names, setNames] = useState<Record<string, string>>({});
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [reason, setReason] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadErr, setLoadErr] = useState<string | null>(null);

  function fillFrom(d: Current) {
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
    setAmounts(a); setRates(r); setNames(n); setNotes(no);
  }

  async function load() {
    if (!pid) return;
    setLoadErr(null);
    try {
      const [d, g] = await Promise.all([
        api<Current>(`/projects/${pid}/budget`),
        api<{ revisions: RevisionRow[] }>(`/projects/${pid}/budget/revisions`),
      ]);
      setData(d);
      fillFrom(d);
      setGecmis(g.revisions);
      setReason("");
    } catch (e) {
      setLoadErr(e instanceof RequestError ? e.message : "Bütçe yüklenemedi.");
    }
  }

  useEffect(() => { load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [pid]);

  const lines = data?.lines ?? [];
  const onizleme = useMemo(() => canliOzet(lines, rates, amounts), [lines, rates, amounts]);

  async function kaydet() {
    if (!pid || !data) return;
    setErr(null);
    setBusy(true);
    try {
      const body = {
        reason,
        lines: lines.map((l) => ({
          group_code: l.group_code,
          line_code: l.line_code,
          name: names[l.line_code] ?? l.name,
          kind: l.kind,
          rate_pct: l.kind === "percent" ? parseFloat((rates[l.line_code] ?? "0").replace(",", ".")) || 0 : null,
          amount: l.kind === "amount" ? trToNumber(amounts[l.line_code] ?? "") || 0 : 0,
          note: notes[l.line_code] ?? "",
        })),
      };
      await api(`/projects/${pid}/budget/revisions`, { method: "POST", body });
      await load();
    } catch (e) {
      setErr(e instanceof RequestError && e.api?.details
        ? Object.entries(e.api.details as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join(", ")
        : "Bütçe kaydedilemedi.");
    } finally {
      setBusy(false);
    }
  }

  if (!current) return <p className="p-6 text-beton-400">Önce bir proje seçin.</p>;
  if (loadErr) return <p className="p-6 text-red-400">{loadErr}</p>;
  if (!data) return <p className="p-6 text-beton-400">Yükleniyor…</p>;

  const revizyonVar = !data.is_template;

  return (
    <div className="p-6 space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-beton-100">Proje Bütçesi</h1>
          <p className="text-sm text-beton-400">
            {data.is_template
              ? "Henüz bütçe kaydedilmedi. Aşağıdaki şablonu doldurup başlangıç bütçesini kaydedin."
              : `Güncel: ${data.revision_no === 0 ? "Başlangıç bütçesi" : `Revizyon ${data.revision_no}`} — ${data.reason || "gerekçe yok"}`}
          </p>
        </div>
        <div className="text-right">
          <div className="text-xs text-beton-400">Teklif genel toplamı (KDV hariç)</div>
          <div className="text-2xl font-semibold text-beton-100" data-testid="grand-total">
            {para(onizleme.toplam)} TL
          </div>
          <div className="text-xs text-beton-500">Ara toplam (A+B+C): {para(onizleme.ara)} TL</div>
        </div>
      </div>

      {GRUPLAR.map(([kod, baslik]) => {
        const grup = lines.filter((l) => l.group_code === kod);
        return (
          <section key={kod} className="rounded-lg border border-beton-800 bg-beton-900">
            <header className="px-4 py-2 border-b border-beton-800 text-sm font-semibold text-beton-200">{baslik}</header>
            <div className="divide-y divide-beton-800">
              {grup.map((l) => {
                const girilmedi = l.kind === "amount" && !trToNumber(amounts[l.line_code] ?? "");
                const tutar = l.kind === "amount"
                  ? trToNumber(amounts[l.line_code] ?? "") || 0
                  : (onizleme.ara * (parseFloat((rates[l.line_code] ?? "0").replace(",", ".")) || 0)) / 100;
                return (
                  <div key={l.line_code} className="grid grid-cols-12 gap-3 items-center px-4 py-2">
                    <div className="col-span-5 text-sm text-beton-300 flex items-center gap-2">
                      <span className="text-beton-500 text-xs w-7">{l.line_code}</span>
                      {kod === "P" && canEdit ? (
                        <input className={inputCls.replace("text-right", "text-left")} value={names[l.line_code] ?? ""}
                          onChange={(e) => setNames({ ...names, [l.line_code]: e.target.value })} />
                      ) : (
                        <span>{names[l.line_code] ?? l.name}</span>
                      )}
                      {girilmedi && <span className="text-[10px] rounded bg-amber-500/15 text-amber-400 px-1.5 py-0.5">girilmedi</span>}
                    </div>
                    <div className="col-span-3">
                      {l.kind === "percent" ? (
                        <OranInput className={inputCls} value={rates[l.line_code] ?? ""} disabled={!canEdit}
                          onChange={(v) => setRates({ ...rates, [l.line_code]: v })} />
                      ) : (
                        <MoneyInput className={inputCls} value={amounts[l.line_code] ?? ""} testId={l.line_code}
                          onChange={(v) => setAmounts({ ...amounts, [l.line_code]: v })} />
                      )}
                    </div>
                    <div className="col-span-2 text-right text-sm text-beton-200">{para(tutar)} TL</div>
                    <input className={`${inputCls.replace("text-right", "text-left")} col-span-2`} placeholder="Not"
                      value={notes[l.line_code] ?? ""} disabled={!canEdit}
                      onChange={(e) => setNotes({ ...notes, [l.line_code]: e.target.value })} />
                  </div>
                );
              })}
            </div>
          </section>
        );
      })}

      {canEdit && (
        <section className="rounded-lg border border-beton-800 bg-beton-900 p-4 space-y-3">
          {revizyonVar && (
            <div>
              <label className="block text-xs text-beton-400 mb-1">Revizyon gerekçesi *</label>
              <input className={inputCls.replace("text-right", "text-left")} value={reason}
                onChange={(e) => setReason(e.target.value)} placeholder="Örn. Sözleşme zeyli ile iş kalemi eklendi" />
            </div>
          )}
          {err && <p className="text-sm text-red-400">{err}</p>}
          <button type="button" disabled={busy} onClick={kaydet}
            className="rounded-md bg-emniyet-600 px-4 py-2 text-sm font-medium text-white disabled:opacity-50">
            {revizyonVar ? "Yeni revizyon kaydet" : "Başlangıç bütçesini kaydet"}
          </button>
        </section>
      )}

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
    </div>
  );
}
