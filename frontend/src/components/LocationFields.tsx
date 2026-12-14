import CountrySelect from "./CountrySelect";
import { ILLER, ilceler } from "../lib/trGeo";
import { turkiyeMi } from "../lib/countries";

export type Konum = { ulke: string; il: string; ilce: string };

const cls =
  "w-full rounded-md bg-beton-950 border border-beton-800 px-3 py-1.5 text-sm text-beton-200 outline-none focus:border-emniyet-500 disabled:opacity-60";

// Ülke → Türkiye ise İl/İlçe listeden, değilse şehir elle yazılır.
// Yurt dışında şehir adı `il` alanında tutulur, `ilce` boş kalır.
export default function LocationFields({ value, onChange }: { value: Konum; onChange: (k: Konum) => void }) {
  const tr = turkiyeMi(value.ulke);
  const ilceListesi = tr ? ilceler(value.il) : [];
  // Eskiden elle girilmiş, listede olmayan kayıtlar kaybolmasın.
  const ilFazla = tr && value.il && !ILLER.includes(value.il) ? value.il : null;
  const ilceFazla = value.ilce && !ilceListesi.includes(value.ilce) ? value.ilce : null;

  return (
    <>
      <div>
        <label className="block text-xs text-beton-400 mb-1">Ülke</label>
        <CountrySelect
          value={value.ulke}
          onChange={(ulke) => {
            if (ulke !== value.ulke) onChange({ ulke, il: "", ilce: "" });
          }}
        />
      </div>
      {tr ? (
        <>
          <div>
            <label className="block text-xs text-beton-400 mb-1">İl</label>
            <select data-testid="il-sec" className={cls} value={value.il}
              onChange={(e) => onChange({ ...value, il: e.target.value, ilce: "" })}>
              <option value="">— Seçin —</option>
              {ilFazla && <option value={ilFazla}>{ilFazla}</option>}
              {ILLER.map((i) => <option key={i} value={i}>{i}</option>)}
            </select>
          </div>
          <div>
            <label className="block text-xs text-beton-400 mb-1">İlçe</label>
            <select data-testid="ilce-sec" className={cls} value={value.ilce} disabled={!value.il}
              onChange={(e) => onChange({ ...value, ilce: e.target.value })}>
              <option value="">{value.il ? "— Seçin —" : "Önce il seçin"}</option>
              {ilceFazla && <option value={ilceFazla}>{ilceFazla}</option>}
              {ilceListesi.map((i) => <option key={i} value={i}>{i}</option>)}
            </select>
          </div>
        </>
      ) : (
        <div>
          <label className="block text-xs text-beton-400 mb-1">Şehir</label>
          <input data-testid="sehir" className={cls} value={value.il} placeholder="Şehir adını yazın"
            onChange={(e) => onChange({ ...value, il: e.target.value, ilce: "" })} />
        </div>
      )}
    </>
  );
}
