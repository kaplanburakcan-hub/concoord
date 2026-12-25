// İş programı tablosunun seçmeli sütunları: Concoord alanları + yüklenen
// dosyada dolu olan alanlar. Seçim proje bazında tarayıcıda saklanır.
import { useEffect, useMemo, useState, type ReactNode } from "react";

export type FileColumn = { key: string; label: string; type: string };
export type Assignment = {
  resource?: string; type?: string; units?: number; work_hours?: number; cost?: number;
};
export type ColumnItem = {
  id: string; wbs_code: string;
  planned_start: string | null; planned_finish: string | null;
  actual_start: string | null; actual_finish: string | null;
  duration_days: number | null; crew_size: number | null;
  quantity: number | null; unit: string | null; weight: number;
  attributes: Record<string, unknown> | null; assignments: Assignment[] | null;
};

export type Column<T> = {
  key: string; label: string; group: "Genel" | "Dosyadan"; render: (it: T) => ReactNode;
};

const num = (v: number) => v.toLocaleString("tr-TR", { maximumFractionDigits: 2 });

// Dosya formatlarının İngilizce alan adlarından sık görülenler.
const trLabels: Record<string, string> = {
  "Baseline Start": "Baseline başlangıç", "Baseline Finish": "Baseline bitiş", "Baseline Duration": "Baseline süre",
  "Start": "Program başlangıç", "Finish": "Program bitiş", "Duration": "Süre (dosya)",
  "Remaining Duration": "Kalan süre", "Planned Duration": "Planlanan süre", "% Complete": "Tamamlanma %",
  "Cost": "Maliyet (dosya)", "Work": "Adam-saat (dosya)", "Total Slack": "Toplam bolluk", "Free Slack": "Serbest bolluk",
  "Critical": "Kritik", "Notes": "Notlar", "Constraint Type": "Kısıt türü", "Constraint Date": "Kısıt tarihi",
  "Deadline": "Son tarih", "Priority": "Öncelik", "Activity ID": "Aktivite kodu", "Activity Type": "Aktivite türü",
  "Activity Status": "Aktivite durumu", "Early Start": "Erken başlangıç", "Early Finish": "Erken bitiş",
  "Late Start": "Geç başlangıç", "Late Finish": "Geç bitiş", "Resource Names": "Kaynak adları (dosya)",
};

export function formatValue(v: unknown, type: string): ReactNode {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "boolean") return v ? "Evet" : "—";
  if (typeof v === "number") {
    if (type === "hours") return `${num(v)}\u00a0sa`;
    if (type === "duration") return `${num(v)}\u00a0gün`;
    return num(v);
  }
  const s = String(v);
  return s.length > 80 ? <span title={s}>{s.slice(0, 80)}…</span> : s;
}

// Alt kalemi olan satırda değer yoksa alt kalemlerin toplamı.
function rollup<T extends ColumnItem>(byParent: Map<string, T[]>, key: string) {
  const memo = new Map<string, number>();
  const total = (it: T): number => {
    const hit = memo.get(it.id);
    if (hit !== undefined) return hit;
    const own = it.attributes?.[key];
    const v = typeof own === "number" && own > 0
      ? own
      : (byParent.get(it.id) ?? []).reduce((s, c) => s + total(c), 0);
    memo.set(it.id, v);
    return v;
  };
  return total;
}

export function buildColumns<T extends ColumnItem>(opts: {
  byParent: Map<string, T[]>; items: T[]; fileColumns: FileColumn[];
  deps: { predecessor_id: string; successor_id: string; dep_type: string; lag_days: number }[];
  base: Column<T>[];
}): Column<T>[] {
  const codeOf = new Map(opts.items.map((i) => [i.id, i.wbs_code]));
  const preds = new Map<string, string[]>();
  for (const d of opts.deps) {
    const lag = d.lag_days ? (d.lag_days > 0 ? `+${d.lag_days}` : `${d.lag_days}`) : "";
    const arr = preds.get(d.successor_id) ?? [];
    arr.push(`${codeOf.get(d.predecessor_id) ?? "?"} ${d.dep_type}${lag}`);
    preds.set(d.successor_id, arr);
  }
  const cost = rollup(opts.byParent, "_cost");
  const work = rollup(opts.byParent, "_work_hours");
  const text = (v: ReactNode) => v ?? "—";

  const extra: Column<T>[] = [
    { key: "duration", label: "Süre", group: "Genel", render: (i) => {
      const d = (i.attributes?._duration_days as number | undefined) ?? i.duration_days;
      return d === null || d === undefined ? "—" : `${num(d)}\u00a0gün`;
    } },
    { key: "preds", label: "Öncüller", group: "Genel", render: (i) => preds.get(i.id)?.join(", ") ?? "—" },
    { key: "cost", label: "Maliyet", group: "Genel", render: (i) => (cost(i) ? num(cost(i)) : "—") },
    { key: "work", label: "Adam-saat", group: "Genel", render: (i) => (work(i) ? num(work(i)) : "—") },
    { key: "resources", label: "Kaynaklar", group: "Genel", render: (i) => {
      if (!i.assignments?.length) return "—";
      return i.assignments.map((a, n) => (
        <span key={n} title={[a.type, a.units ? `birim ${num(a.units)}` : "", a.work_hours ? `${num(a.work_hours)} sa` : "", a.cost ? `maliyet ${num(a.cost)}` : ""].filter(Boolean).join(" · ")}>
          {n > 0 ? ", " : ""}{a.resource}
        </span>
      ));
    } },
    { key: "planned_start", label: "Planlanan başlangıç", group: "Genel", render: (i) => text(i.planned_start) },
    { key: "planned_finish", label: "Planlanan bitiş", group: "Genel", render: (i) => text(i.planned_finish) },
    { key: "actual_start", label: "Gerçekleşen başlangıç", group: "Genel", render: (i) => text(i.actual_start) },
    { key: "actual_finish", label: "Gerçekleşen bitiş", group: "Genel", render: (i) => text(i.actual_finish) },
    { key: "quantity", label: "Miktar", group: "Genel", render: (i) => (i.quantity ? `${num(i.quantity)} ${i.unit ?? ""}` : "—") },
    { key: "crew", label: "Ekip (kişi)", group: "Genel", render: (i) => text(i.crew_size) },
    { key: "weight", label: "Ağırlık", group: "Genel", render: (i) => (i.weight ? num(i.weight) : "—") },
  ];
  const fromFile: Column<T>[] = opts.fileColumns.map((c) => ({
    key: `file:${c.key}`, label: trLabels[c.label] ?? c.label, group: "Dosyadan",
    render: (i) => formatValue(i.attributes?.[c.key], c.type),
  }));
  return [...opts.base, ...extra, ...fromFile];
}

export function useColumnChoice<T extends ColumnItem>(projectId: string | undefined, items: T[], baseKeys: string[]) {
  const storageKey = `ipks.schedule.cols.${projectId ?? ""}`;
  const [saved, setSaved] = useState<string[] | null>(null);

  useEffect(() => {
    try {
      const raw = localStorage.getItem(storageKey);
      setSaved(raw ? (JSON.parse(raw) as string[]) : null);
    } catch {
      setSaved(null);
    }
  }, [storageKey]);

  // Seçim yapılmadıysa: temel sütunlar + verisi olan maliyet/adam-saat/kaynak.
  const defaults = useMemo(() => {
    const out = [...baseKeys];
    if (items.some((i) => i.attributes?._duration_days !== undefined || i.duration_days !== null)) out.push("duration");
    if (items.some((i) => i.attributes?._cost !== undefined)) out.push("cost");
    if (items.some((i) => i.attributes?._work_hours !== undefined)) out.push("work");
    if (items.some((i) => i.assignments?.length)) out.push("resources");
    return out;
  }, [items, baseKeys]);

  const visible = useMemo(() => new Set(saved ?? defaults), [saved, defaults]);

  function toggle(key: string) {
    const next = new Set(visible);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    setSaved([...next]);
    localStorage.setItem(storageKey, JSON.stringify([...next]));
  }
  function reset() {
    setSaved(null);
    localStorage.removeItem(storageKey);
  }
  return { visible, toggle, reset };
}

export function ColumnPicker<T>({ columns, visible, onToggle, onReset }: {
  columns: Column<T>[]; visible: Set<string>; onToggle: (key: string) => void; onReset: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const match = (c: Column<T>) => c.label.toLocaleLowerCase("tr").includes(q.toLocaleLowerCase("tr"));

  return (
    <div className="relative">
      <button
        onClick={() => setOpen((v) => !v)}
        className="rounded-md border border-beton-700 text-beton-200 hover:bg-beton-800 px-3 py-1.5 text-xs font-semibold transition"
      >
        Sütun Ekle / Çıkar
      </button>
      {open && (
        <>
          <div className="fixed inset-0 z-30" onClick={() => setOpen(false)} />
          <div className="absolute right-0 z-40 mt-1 w-72 max-h-96 overflow-y-auto rounded-lg border border-beton-700 bg-beton-900 p-2 shadow-xl">
            <input
              value={q} onChange={(e) => setQ(e.target.value)} placeholder="Sütun ara…"
              className="w-full rounded-md bg-beton-950 border border-beton-700 px-2 py-1 text-xs text-beton-100"
            />
            {(["Genel", "Dosyadan"] as const).map((g) => {
              const list = columns.filter((c) => c.group === g && match(c));
              if (!list.length) return null;
              return (
                <div key={g} className="mt-2">
                  <div className="px-1 text-[10px] font-semibold uppercase text-beton-500">{g}</div>
                  {list.map((c) => (
                    <label key={c.key} className="flex items-center gap-2 rounded px-1 py-1 text-xs text-beton-200 hover:bg-beton-800 cursor-pointer">
                      <input type="checkbox" checked={visible.has(c.key)} onChange={() => onToggle(c.key)} />
                      {c.label}
                    </label>
                  ))}
                </div>
              );
            })}
            <button onClick={onReset} className="mt-2 px-1 text-[11px] text-beton-400 underline">Varsayılana dön</button>
          </div>
        </>
      )}
    </div>
  );
}
