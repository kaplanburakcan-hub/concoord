import { chromium } from "playwright";
import fs from "node:fs";

const URL_ = "http://localhost:5173", API = "http://localhost:8080/api/v1";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1920, height: 950 }, locale: "tr-TR" });
page.setDefaultTimeout(30000);
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));

const tok = (await (await page.request.post(API + "/auth/login", { data: { identifier: "admin@ipks.local", password: process.env.ADMIN_PASS } })).json()).tokens.access_token;
const H = { Authorization: `Bearer ${tok}` };
const call = async (method, path, data) => {
  const r = await page.request.fetch(API + path, { method, data, headers: H });
  if (!r.ok()) throw new Error(`${method} ${path} ${r.status()} ${await r.text()}`);
  return r.json();
};
const proj = await call("POST", "/projects", { code: "DENEME-GNS", name: "Genişlik Deneme" });
const pid = proj.project?.id ?? proj.id;
H["X-Project-Id"] = pid;
await call("POST", `/projects/${pid}/subcontractors`, { company_name: "Deneme Yalıtım" });
const sid = (await call("GET", `/projects/${pid}/subcontractors`)).subcontractors[0].id;
for (let i = 1; i <= 4; i++) await call("POST", `/projects/${pid}/subcontractors/${sid}/work-items`, {
  poz_no: `15.341.2026/A1${i}`, unit: "m²", contract_qty: 1066.2 * i, unit_price: 658.16,
  description: "Bodrum perdelerinde su yalıtımı ve izolasyon pimi ile uygulanmış ısı yalıtımı üzerine HDPE esaslı drenaj ve koruma levhası temini ve yerine döşenmesi — P704-1 Blok (1108) | Kaba Yapı - TEMEL İMALATLARI",
});

await page.goto(URL_);
await page.locator("form input").nth(0).fill("admin@ipks.local");
await page.locator("form input[type=password]").fill(process.env.ADMIN_PASS);
await page.locator("button[type=submit]").click();
await page.locator("form input[type=password]").waitFor({ state: "detached" });
await page.goto(URL_ + "/taseronlar");
await page.getByText("15.341.2026/A11").waitFor();

for (const w of [1920, 1440, 1280, 768, 390]) {
  await page.setViewportSize({ width: w, height: 950 });
  await page.waitForTimeout(600);
  const r = await page.evaluate(() => {
    const m = document.querySelector("main"), kutu = m.firstElementChild, t = [...document.querySelectorAll("table")].pop();
    return { main: Math.round(m.clientWidth), ic: Math.round(kutu.clientWidth), tablo: Math.round(t.getBoundingClientRect().width), tasma: document.documentElement.scrollWidth - document.documentElement.clientWidth };
  });
  console.log(`BILGI | ${w}px: ${JSON.stringify(r)}`);
  if (w >= 1280) check(r.ic === r.main && r.tasma <= 0, `${w}px: içerik tüm genişlikte, yana kayma yok`);
  if (w === 1920) { await page.getByText("Birim Fiyat Cetveli").scrollIntoViewIfNeeded(); await page.screenshot({ path: "e2e/ekran/1-genis.jpg", type: "jpeg", quality: 70 }); }
}
await page.setViewportSize({ width: 1920, height: 950 });
await page.goto(URL_ + "/proje/paydaslar");
await page.getByText("Taşeron ve Personelleri").waitFor();
check(await page.evaluate(() => getComputedStyle(document.querySelector("main").firstElementChild).maxWidth === "1152px"), "Diğer sayfaların genişliği değişmedi");
check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
await browser.close();
process.exit(fail ? 1 : 0);
