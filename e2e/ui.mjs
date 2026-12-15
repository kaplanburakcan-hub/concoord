import { chromium } from "playwright";
import fs from "node:fs";

const URL_ = "http://localhost:5173";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1600, height: 800 }, locale: "tr-TR" });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
await page.goto(URL_);
await page.locator("form input").nth(0).fill("admin@ipks.local");
await page.locator("form input[type=password]").fill(process.env.ADMIN_PASS);
await page.locator("button[type=submit]").click();
await page.locator("form input[type=password]").waitFor({ state: "detached" });
await page.goto(URL_ + "/projects");
// En uzun hali sınamak için uzun proje adı + hava durumu gelen il.
await page.getByRole("button", { name: "Yeni proje" }).click();
await page.getByTestId("code").fill("DENEME-UZUN-01");
await page.getByTestId("name").fill("Atatürk Kültür Merkezi Yapım İşi Faz Altı");
await page.getByTestId("il-sec").selectOption("Ankara");
await page.getByRole("button", { name: "Oluştur" }).click();
await page.locator('[data-testid=ust-hava]').waitFor({ state: "attached", timeout: 60000 });

for (const theme of ["light"]) for (const w of [390, 768, 800, 900, 1024, 1180, 1280, 1366, 1600, 1920]) {
  await page.setViewportSize({ width: w, height: 800 });
  await page.waitForTimeout(500);
  const r = await page.evaluate(() => {
    const header = document.querySelector("header");
    const box = (e) => { if (!e || !e.getClientRects().length) return null; const b = e.getBoundingClientRect(); return { l: b.left, r: b.right, t: b.top, b: b.bottom }; };
    const inside = (a, b) => !a || (a.l >= b.l - 0.5 && a.r <= b.r + 0.5 && a.t >= b.t - 0.5 && a.b <= b.b + 0.5);
    const clock = box(header.querySelector("[data-testid=ust-saat]"));
    const date = header.querySelector("[data-testid=ust-tarih]");
    const kids = [...header.children].map(box).filter(Boolean);
    const overlaps = kids.some((k, i) => i && k.l < kids[i - 1].r - 0.5);
    const label = header.querySelector("label");
    const sel = label.querySelector("select");
    const code = box(label.querySelector("span"));
    return {
      selector: Math.round(sel.getBoundingClientRect().width),
      codeFits: inside(code, box(label)),
      weatherInside: (() => { const h = header.querySelector("[data-testid=ust-hava]"); const c = header.querySelector("[data-testid=ust-saat]");
        return !h.getClientRects().length || [...h.querySelectorAll("span"), ...date.querySelectorAll("span")].filter((x) => x.getClientRects().length).every((x) => inside(box(x), box(c))); })(),
      overlaps,
      headerFits: kids.every((k) => inside(k, box(header))),
      clockShown: !!clock,
      dateFits: !clock || [...date.querySelectorAll("span")].every((s) => inside(box(s), clock)),
      weather: !!box(header.querySelector("[data-testid=ust-hava]")),
      weatherFits: inside(box(header.querySelector("[data-testid=ust-hava]")), clock ?? box(header)),
      text: clock ? date.innerText.replace(/\n/g, " ") : "",
      width: clock ? Math.round(clock.r - clock.l) : 0,
    };
  });
  const ok = !r.overlaps && r.codeFits && r.weatherInside && r.selector >= 60 && r.headerFits && r.dateFits && r.weatherFits && (w < 768 ? !r.clockShown : r.clockShown);
  check(ok, `${w}px: kutu ${r.width}px, hava ${r.weather ? "var" : "yok"}, seçici ${r.selector}px, "${r.text}" ${ok ? "" : JSON.stringify(r)}`);
  await page.locator("header").screenshot({ path: `e2e/ekran/ust-${w}.jpg`, type: "jpeg", quality: 80 });
}
check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
await browser.close();
process.exit(fail ? 1 : 0);
