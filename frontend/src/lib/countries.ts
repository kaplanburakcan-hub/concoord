// Ülke listesi (ISO 3166-1 alpha-2). Adlar tarayıcının Türkçe yerelleştirmesinden
// gelir; veritabanında projects.ulke alanına Türkçe ad yazılır.
const KODLAR = (
  "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ " +
  "CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR " +
  "GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP " +
  "KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ " +
  "NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW " +
  "SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ " +
  "UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS XK YE YT ZA ZM ZW"
).split(" ");

export const TURKIYE = "Türkiye";

export type Ulke = { kod: string; ad: string };

const adlar = new Intl.DisplayNames(["tr"], { type: "region" });

export const ULKELER: Ulke[] = [
  { kod: "TR", ad: TURKIYE },
  ...KODLAR.filter((k) => k !== "TR")
    .map((kod) => ({ kod, ad: adlar.of(kod) ?? kod }))
    .sort((a, b) => a.ad.localeCompare(b.ad, "tr")),
];

export function ulkeKodu(ad?: string | null): string | null {
  const t = (ad || "").trim().toLocaleLowerCase("tr");
  if (!t) return null;
  return ULKELER.find((u) => u.ad.toLocaleLowerCase("tr") === t)?.kod ?? null;
}

export function turkiyeMi(ad?: string | null): boolean {
  const t = (ad || "").trim().toLocaleLowerCase("tr");
  return t === "" || t === "türkiye" || t === "turkiye" || t === "turkey";
}
