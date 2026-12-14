import { useEffect, useRef, useState } from "react";
import { ULKELER, ulkeKodu } from "../lib/countries";

// Windows'ta bayrak emojileri görünmediği için bayraklar küçük görsel olarak gelir.
export function Bayrak({ kod }: { kod: string | null }) {
  if (!kod) return <span className="inline-block w-5 shrink-0" />;
  return (
    <img
      src={`https://flagcdn.com/w40/${kod.toLowerCase()}.png`}
      alt=""
      loading="lazy"
      className="inline-block w-5 h-[14px] object-cover rounded-[2px] border border-beton-800 shrink-0"
    />
  );
}

// Bayraklı, aranabilir ülke listesi (<select> içinde görsel gösterilemiyor).
export default function CountrySelect({ value, onChange }: { value: string; onChange: (ad: string) => void }) {
  const [acik, setAcik] = useState(false);
  const [ara, setAra] = useState("");
  const kutu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!acik) return;
    const disari = (e: MouseEvent) => {
      if (!kutu.current?.contains(e.target as Node)) setAcik(false);
    };
    document.addEventListener("mousedown", disari);
    return () => document.removeEventListener("mousedown", disari);
  }, [acik]);

  const q = ara.trim().toLocaleLowerCase("tr");
  const liste = q ? ULKELER.filter((u) => u.ad.toLocaleLowerCase("tr").includes(q)) : ULKELER;

  function sec(ad: string) {
    onChange(ad);
    setAcik(false);
    setAra("");
  }

  return (
    <div ref={kutu} className="relative">
      <button
        type="button"
        data-testid="ulke-sec"
        aria-haspopup="listbox"
        aria-expanded={acik}
        onClick={() => setAcik((v) => !v)}
        className="w-full flex items-center gap-2 rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500"
      >
        <Bayrak kod={ulkeKodu(value)} />
        <span className="truncate">{value || "— Seçin —"}</span>
        <span className="ml-auto text-beton-500">▾</span>
      </button>
      {acik && (
        <div className="absolute z-30 mt-1 w-full rounded-md border border-beton-800 bg-beton-900 shadow-xl">
          <input
            autoFocus
            value={ara}
            placeholder="Ülke ara…"
            onChange={(e) => setAra(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") setAcik(false);
              if (e.key === "Enter") {
                e.preventDefault();
                if (liste[0]) sec(liste[0].ad);
              }
            }}
            className="w-full rounded-t-md bg-beton-950 border-b border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none"
          />
          <ul role="listbox" className="max-h-60 overflow-y-auto py-1">
            {liste.map((u) => (
              <li key={u.kod}>
                <button
                  type="button"
                  role="option"
                  aria-selected={u.ad === value}
                  onClick={() => sec(u.ad)}
                  className={`w-full flex items-center gap-2 px-3 py-1.5 text-sm text-left text-beton-200 hover:bg-beton-800 ${u.ad === value ? "bg-beton-800" : ""}`}
                >
                  <Bayrak kod={u.kod} />
                  {u.ad}
                </button>
              </li>
            ))}
            {liste.length === 0 && <li className="px-3 py-2 text-sm text-beton-500">Sonuç yok.</li>}
          </ul>
        </div>
      )}
    </div>
  );
}
