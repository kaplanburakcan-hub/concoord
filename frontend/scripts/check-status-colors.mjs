// Durum renkleri kontrolü: açık temada okunmayan -100/-200 tonlarını engeller.
// Açık tema (index.css) yalnızca 300/400 tonlarını koyulaştırır; 100/200
// tonları açık zeminde kaybolur. Bkz. src/components/DurumKutusu.tsx.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";

const ROOT = new URL("../src", import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, "$1");
const YASAK = /\btext-(red|yellow|amber|green|orange|emerald|sky|blue|violet)-(100|200)\b/g;

function tara(dir, out = []) {
  for (const ad of readdirSync(dir)) {
    const yol = join(dir, ad);
    if (statSync(yol).isDirectory()) tara(yol, out);
    else if (/\.(tsx|ts)$/.test(ad)) out.push(yol);
  }
  return out;
}

const ihlaller = [];
for (const dosya of tara(ROOT)) {
  const satirlar = readFileSync(dosya, "utf8").split(/\r?\n/);
  satirlar.forEach((satir, i) => {
    for (const m of satir.matchAll(YASAK)) {
      ihlaller.push(`${relative(ROOT, dosya)}:${i + 1}  ${m[0]}`);
    }
  });
}

if (ihlaller.length) {
  console.error("Açık temada okunmayan durum rengi kullanılmış (text-*-100/200). 300/400 kullanın veya DurumKutusu bileşenini kullanın:");
  for (const s of ihlaller) console.error("  " + s);
  process.exit(1);
}
console.log("Durum renkleri kontrolü: sorun yok.");
