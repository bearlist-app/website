const { chromium, webkit } = require("playwright");
const jsQR = require("jsqr");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const { TEST_URL, TEST_APK, QA_OUT, QA_WEBKIT } = process.env;
const android = "Mozilla/5.0 (Linux; Android 14) Mobile";
const landing = TEST_URL + "/download?apk=" + TEST_APK;
fs.mkdirSync(QA_OUT, { recursive: true });

// Decode the rendered pixels, not the string supplied to the QR library.
async function scan(browser, svg) {
  const png = await svg.screenshot();
  const blank = await browser.newPage();
  const [w, h, pixels] = await blank.evaluate(async (base64) => {
    const img = new Image();
    img.src = "data:image/png;base64," + base64;
    await img.decode();
    const canvas = document.createElement("canvas");
    const { width, height } = img;
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    ctx.drawImage(img, 0, 0);
    return [
      width,
      height,
      Array.from(ctx.getImageData(0, 0, width, height).data),
    ];
  }, png.toString("base64"));
  await blank.close();
  return jsQR(new Uint8ClampedArray(pixels), w, h)?.data;
}

async function test() {
  const browser = QA_WEBKIT
    ? await webkit.launch({ executablePath: QA_WEBKIT })
    : await chromium.launch({ channel: process.env.QA_CHANNEL || "msedge" });
  const errors = [];
  async function page(userAgent, width = 390, height = 844) {
    const p = await browser.newPage({ userAgent, viewport: { width, height } });
    p.setDefaultTimeout(QA_WEBKIT ? 35000 : 12000);
    p.on("pageerror", (e) => errors.push(e.message));
    return p;
  }
  async function shot(p, name) {
    await p.screenshot({
      path: path.join(QA_OUT, name + ".png"),
      fullPage: true,
    });
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
      name + " overflow",
    );
  }
  try {
    const pc = await page(
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
      1440,
      960,
    );
    await pc.addInitScript(() =>
      Object.defineProperty(navigator, "clipboard", {
        value: {
          writeText: async (text) => {
            window.copied = text;
          },
        },
      }),
    );
    await pc.goto(TEST_URL + "/download");
    const row = pc.locator(".dl-row").filter({ hasText: "Android" });
    const button = row.getByRole("button", { name: "扫码下载" });
    await button.waitFor();
    assert.equal(
      await row.locator("a").getAttribute("href"),
      "/downloads/" + TEST_APK + "?platform=android",
    );
    await shot(pc, "desktop");
    await button.click();
    const dialog = pc.getByRole("dialog");
    assert.equal(await scan(browser, dialog.getByRole("img")), landing);
    await shot(pc, "qr");
    await dialog.getByText("复制下载页链接").click();
    assert.equal(await pc.evaluate(() => window.copied), landing);
    await pc.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
    await button.click();
    await dialog.getByLabel("关闭").click();
    await dialog.waitFor({ state: "hidden" });
    console.log("Desktop QR decoded, copy and close OK");

    const wx = await page(android + " MicroMessenger/8.0.48");
    await wx.addInitScript(() =>
      Object.defineProperty(navigator, "clipboard", { value: undefined }),
    );
    await wx.goto(TEST_URL + "/download");
    await wx.getByText("下载 Android 版").click();
    await wx.getByText("请在浏览器中打开").waitFor();
    assert.equal(wx.url(), landing);
    assert.equal(
      await wx.locator("header .menu, a[href^='/downloads/']").count(),
      0,
    );
    await wx.locator(".apk-nav").getByText("···").waitFor();
    await shot(wx, "wechat");
    await wx.getByText("复制下载页链接").click();
    assert.equal(await wx.locator(".apk-copy input").inputValue(), landing);
    await wx.goto(TEST_URL + "/downloads/" + TEST_APK);
    await wx.locator(".apk-guide ol").waitFor();
    assert.equal(wx.url(), landing);
    await wx.setViewportSize({ width: 320, height: 568 });
    await shot(wx, "wechat-small");
    console.log(
      "WeChat detection, direct link redirect, clipboard fallback OK",
    );

    const phone = await page(android);
    await phone.goto(landing);
    await phone.getByText("v2.2.8 · APK · 11.0 MB").waitFor();
    await shot(phone, "android");
    const [file] = await Promise.all([
      phone.waitForEvent("download"),
      phone.locator(".apk-download").click(),
    ]);
    assert.equal(file.suggestedFilename(), "BearList-2.2.8-android.apk");
    assert.equal(fs.readFileSync(await file.path(), "utf8"), "test-apk");
    await phone.goto(landing + "invalid");
    await phone.getByText("此安装包已失效").waitFor();
    assert.equal(await phone.locator(".apk-download").count(), 0);
    await shot(phone, "expired");
    for (const agent of ["iPhone Mobile", "Android HarmonyOS Mobile"]) {
      const unsupported = await page(agent);
      await unsupported.goto(landing);
      await unsupported.getByText("此安装包仅适用于 Android").waitFor();
      assert.equal(await unsupported.locator(".apk-download").count(), 0);
    }
    assert.deepEqual(errors, []);
    console.log("APK download, expired code, iOS and HarmonyOS fallback OK");
  } finally {
    await browser.close();
  }
}
test().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
