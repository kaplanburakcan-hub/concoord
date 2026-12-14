import { chromium } from "playwright";
import fs from "node:fs";

const URL_ = "http://localhost:5173";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1600, height: 1000 }, locale: "tr-TR" });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.on("dialog", (d) => d.accept());
const shot = (n) => page.screenshot({ path: `e2e/ekran/${n}.jpg`, type: "jpeg", quality: 60 });
const total = async () => (await page.locator('p:has-text("Toplam Keşif Bedeli") + p').innerText()).replace(/\s*TRY/, "").trim();
const rows = () => page.locator("tbody tr:has(td:nth-child(7))").count();
const tr = (s) => Number(s).toLocaleString("tr-TR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const msg = (re) => page.getByText(re).first().waitFor({ timeout: 60000 });
const choose = (f) => page.locator('input[type=file][accept=".xlsx,.csv"]').setInputFiles(f);

try {
  await page.goto(URL_);
  await page.locator("form input").nth(0).fill("admin@ipks.local");
  await page.locator('form input[type=password]').fill(process.env.ADMIN_PASS);
  await page.locator("button[type=submit]").click();
  await page.locator("form input[type=password]").waitFor({ state: "detached" });
  await page.goto(URL_ + "/proje/kesif");
  await msg("Toplam Keşif Bedeli");
  await page.getByText("eski gizli kalem 1").waitFor();

  check((await rows()) === 2, "Tanımsız kategorili 2 eski kalem listede görünüyor");
  check((await page.getByText("(Kaba Yapı - Temel)").count()) === 2, "Özgün kategori parantez içinde yazıyor");
  check((await total()) === tr(2 * 2340), `Miktar 2,344 hesapta 2,34 alınıyor: ${await total()}`);
  await shot("1-gizli-kalemler");

  await choose("/tmp/kucuk.csv");
  await msg("Mevcutları sil ve yükle");
  await shot("2-secim-penceresi");
  await page.getByRole("button", { name: "Vazgeç" }).click();
  check((await rows()) === 2, "Vazgeç: hiçbir şey değişmedi");

  await choose("/tmp/kucuk.csv");
  await page.getByRole("button", { name: "Üzerine ekle" }).click();
  await msg(/1 kalem içe aktarıldı/);
  await page.getByText("Yeni kalem").waitFor();
  check((await rows()) === 3, "Üzerine ekle: 3 kalem");

  await choose("/tmp/buyuk.xlsx");
  let t0 = Date.now();
  await page.getByRole("button", { name: "Mevcutları sil ve yükle" }).click();
  await msg(/1356 kalem içe aktarıldı.*3 eski kalem silindi/);
  await page.getByText("Test kalemi 1355", { exact: true }).waitFor({ timeout: 60000 });
  console.log(`BILGI | 1356 kalem yükleme + çizim: ${Date.now() - t0} ms`);
  check((await rows()) === 1356, `Değiştir: ${await rows()} kalem`);
  const want = tr(fs.readFileSync("/tmp/buyuk.txt", "utf8"));
  check((await total()) === want, `Toplam ${await total()} / beklenen ${want}`);
  await shot("3-buyuk-yukleme");

  await page.getByRole("button", { name: "Tümünü sil" }).click();
  await msg(/1356 kalem silindi/);
  await page.getByText("Test kalemi 1355", { exact: true }).waitFor({ state: "detached" });
  check((await rows()) === 0, "Tümünü sil: liste boş");
  check((await page.getByRole("button", { name: "Tümünü sil" }).count()) === 0, "Boş keşifte Tümünü sil gizli");
  await shot("4-silindi");
  check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
} catch (e) {
  console.log("KALDI | " + e.message.split("\n").slice(0, 4).join(" "));
  await shot("hata");
  fail++;
}
await browser.close();
process.exit(fail ? 1 : 0);
