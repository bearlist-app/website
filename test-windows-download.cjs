const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, webkit } = require("playwright");

const { TEST_URL, TEST_MSI, TEST_MSIX, QA_WEBKIT, QA_OUT } = process.env;
const windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64)";
const android = "Mozilla/5.0 (Linux; Android 14) Mobile";
const link = "/downloads/" + TEST_MSI + "?platform=windows-amd64";

async function run() {
  const browser = QA_WEBKIT
    ? await webkit.launch({ executablePath: QA_WEBKIT })
    : await chromium.launch({ channel: process.env.QA_CHANNEL || "msedge" });
  const errors = [];
  async function page(userAgent, width, height, alter) {

    const p = await browser.newPage({ userAgent, viewport: { width, height } });
    p.setDefaultTimeout(10000);
    p.on("pageerror", (error) => errors.push(error.message));
    if (alter) await p.route("**/api/catalog?*", async route => {
      const response = await route.fetch();
      await route.fulfill({ response, json: alter(await response.json()) });
    });
    await p.goto(TEST_URL + "/download");
    await p.locator(".download-center").waitFor();
    return p;
  }
  async function fits(p) {
    assert(await p.evaluate(() => {
      if (document.documentElement.scrollWidth > innerWidth + 1) return false;
      return [...document.querySelectorAll(".win-store, .win-guide, .win-guide code, .dl-actions")].every(el => {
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
    const hash = hero.getByRole("button", {name:"文件校验"});
    const msi = hero.getByRole("link", {name:"下载 MSI 安装包"});
    assert.equal(await msi.getAttribute("href"), link);
    const msix = hero.getByRole("link", {name:"下载 MSIX 安装包"});
    const direct = "/downloads/" + TEST_MSIX + "?platform=windows-amd64-msix";
    assert.equal(await msix.getAttribute("href"), direct);
    assert.equal(await row.getByText("MSI", {exact:true}).getAttribute("href"), link);
    assert.equal(await row.getByText("MSIX", {exact:true}).getAttribute("href"), direct);
    assert.match(await hero.locator(".win-store").innerText(), /即将上架/);
    assert.equal(await pc.locator('a[href*="apps.microsoft.com"]').count(), 0);
    await shot(pc,"windows-direct");
    await open.click();
    await guide.getByText("即将上架").waitFor();
    assert.equal(await guide.getByRole("link").first().getAttribute("href"), link);
    assert.equal(await guide.getByRole("link").last().getAttribute("href"), direct);
    await shot(pc,"windows-guide");
    await pc.keyboard.press("Escape");
    await guide.waitFor({ state: "hidden" });
    for (const width of [320,360,390,430,760,768,820,1024,1440]) {
      await pc.setViewportSize({width, height: 850});
      await fits(pc);
      await hash.click();
      const sums = await guide.locator("code").allTextContents();
      assert.equal(sums.length,2);
      for(const [idx, target] of ["windows-amd64","windows-amd64-msix"].entries()){
        assert.equal(sums[idx],require("node:crypto").createHash("sha256").update("\x00sample-"+target).digest("hex"));
      }
      await fits(pc);
      await pc.keyboard.press("Escape");
      await open.click();
      await fits(pc);
      await guide.getByRole("button", {name:"关闭"}).click();
      if (width === 390) await shot(pc, "windows-narrow");
    }
    const [file] = await Promise.all([pc.waitForEvent("download"), msi.click()]);
    assert.equal(file.suggestedFilename(), "BearList-2.2.13-windows-amd64.msi");
    assert.equal(fs.readFileSync(await file.path(), "utf8"), "\x00sample-windows-amd64");
    const [second] = await Promise.all([pc.waitForEvent("download"), msix.click()]);
    assert.equal(second.suggestedFilename(),"BearList-2.2.13-windows-amd64.msix");
    assert.equal(fs.readFileSync(await second.path(),"utf8"),"\x00sample-windows-amd64-msix");
    const preview = await page(windows,1400,960,rows => rows.map(r =>
      r.ID === TEST_MSIX ? {...r,UnsignedMSIX:true} : r));
    assert.match(await preview.locator(".win-warning").innerText(),/未签名.*Windows 11/);
    await shot(preview,"unsigned-msix");
    for (const width of [320,390,768,1024,1400]) {
      await preview.setViewportSize({width,height:850});
      await fits(preview);
    }
    for(const selector of [".win-links", ".dl-row"]){
      const [download] = await Promise.all([preview.waitForEvent("download"),preview.locator(selector+" .win-direct").click()]);
      assert.equal(download.suggestedFilename(),"BearList-2.2.13-windows-amd64.msix");
      assert.equal(fs.readFileSync(await download.path(),"utf8"),"\x00sample-windows-amd64-msix");
      assert.equal(await preview.locator("dialog[open]").count(),0);
    }
    await preview.close();
    for (const remove of [true,false]) {
      const pending = await page(windows,1400,960,rows => rows.flatMap(r =>
        r.ID !== TEST_MSIX ? [r] : remove ? [] : [{...r,Version:"2.2.12"}]));
      assert.equal(await pending.locator(".win-pending:disabled").count(),2);
      assert.equal(await pending.locator('a[href*="windows-amd64-msix"]').count(),0);
      if (remove) await shot(pending,"windows-pending");
      for (const width of [320,390,768,850,1024]) {
        await pending.setViewportSize({width,height:850});
        await fits(pending);
      }
      await pending.close();
    }
    for (const [name,ua] of [["android",android],["iphone","iPhone Mobile"],["harmony","Android HarmonyOS Mobile"],["tablet","iPad Mobile"]]) {
      const phone = await page(ua,390,844);
      if(name==="android") await phone.getByRole("link", {name:"下载 Android 版"}).waitFor();
      else await phone.locator(".dl-hero").getByText("稍后提供").waitFor();
      for (const width of [320,360,390,430,844,1024]) {
        await phone.setViewportSize({width, height:width>=844?390:844});
        assert.doesNotMatch(await phone.locator("body").innerText(),/电脑端|Windows|macOS|Linux|MSI|微软商店/);
        assert.equal(await phone.locator('.win-store,.windows,a[href*="platform=windows"],.dl-tabs button').count(),0);
        await fits(phone);
        if(width===390||width===844)await shot(phone,name+"-mobile-"+width);
      }
      await phone.close();
    }
    assert.deepEqual(errors, []);
    console.log("MSI + MSIX downloads, unavailable and mismatched MSIX, guide, hashes and mobile layouts OK");
  } finally {
    await browser.close();
  }
}
run().catch((e) => { console.error(e); process.exitCode = 1; });
