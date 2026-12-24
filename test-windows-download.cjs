const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, webkit } = require("playwright");

const { TEST_URL, TEST_MSI, QA_WEBKIT, QA_OUT } = process.env;
const windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64)";
const android = "Mozilla/5.0 (Linux; Android 14) Mobile";
const link = "/downloads/" + TEST_MSI + "?platform=windows-amd64";

async function run() {
  const browser = QA_WEBKIT
    ? await webkit.launch({ executablePath: QA_WEBKIT })
    : await chromium.launch({ channel: process.env.QA_CHANNEL || "msedge" });
  const errors = [];
  async function page(userAgent, width, height) {
    const p = await browser.newPage({ userAgent, viewport: { width, height } });
    p.setDefaultTimeout(10000);
    p.on("pageerror", (error) => errors.push(error.message));
    await p.goto(TEST_URL + "/download");
    await p.locator(".download-center").waitFor();
    return p;
  }
  async function fits(p) {
    assert(await p.evaluate(() => {
      if (document.documentElement.scrollWidth > innerWidth + 1) return false;
      return [...document.querySelectorAll(".win-store, .win-guide, .hash code, .dl-actions")].every(el => {
        const r = el.getBoundingClientRect();
        return r.left >= -1 && r.right <= innerWidth + 1 && el.scrollWidth <= el.clientWidth + 1;
      });
    }), "Overflow at " + p.viewportSize().width);
  }
  async function shot(p, name) {
    if (!QA_OUT) return;
    fs.mkdirSync(QA_OUT, { recursive: true });
    await p.screenshot({ path: path.join(QA_OUT, name + ".png"), fullPage: true });
  }
  try {
    const pc = await page(windows, 1400, 960);
    const hero = pc.locator(".dl-hero");
    const row = pc.locator(".dl-row").filter({hasText:"Windows"});
    const guide = pc.getByRole("dialog");
    const open = hero.getByRole("button", {name:"安装方式怎么选？"});
    const hash = hero.getByRole("button", {name:"MSI 校验值"});
    const msi = hero.getByRole("link", {name:"下载 MSI 安装包"});
    assert.equal(await msi.getAttribute("href"), link);
    assert.equal(await row.getByRole("link").getAttribute("href"), link);
    for (const section of [hero, row]) {
      const store = section.getByRole("button", {name:/MSIX 即将上架/});
      assert(await store.isDisabled());
      assert.match(await store.innerText(), /即将上架/);
    }
    assert.equal(await pc.locator('a[href*="apps.microsoft.com"], a[href*=".msix"]').count(), 0);
    await shot(pc,"windows-pending");
    await open.click();
    await guide.getByText("即将上架").waitFor();
    assert.equal(await guide.getByRole("link").getAttribute("href"), link);
    await shot(pc,"windows-guide");
    await pc.keyboard.press("Escape");
    await guide.waitFor({ state: "hidden" });
    for (const width of [320,360,390,430,760,768,820,1024,1440]) {
      await pc.setViewportSize({width, height: 850});
      await fits(pc);
      await hash.click();
      assert.match(await hero.locator("code").innerText(), /^[a-f0-9]{64}$/);
      await fits(pc);
      await hash.click();
      await open.click();
      await fits(pc);
      await guide.getByRole("button", {name:"关闭"}).click();
      if (width === 390) await shot(pc, "windows-narrow");
    }
    const [file] = await Promise.all([pc.waitForEvent("download"), msi.click()]);
    assert.equal(file.suggestedFilename(), "BearList-2.2.13-windows-amd64.msi");
    assert.equal(fs.readFileSync(await file.path(), "utf8"), "\x00sample-windows-amd64");
    const phone = await page(android,390,844);
    await phone.getByRole("link", {name:"下载 Android 版"}).waitFor();
    await phone.getByRole("button", {name:"电脑端"}).click();
    for (const width of [320,360,390,430]) {
      await phone.setViewportSize({width, height:844});
      assert(await phone.locator(".win-store").isDisabled());
      await fits(phone);
      if (width === 390) await shot(phone, "windows-phone");
    }
    await phone.getByRole("button", {name:"手机端"}).click();
    assert.equal(await phone.locator(".win-store:visible").count(), 0);
    assert.deepEqual(errors, []);
    console.log("Windows MSI download, disabled MSIX, guide, hash and 13 viewport checks OK");
  } finally {
    await browser.close();
  }
}
run().catch((e) => { console.error(e); process.exitCode = 1; });
