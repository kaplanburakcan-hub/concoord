import { chromium } from "playwright";
import fs from "node:fs";

const URL_ = "http://localhost:5173", API = "http://localhost:8080/api/v1";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1366, height: 850 }, locale: "tr-TR" });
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
const proj = await call("POST", "/projects", { code: "DENEME-KDV", name: "KDV Deneme" });
const pid = proj.project?.id ?? proj.id;
H["X-Project-Id"] = pid;
await call("POST", `/projects/${pid}/subcontractors`, { company_name: "Deneme Taşeron A.Ş." });
const sid = (await call("GET", `/projects/${pid}/subcontractors`)).subcontractors[0].id;
const contracts = async () => (await call("GET", `/projects/${pid}/contracts?subcontractor_id=${sid}`)).contracts;

await page.goto(URL_);
await page.locator("form input").nth(0).fill("admin@ipks.local");
await page.locator("form input[type=password]").fill(process.env.ADMIN_PASS);
await page.locator("button[type=submit]").click();
await page.locator("form input[type=password]").waitFor({ state: "detached" });
await page.goto(URL_ + "/taseronlar");

const oran = page.getByTestId("kdv-orani"), tev = page.getByTestId("kdv-tevkifat");
const istisna = page.getByRole("button", { name: /KDV istisnası var/ });
const no = page.locator("label", { hasText: "Sözleşme No" }).locator("xpath=..").locator("input");
await oran.waitFor();
const secenek = await oran.locator("option").allInnerTexts();
check(secenek.join(",") === "%1,%10,%20", `KDV seçenekleri: ${secenek}`);
check(await oran.inputValue() === "20", "Varsayılan %20");
await tev.selectOption("0.4");
await istisna.click();
check(await tev.isDisabled() && await tev.inputValue() === "0", "İstisnada tevkifat pasif ve 'yok'");
check(await oran.isDisabled() && await oran.inputValue() === "0", "İstisnada KDV %0");
await istisna.scrollIntoViewIfNeeded();
await page.screenshot({ path: "e2e/ekran/1-istisna.jpg", type: "jpeg", quality: 70 });
await istisna.click();
check(await tev.isEnabled() && await oran.inputValue() === "20", "İstisna kaldırılınca %20 ve tevkifat açık");
await istisna.click();
await no.fill("SZ-IST");
await page.getByRole("button", { name: "Sözleşme Ekle" }).click();
await page.getByRole("cell", { name: "SZ-IST" }).waitFor();
let c = (await contracts()).find((x) => x.contract_no === "SZ-IST");
check(c.vat_pct === 0 && c.vat_withholding_ratio === 0, `İstisna kaydı ${c.vat_pct}/${c.vat_withholding_ratio}`);
await page.getByRole("button", { name: "Düzenle" }).click();
check(await istisna.getAttribute("aria-pressed") === "true" && await tev.isDisabled(), "Düzenlemede istisna seçili geliyor");
await istisna.click();
await oran.selectOption("10");
await tev.selectOption("0.4");
await page.getByRole("button", { name: "Güncelle" }).click();
await page.getByRole("cell", { name: /%10/ }).waitFor();
c = (await contracts()).find((x) => x.contract_no === "SZ-IST");
check(c.vat_pct === 10 && c.vat_withholding_ratio === 0.4, `Güncelleme ${c.vat_pct}/${c.vat_withholding_ratio}`);
const api = await call("POST", `/projects/${pid}/contracts`, { subcontractor_id: sid, contract_no: "SZ-API", type: "Sub", vat_pct: 0, vat_withholding_ratio: 0.4 });
check(api.contract.vat_withholding_ratio === 0, "Sunucu %0 KDV'de tevkifatı sıfırlıyor");

await page.goto(URL_ + "/proje/paydaslar");
await page.getByText("Taşeron ve Personelleri").waitFor();
check(await page.getByText("+ Firma Ekle").count() === 0, "'+ Firma Ekle' yok");
await page.screenshot({ path: "e2e/ekran/2-paydas.jpg", type: "jpeg", quality: 70 });
check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
await browser.close();
process.exit(fail ? 1 : 0);
