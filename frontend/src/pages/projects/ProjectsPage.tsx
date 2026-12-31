import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { api, RequestError } from "../../api/client";
import LocationFields, { type Konum } from "../../components/LocationFields";
import MoneyInput from "../../components/MoneyInput";
import TaxFields, { BOS_VERGI, vergiGovdesi, type Vergi } from "../../components/TaxFields";
import { TURKIYE } from "../../lib/countries";
import { konumMetni } from "../../lib/konum";
import { trToNumber } from "../../lib/money";
import { useAuth } from "../../auth/AuthContext";
import { useProjects, type Project } from "../ProjectContext";

const STATUS_LABEL: Record<string, string> = {
  Planning: "Planlama",
  Active: "Aktif",
  OnHold: "Beklemede",
  Closed: "Kapandı",
  Archived: "Arşiv",
};

// Satınalma taleplerindeki rozet deseniyle aynı (bkz. PR_STATUS_STYLE,
// PurchaseRequestsPage.tsx) — statü rengiyle anında ayırt edilsin.
const STATUS_STYLE: Record<string, string> = {
  Planning: "bg-blue-500/15 text-blue-300 border-blue-500/40",
  Active: "bg-green-500/15 text-green-300 border-green-500/40",
  OnHold: "bg-amber-500/15 text-amber-300 border-amber-500/40",
  Closed: "bg-beton-800 text-beton-200 border-beton-700",
  Archived: "bg-beton-800 text-beton-200 border-beton-700",
};

// Proje kendi vurgu rengini (accent_color) tanımlamamışsa, her proje yine de
// kendi çerçevesiyle ayırt edilsin diye sırayla dönen bir palet kullanılır
// (Proje Keşfi'ndeki disiplin renkleriyle aynı ruhta).
const FALLBACK_PALETTE = ["#3b82f6", "#f97316", "#06b6d4", "#f43f5e", "#10b981", "#eab308", "#22c55e", "#8b5cf6"];
function projectAccent(p: Project, idx: number): string {
  return p.accent_color || FALLBACK_PALETTE[idx % FALLBACK_PALETTE.length];
}

function fmtDate(s?: string) {
  if (!s) return "—";
  const [y, m, d] = s.slice(0, 10).split("-");
  if (!y || !m || !d) return "—";
  return `${d}.${m}.${y}`;
}

export default function ProjectsPage() {
  const { projects, loading, reload, select } = useProjects();
  const { can } = useAuth();
  const [showNew, setShowNew] = useState(false);
  const nav = useNavigate();

  function open(p: Project) {
    select(p.id);
    nav(`/projects/${p.id}`);
  }

  return (
    <div>
      <div className="flex items-center gap-3">
        <h1 className="font-display text-2xl font-bold tracking-tight text-beton-100">Projeler</h1>
        {can("projects.create") && (
          <button
            onClick={() => setShowNew((v) => !v)}
            className="ml-auto rounded-md bg-emniyet-500 hover:bg-emniyet-600 text-white-solid font-semibold px-3 py-1.5 text-sm transition"
          >
            {showNew ? "Kapat" : "Yeni proje"}
          </button>
        )}
      </div>

      {showNew && (
        <NewProjectForm
          onCreated={async (id) => {
            setShowNew(false);
            await reload();
            select(id);
            nav(`/projects/${id}`);
          }}
        />
      )}

      <div className="mt-4">
        {/* Başlık satırı — sütun etiketleri, tablo semantiğini korur */}
        <div className="hidden sm:grid grid-cols-[70px_2fr_1.3fr_75px_75px_100px] gap-3 px-4 py-1.5 text-xs font-medium text-beton-500 uppercase tracking-wide">
          <span>Kod</span>
          <span>Proje</span>
          <span>İşveren</span>
          <span>Başlangıç</span>
          <span>Planlanan Bitiş</span>
          <span>Statü</span>
        </div>

        {loading ? (
          <p className="px-4 py-6 text-center text-beton-400 text-sm">Yükleniyor…</p>
        ) : projects.length === 0 ? (
          <p className="px-4 py-6 text-center text-beton-400 text-sm">Henüz proje yok.</p>
        ) : (
          <div className="flex flex-col gap-2.5">
            {projects.map((p, i) => {
              const accent = projectAccent(p, i);
              return (
                <div
                  key={p.id}
                  onClick={() => open(p)}
                  className="grid grid-cols-1 sm:grid-cols-[70px_2fr_1.3fr_75px_75px_100px] gap-1.5 sm:gap-3
                             items-center rounded-lg border-l-4 border cursor-pointer px-4 py-3
                             bg-beton-900 hover:brightness-110 transition"
                  style={{ borderLeftColor: accent, borderColor: `${accent}33` }}
                >
                  <span className="font-mono text-xs text-beton-300 truncate min-w-0">{p.code}</span>
                  <span className="text-beton-100 font-medium truncate min-w-0" title={p.name}>{p.name}</span>
                  <span className="text-beton-400 text-sm truncate min-w-0" title={p.client_name}>{p.client_name || "—"}</span>
                  <span className="text-beton-400 text-xs tabular-nums whitespace-nowrap">{fmtDate(p.start_date)}</span>
                  <span className="text-beton-400 text-xs tabular-nums whitespace-nowrap">{fmtDate(p.end_date)}</span>
                  <span>
                    <span className={`text-xs font-medium px-2 py-0.5 rounded-full border ${STATUS_STYLE[p.status] ?? STATUS_STYLE.Closed}`}>
                      {STATUS_LABEL[p.status] ?? p.status}
                    </span>
                  </span>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

const PARA_BIRIMLERI = ["TRY", "EUR", "USD"];

const inputCls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500";

function NewProjectForm({ onCreated }: { onCreated: (id: string) => void }) {
  const [f, setF] = useState({ code: "", name: "", client_name: "", contractor_name: "", currency: "TRY" });
  const [konum, setKonum] = useState<Konum>({ ulke: TURKIYE, il: "", ilce: "" });
  // Tutar alanları binlik ayraçlı metin olarak tutulur; boşsa gönderilmez.
  const [amounts, setAmounts] = useState({ contract_amount: "", budget_total: "" });
  const [kesinOran, setKesinOran] = useState("");
  const [vergi, setVergi] = useState<Vergi>(BOS_VERGI);
  // Vergi alanlarına hiç dokunulmadıysa Ana Sözleşme kaydı açılmaz.
  const [vergiDegisti, setVergiDegisti] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit() {
    setErr(null);
    const oran = trToNumber(kesinOran);
    if (!kesinOran.trim() || !(oran > 0 && oran <= 100)) {
      setErr("Kesin teminat oranı zorunlu (0 ile 100 arasında, %).");
      return;
    }
    setBusy(true);
    try {
      const body: Record<string, unknown> = {
        ...f,
        ulke: konum.ulke,
        il: konum.il.trim(),
        ilce: konum.ilce,
        location: konumMetni(konum.ulke, konum.il.trim(), konum.ilce),
      };
      if (amounts.contract_amount !== "") body.contract_amount = trToNumber(amounts.contract_amount);
      body.kesin_teminat_orani = oran;
      if (amounts.budget_total !== "") body.budget_total = trToNumber(amounts.budget_total);
      if (vergiDegisti) body.vergi = vergiGovdesi(vergi);
      const res = await api<{ project: Project }>("/projects", { method: "POST", body });
      onCreated(res.project.id);
    } catch (e) {
      setErr(e instanceof RequestError && e.api?.details
        ? `Oluşturulamadı — ${Object.entries(e.api.details as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join(", ")}`
        : "Oluşturulamadı — kodun benzersiz olduğundan emin olun.");
    } finally {
      setBusy(false);
    }
  }

  const fields: [keyof typeof f, string][] = [
    ["code", "Proje kodu"],
    ["name", "Proje adı"],
    ["client_name", "İşveren"],
    ["contractor_name", "Yüklenici (müteahhit firma) *"],
  ];

  return (
    <div className="mt-4 rounded-lg border border-beton-800 bg-beton-900 p-4 grid gap-3 sm:grid-cols-2">
      {fields.map(([k, label]) => (
        <div key={k}>
          <label className="block text-xs text-beton-400 mb-1">{label}</label>
          <input data-testid={k} value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} className={inputCls} />
        </div>
      ))}
      <LocationFields value={konum} onChange={setKonum} />
      <div>
        <label className="block text-xs text-beton-400 mb-1">Sözleşme para birimi</label>
        <select data-testid="currency" value={f.currency} onChange={(e) => setF({ ...f, currency: e.target.value })} className={inputCls}>
          {PARA_BIRIMLERI.map((c) => <option key={c} value={c}>{c}</option>)}
        </select>
      </div>
      <div>
        <label className="block text-xs text-beton-400 mb-1">Sözleşme bedeli</label>
        <MoneyInput testId="contract_amount" className={inputCls} value={amounts.contract_amount}
          onChange={(v) => setAmounts((a) => ({ ...a, contract_amount: v }))} />
      </div>
      <div>
        <label className="block text-xs text-beton-400 mb-1">Kesin teminat oranı (%) *</label>
        <input data-testid="kesin_teminat_orani" className={inputCls} inputMode="decimal" value={kesinOran}
          onChange={(e) => setKesinOran(e.target.value)} placeholder="ör. 6" />
      </div>
      <div>
        <label className="block text-xs text-beton-400 mb-1">Yapım bütçesi</label>
        <MoneyInput testId="budget_total" className={inputCls} value={amounts.budget_total}
          onChange={(v) => setAmounts((a) => ({ ...a, budget_total: v }))} />
      </div>
      <TaxFields value={vergi} onChange={(v) => { setVergi(v); setVergiDegisti(true); }} />
      {err && <p className="sm:col-span-2 text-sm text-red-400">{err}</p>}
      <div className="sm:col-span-2">
        <button
          onClick={submit}
          disabled={busy}
          className="rounded-md bg-emniyet-500 hover:bg-emniyet-600 disabled:opacity-60 text-white-solid font-semibold px-4 py-1.5 text-sm transition"
        >
          {busy ? "Kaydediliyor…" : "Oluştur"}
        </button>
      </div>
    </div>
  );
}
