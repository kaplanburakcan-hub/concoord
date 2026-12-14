// KDV / Stopaj / Damga Vergisi oranları ve muafiyetleri. Değerler Ana Sözleşme
// kaydında tutulur; İdari Hakediş varsayılan oranlarını oradan alır.
export type Vergi = {
  kdv_pct: string; stopaj_pct: string; damga_pct: string;
  kdv_muaf: boolean; stopaj_muaf: boolean; damga_muaf: boolean;
  muafiyet_aciklama: string;
};

export const BOS_VERGI: Vergi = {
  kdv_pct: "20", stopaj_pct: "", damga_pct: "",
  kdv_muaf: false, stopaj_muaf: false, damga_muaf: false,
  muafiyet_aciklama: "",
};

const pct = (s: string) => Number(s.replace(",", ".")) || 0;

export function vergiGovdesi(v: Vergi) {
  return {
    kdv_pct: v.kdv_muaf ? 0 : pct(v.kdv_pct),
    stopaj_pct: v.stopaj_muaf ? 0 : pct(v.stopaj_pct),
    damga_pct: v.damga_muaf ? 0 : pct(v.damga_pct),
    kdv_muaf: v.kdv_muaf, stopaj_muaf: v.stopaj_muaf, damga_muaf: v.damga_muaf,
    muafiyet_aciklama: v.muafiyet_aciklama.trim(),
  };
}

const ALANLAR = [
  { pct: "kdv_pct", muaf: "kdv_muaf", ad: "KDV", ipucu: "Hakediş tutarına eklenir" },
  { pct: "stopaj_pct", muaf: "stopaj_muaf", ad: "Stopaj", ipucu: "Yıllara sari işlerde gelir/kurumlar vergisi kesintisi" },
  { pct: "damga_pct", muaf: "damga_muaf", ad: "Damga Vergisi", ipucu: "Binde 9,48 = %0,948" },
] as const;

export default function TaxFields({ value, onChange, disabled }: {
  value: Vergi; onChange: (v: Vergi) => void; disabled?: boolean;
}) {
  const herhangiMuaf = value.kdv_muaf || value.stopaj_muaf || value.damga_muaf;
  return (
    <div className="sm:col-span-2 rounded-md border border-beton-800 p-3">
      <p className="text-xs font-semibold text-beton-300 mb-2">Vergiler ve muafiyetler</p>
      <div className="grid gap-3 sm:grid-cols-3">
        {ALANLAR.map((a) => (
          <div key={a.pct}>
            <label className="block text-xs text-beton-400 mb-1">{a.ad} (%)</label>
            <input
              data-testid={a.pct}
              inputMode="decimal"
              disabled={disabled || value[a.muaf]}
              value={value[a.muaf] ? "0" : value[a.pct]}
              onChange={(e) => onChange({ ...value, [a.pct]: e.target.value.replace(/[^\d.,]/g, "") })}
              className="w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500 disabled:opacity-60"
            />
            <label className="mt-1.5 flex items-center gap-1.5 text-xs text-beton-300">
              <input data-testid={a.muaf} type="checkbox" disabled={disabled} checked={value[a.muaf]}
                onChange={(e) => onChange({ ...value, [a.muaf]: e.target.checked })} />
              {a.ad} muafiyeti var
            </label>
            <p className="mt-0.5 text-[11px] text-beton-500">{a.ipucu}</p>
          </div>
        ))}
      </div>
      {herhangiMuaf && (
        <div className="mt-2">
          <label className="block text-xs text-beton-400 mb-1">Muafiyet dayanağı / açıklaması</label>
          <input
            data-testid="muafiyet_aciklama"
            disabled={disabled}
            value={value.muafiyet_aciklama}
            maxLength={500}
            placeholder="Örn: kanun maddesi, teşvik belgesi no"
            onChange={(e) => onChange({ ...value, muafiyet_aciklama: e.target.value })}
            className="w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500"
          />
        </div>
      )}
    </div>
  );
}
