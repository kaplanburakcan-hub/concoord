import { chromium } from "playwright";
import fs from "node:fs";
import { execFileSync } from "node:child_process";

const URL_ = "http://localhost:5173", API = "http://localhost:8080/api/v1";
fs.mkdirSync("e2e/ekran", { recursive: true });
let fail = 0;
const check = (ok, msg) => { console.log(`${ok ? "GECTI" : "KALDI"} | ${msg}`); if (!ok) fail++; };
const shot = (n) => page.screenshot({ path: `e2e/ekran/${n}.jpg`, type: "jpeg", quality: 70 });

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1366, height: 850 }, locale: "tr-TR" });
page.setDefaultTimeout(30000);
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));

// ── sentetik veri ──
const tok = (await (await page.request.post(API + "/auth/login", { data: { identifier: "admin@ipks.local", password: process.env.ADMIN_PASS } })).json()).tokens.access_token;
const H = { Authorization: `Bearer ${tok}` };
const call = async (method, path, data) => {
  const r = await page.request.fetch(API + path, { method, data, headers: H });
  if (!r.ok()) throw new Error(`${method} ${path} ${r.status()} ${await r.text()}`);
  return r.json();
};
const proj = await call("POST", "/projects", { code: "DENEME-KSF", name: "Keşif Deneme" });
const pid = proj.project?.id ?? proj.id;
H["X-Project-Id"] = pid;
await call("POST", `/projects/${pid}/subcontractors`, { company_name: "Deneme Taşeron A.Ş." });
const sid = (await call("GET", `/projects/${pid}/subcontractors`)).subcontractors[0].id;
const item = (kategori, poz_no, tanim, miktar, birim_fiyat, aciklama = "", sira = 0) =>
  call("POST", `/projects/${pid}/survey-items`, { kategori, poz_no, tanim, birim: "m3", miktar, birim_fiyat, para_birimi: "TRY", aciklama, sira });
await item("Betonarme", "15.150", "C30 beton dökülmesi", 1250.5, 3200, "A Blok", 0);
await item("Betonarme", "15.150", "C30 beton dökülmesi", 800, 3200, "B Blok", 1);
await item("Betonarme", "", "Nervürlü demir", 95, 30000, "", 2);
await item("Mimari", "18.001", "Tuğla duvar", 400, 650.25);
execFileSync("psql", [process.env.IPKS_DB_DSN, "-v", "ON_ERROR_STOP=1", "-c",
  `INSERT INTO project_survey_items (project_id, kategori, poz_no, tanim, birim, miktar, birim_fiyat, sira)
   SELECT '${pid}', 'Mekanik', 'M.'||i, 'Mekanik imalat '||i, 'ad', 1, 10, i FROM generate_series(0,609) i`]);

const cetvel = async () => (await call("GET", `/projects/${pid}/subcontractors/${sid}/work-items`)).work_items;
const kesif = async () => (await call("GET", `/projects/${pid}/survey-items`)).items;

// ── arayüz ──
await page.goto(URL_);
await page.locator("form input").nth(0).fill("admin@ipks.local");
await page.locator("form input[type=password]").fill(process.env.ADMIN_PASS);
await page.locator("button[type=submit]").click();
await page.locator("form input[type=password]").waitFor({ state: "detached" });
await page.goto(URL_ + "/subcontractors");
if (!(await page.getByText("Birim Fiyat Cetveli").count())) {
  await page.waitForTimeout(3000);
  if (!(await page.getByText("Birim Fiyat Cetveli").count())) {
    const links = await page.locator("a").evaluateAll((a) => a.map((x) => x.getAttribute("href")));
    console.log("LINKS", links.join(" "));
    await page.locator('a[href*="taseron"], a[href*="subcontract"]').first().click();
  }
}
await page.getByText("Birim Fiyat Cetveli").waitFor();

const dlg = page.getByRole("dialog");
const satir = (t) => dlg.getByTestId("kesif-satir").filter({ hasText: t });
const ozet = () => dlg.getByTestId("secim-ozeti").innerText();
const cetvelAc = async () => { await page.getByRole("button", { name: "Keşiften seç" }).last().click(); await dlg.getByRole("button", { name: /Betonarme/ }).waitFor(); };

// 1) cetvelden tıklayarak seçme
await cetvelAc();
check(await dlg.getByTestId("kesif-satir").count() === 0, "Disiplinler kapalı açılıyor");
await dlg.getByRole("button", { name: /Betonarme/ }).click();
check(await dlg.getByTestId("kesif-satir").count() === 3, "Betonarme açılınca 3 kalem");
await satir("A Blok").getByText("C30 beton").click();
await satir("B Blok").getByText("C30 beton").click();
await satir("Nervürlü").getByText("Nervürlü").click();
const fiyat = satir("Nervürlü").getByLabel("Birim fiyat");
await fiyat.fill("");
await fiyat.pressSequentially("28500,5");
check(await fiyat.inputValue() === "28.500,5", `Fiyat binlik ayraçlı: ${await fiyat.inputValue()}`);
check((await ozet()).startsWith("3 kalem seçildi"), await ozet());
await shot("1-secim");
await dlg.getByRole("button", { name: "Cetvele ekle" }).click();
await dlg.waitFor({ state: "detached" });
await page.getByText("3 kalem keşiften cetvele eklendi.").waitFor();
let c = await cetvel();
const pozlar = c.map((w) => w.poz_no).sort().join(",");
check(pozlar === "15.150,15.150-2,KŞF-001", `Poz numaraları: ${pozlar}`);
check(c.some((w) => w.description === "C30 beton dökülmesi — B Blok"), "Açıklamada blok adı");
check(c.find((w) => w.poz_no === "KŞF-001").unit_price === 28500.5, "Değiştirilen fiyat kaydedildi");
check(c.find((w) => w.poz_no === "15.150").contract_qty === 1250.5, "Keşif miktarı kopyalandı");
await page.getByText("15.150-2").waitFor();
await shot("2-cetvel");

// 2) atanmışlar pasif
await cetvelAc();
await dlg.getByRole("button", { name: /Betonarme/ }).click();
check(await satir("A Blok").locator("input[type=checkbox]").isDisabled(), "Atanmış kalem tekrar seçilemiyor");
check((await satir("A Blok").innerText()).includes("Atandı: Deneme Taşeron"), "Atanan taşeron yazıyor");
// 3) arama + 610 kalemlik grup
await dlg.getByPlaceholder(/Ara:/).fill("tuğla");
check(await dlg.getByTestId("kesif-satir").count() === 1, "Arama sonucu açık ve tek");
await dlg.getByPlaceholder(/Ara:/).fill("");
let t0 = Date.now();
await dlg.getByRole("button", { name: /Mekanik/ }).click();
await satir("Mekanik imalat 609").waitFor();
console.log(`Mekanik açılış ${Date.now() - t0} ms`);
t0 = Date.now();
await dlg.getByLabel("Mekanik tümünü seç").check();
await dlg.getByText("610 kalem seçildi").waitFor();
console.log(`Tümünü seç ${Date.now() - t0} ms`);
await dlg.getByLabel("Mekanik tümünü seç").uncheck();
check((await ozet()).startsWith("0 kalem"), "Tümünü kaldır");
await dlg.getByRole("button", { name: "Vazgeç" }).click();

// 4) sözleşme eklerken
const no = page.locator("label", { hasText: "Sözleşme No" }).locator("xpath=..").locator("input");
await no.fill("SZ-001");
await page.getByRole("button", { name: "Keşiften seç" }).first().click();
await dlg.getByRole("button", { name: /Mimari/ }).click();
await satir("Tuğla").getByText("Tuğla").click();
await dlg.getByRole("button", { name: "Seçimi kullan" }).click();
await page.getByText("1 kalem seçildi").waitFor();
const bedel = page.locator("label", { hasText: "Sözleşme bedeli" }).locator("xpath=..").locator("input");
check(await bedel.inputValue() === "260100", `Bedel otomatik: ${await bedel.inputValue()}`);
check((await cetvel()).length === 3, "Kaydetmeden cetvele yazılmıyor");
await shot("3-sozlesme-formu");
await page.getByRole("button", { name: "Sözleşme Ekle" }).click();
await page.getByText("1 kalem keşiften cetvele eklendi.").waitFor();
await page.getByRole("cell", { name: "18.001" }).waitFor();
const sz = (await call("GET", `/projects/${pid}/contracts?subcontractor_id=${sid}`)).contracts;
check(sz.length === 1 && sz[0].amount === 260100, `Sözleşme bedeli ${sz[0]?.amount}`);
await shot("4-sozlesme-sonrasi");

// 5) poz silinince yeniden seçilebilir
const tugla = (await cetvel()).find((w) => w.poz_no === "18.001");
await call("DELETE", `/projects/${pid}/subcontractors/${sid}/work-items/${tugla.id}`);
check(!(await kesif()).find((k) => k.tanim === "Tuğla duvar").work_item_id, "Silinen pozun keşif bağı kalktı");

// 6) atama kaldır → yeniden seç: kopya satır oluşmaz
const a = (await kesif()).find((k) => k.aciklama === "A Blok");
await call("POST", `/projects/${pid}/survey-items/${a.id}/unassign`, {});
const r = await call("POST", `/projects/${pid}/survey-items/assign-bulk`, { subcontractor_id: sid, contract_id: null, items: [{ id: a.id }] });
check(r.relinked === 1 && r.added === 0 && (await cetvel()).length === 3, `Yeniden bağlama ${JSON.stringify(r)}`);
const r2 = await call("POST", `/projects/${pid}/survey-items/assign-bulk`, { subcontractor_id: sid, contract_id: null, items: [{ id: a.id }] });
check(r2.skipped === 1 && r2.added === 0, `Atanmış atlanır ${JSON.stringify(r2)}`);

// 7) telefon
await page.setViewportSize({ width: 390, height: 780 });
await page.getByRole("button", { name: "Keşiften seç" }).last().click();
await dlg.getByRole("button", { name: /Mimari/ }).click();
await satir("Tuğla").getByText("Tuğla").click();
const box = await dlg.boundingBox();
check(box.x >= 0 && box.x + box.width <= 390 && box.y >= 0 && box.y + box.height <= 780, "Telefonda pencere ekrana sığıyor");
await shot("5-telefon");

check(errors.length === 0, `Sayfa hatası yok ${errors.join(" / ")}`);
await browser.close();
process.exit(fail ? 1 : 0);
