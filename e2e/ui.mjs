import { chromium } from "playwright";
import fs from "node:fs";
import { execFileSync } from "node:child_process";

const URL_ = "http://localhost:5173";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };
const sql = (q) => execFileSync("psql", [process.env.IPKS_DB_DSN, "-tAc", q]).toString().trim();

const browser = await chromium.launch();
const context = await browser.newContext({ viewport: { width: 1600, height: 1100 }, locale: "tr-TR" });
const page = await context.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
const shot = (n) => page.screenshot({ path: `e2e/ekran/${n}.jpg`, type: "jpeg", quality: 60, fullPage: true });
const id = (t) => page.getByTestId(t);
const options = (t) => id(t).locator("option").allInnerTexts();
const row = async (k) => (await page.locator(`div.border-b:has(> span:text-is("${k}")) > span`).nth(1).innerText()).trim();
const weatherTitle = async () => {
  const el = page.locator('div[title*=" · "]').first();
  await el.waitFor({ timeout: 30000 });
  return `${await el.getAttribute("title")} | ${(await el.innerText()).replace(/\s+/g, " ")}`;
};

async function step(name, fn) {
  try { await fn(); }
  catch (e) { console.log(`KALDI | ${name}: ${e.message.split("\n").slice(0, 5).join(" ")}`); await shot("hata-" + name); fail++; }
}

await page.goto(URL_);
await page.locator("form input").nth(0).fill("admin@ipks.local");
await page.locator("form input[type=password]").fill(process.env.ADMIN_PASS);
await page.locator("button[type=submit]").click();
await page.locator("form input[type=password]").waitFor({ state: "detached" });

await step("yeni-proje", async () => {
  await page.goto(URL_ + "/projects");
  await page.getByRole("button", { name: "Yeni proje" }).click();
  await id("code").fill("E2E-01");
  await id("name").fill("Deneme Sahası");
  check((await id("ulke-sec").innerText()).includes("Türkiye"), "Ülke varsayılanı Türkiye");
  await id("ulke-sec").click();
  const ulkeler = await page.getByRole("option").filter({ has: page.locator("img") }).allInnerTexts();
  check(ulkeler.length > 240 && ulkeler[0].trim() === "Türkiye", `${ulkeler.length} ülke, ilk: ${ulkeler[0]}`);
  await page.waitForTimeout(2500);
  const flag = await page.locator('[role=option] img').first().evaluate((i) => i.naturalWidth);
  check(flag > 0, "Bayrak görseli yüklendi");
  await shot("1-ulke-listesi");
  await page.keyboard.press("Escape");

  const iller = (await options("il-sec")).slice(1);
  check(iller.length === 81 && iller.slice(0, 5).join() === "Ankara,İstanbul,İzmir,Adana,Adıyaman", `İl sırası: ${iller.slice(0, 6).join()} (${iller.length})`);
  check(await id("ilce-sec").isDisabled(), "İl seçilmeden ilçe kapalı");
  await id("il-sec").selectOption("Ankara");
  check((await options("ilce-sec")).length === 26, "Ankara 25 ilçe");
  await id("ilce-sec").selectOption("Gölbaşı");

  check((await options("currency")).join() === "TRY,EUR,USD", "Para birimi listesi TRY,EUR,USD");

  await id("contract_amount").pressSequentially("1250000000,5");
  check((await id("contract_amount").inputValue()) === "1.250.000.000,5", `Sözleşme bedeli: ${await id("contract_amount").inputValue()}`);
  await id("contract_amount").press("Home");
  await id("contract_amount").press("ArrowRight");
  await id("contract_amount").pressSequentially("77");
  check((await id("contract_amount").inputValue()) === "177.250.000.000,5", `Ortadan yazınca imleç korunuyor: ${await id("contract_amount").inputValue()}`);
  await id("contract_amount").fill("1250000000,5");
  await id("budget_total").pressSequentially("800000000");
  check((await id("budget_total").inputValue()) === "800.000.000", "Yapım bütçesi binlik ayraçlı");

  await id("stopaj_pct").fill("5");
  await id("damga_pct").fill("0,948");
  await id("kdv_muaf").check();
  await id("muafiyet_aciklama").fill("Teşvik belgesi 123");
  await shot("2-yeni-proje-formu");
  await page.getByRole("button", { name: "Oluştur" }).click();
  await page.getByText("Sözleşme para birimi").waitFor();
  await page.getByText("Muaf", { exact: true }).waitFor();

  check((await row("Ülke / İl / İlçe")) === "Türkiye / Ankara / Gölbaşı", `Konum: ${await row("Ülke / İl / İlçe")}`);
  check((await row("KDV")) === "Muaf" && (await row("Stopaj")) === "%5" && (await row("Damga Vergisi")) === "%0,948",
    `Vergi: ${await row("KDV")} ${await row("Stopaj")} ${await row("Damga Vergisi")}`);
  const db = sql("select p.budget_total, p.contract_amount, p.location, c.kdv_pct, c.stopaj_pct, c.damga_pct, c.kdv_muaf, c.sozlesme_bedeli from projects p join project_main_contracts c on c.project_id=p.id where p.code='E2E-01'");
  check(db === "800000000.00|1250000000.50|Gölbaşı, Ankara|0.00|5.000|0.948|t|1250000000.50", "Veritabanı: " + db);
  const w = await weatherTitle();
  check(w.startsWith("Gölbaşı, Ankara"), "Hava durumu: " + w);
  await page.waitForTimeout(6000);
  await shot("3-kunye");
});

await step("santiye-siniri", async () => {
  await page.goto(URL_ + "/proje/pdks-geofence");
  await page.getByRole("button", { name: "+ Yeni Sınır" }).click();
  const link = page.getByRole("link", { name: /Google Haritalar'da aç/ });
  await page.waitForFunction(() => [...document.querySelectorAll("a")].some((a) => a.href.includes("maps/@39")), null, { timeout: 30000 });
  check((await link.getAttribute("target")) === "_blank", "Google Haritalar yeni sekmede: " + (await link.getAttribute("href")));
  await id("koordinat-yapistir").fill("https://maps.app.goo.gl/AbCdEf");
  check((await page.getByText("Kısa paylaşım bağlantısından").count()) === 1, "Kısa bağlantı açıklaması");
  await id("koordinat-yapistir").fill("https://www.google.com/maps/place/x/@39.1,32.1,17z/data=!3d39.7905!4d32.8060");
  await page.getByText("39.79050, 32.80600").waitFor();
  check(true, "Bağlantıdan koordinat alındı");
  await id("koordinat-yapistir").fill("39.79123, 32.80456");
  await page.getByText("39.79123, 32.80456").waitFor();
  await id("sinir-adi").fill("Ana Giriş");
  await page.waitForTimeout(4000);
  check((await page.locator(".leaflet-marker-icon").count()) === 1 && (await page.locator(".leaflet-overlay-pane path").count()) === 1, "İşaretçi ve yarıçap dairesi");
  await shot("4-santiye");
  await page.getByRole("button", { name: "Sınırı Kaydet" }).click();
  await page.getByText("39.79123, 32.80456 · 300 m").waitFor();
  check(true, "Sınır kaydedildi");
});

await step("duzenle", async () => {
  await page.goto(URL_ + "/projects/" + sql("select id from projects where code='E2E-01'"));
  await page.getByRole("button", { name: "Künyeyi düzenle" }).click();
  check((await id("contract_amount").inputValue()) === "1.250.000.000,5", "Düzenlemede tutar ayraçlı: " + (await id("contract_amount").inputValue()));
  check((await id("il-sec").inputValue()) === "Ankara" && (await id("ilce-sec").inputValue()) === "Gölbaşı", "Düzenlemede konum dolu");
  await id("ulke-sec").click();
  await page.getByPlaceholder("Ülke ara…").fill("alman");
  await page.keyboard.press("Enter");
  check((await id("il-sec").count()) === 0, "Yurt dışında il listesi yok");
  await id("sehir").fill("Berlin");
  await id("currency").selectOption("EUR");
  await shot("5-yurt-disi");
  await page.getByRole("button", { name: "Kaydet", exact: true }).click();
  await page.getByRole("button", { name: "Künyeyi düzenle" }).waitFor();
  check((await row("Ülke / İl / İlçe")) === "Almanya / Berlin", "Konum: " + (await row("Ülke / İl / İlçe")));
  check((await row("Adres / Lokasyon")) === "Berlin, Almanya", "Adres yenilendi: " + (await row("Adres / Lokasyon")));
  check((await row("Sözleşme para birimi")) === "EUR", "Para birimi EUR");
  await page.waitForTimeout(3000);
  const w = await weatherTitle();
  check(w.startsWith("Berlin, Almanya"), "Hava durumu: " + w);
});

await step("ana-sozlesme", async () => {
  const pid = sql("select id from projects where code='E2E-01'");
  const login = await page.request.post(URL_ + "/api/v1/auth/login", { data: { identifier: "admin@ipks.local", password: process.env.ADMIN_PASS } });
  const headers = { Authorization: "Bearer " + (await login.json()).tokens.access_token, "X-Project-Id": pid };
  const get = await (await page.request.get(`${URL_}/api/v1/projects/${pid}/main-contract`, { headers })).json();
  const body = { ...get.contract, isveren_adi: "A", yuklenici_adi: "B", yuklenici_proje_sorumlusu: "C", kdv_pct: 20, stopaj_pct: 5 };
  const put = await page.request.put(`${URL_}/api/v1/projects/${pid}/main-contract`, { headers, data: body });
  check(put.ok(), `Ana Sözleşme kaydı: ${put.status()}`);
  const m = sql(`select kdv_pct, kdv_muaf, stopaj_muaf from project_main_contracts where project_id='${pid}'`);
  check(m === "20.00|f|f", "Ana Sözleşme'de KDV girilince muafiyet düşüyor: " + m);
  const bad = await page.request.patch(`${URL_}/api/v1/projects/${pid}`, { headers, data: { currency: "GBP" } });
  check(bad.status() === 422 || bad.status() === 400, `Geçersiz para birimi reddedildi: ${bad.status()}`);
});

check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
await browser.close();
process.exit(fail ? 1 : 0);
