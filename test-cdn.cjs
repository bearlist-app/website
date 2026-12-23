const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { TEST_URL, TEST_PASSWORD, QA_OUT } = process.env;

(async () => {
  fs.mkdirSync(QA_OUT, { recursive: true });
  const browser = await chromium.launch({ channel: process.env.QA_CHANNEL || "msedge" });
  try {
    for (const width of [1440, 390]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } });
      const errors = [];
      page.setDefaultTimeout(10000);
      page.on("pageerror", (e) => errors.push(e.message));
      page.on("request", (r) => {
        if (!r.url().startsWith(TEST_URL + "/")) errors.push("Unexpected external request");
      });
      const button = (name) => page.getByRole("button", { name, exact: true });
      const domain = page.getByLabel(/自定义加速域名/);
      const preview = page.getByRole("link", { name: /试下载已发布/ });
      const save = button("保存并启用");
      const test = button("测试连接");
      await page.goto(TEST_URL + "/admin");
      await page.getByLabel("管理员密码").fill(TEST_PASSWORD);
      await button("登录").click();
      await button("对象存储").click();
      assert.equal(await domain.inputValue(), "");
      await domain.fill("http://dl.example.com/path");
      await test.click();
      await page.getByText(/请填写有效的 HTTPS 加速域名/).waitFor();
      assert(await save.isDisabled());
      await domain.fill("https://DL.example.com/");
      await test.click();
      await preview.waitFor();
      assert.match(await preview.getAttribute("href"), /^https:\/\/dl\.example\.com\/releases\/android\/[a-f0-9]+\/BearList-2\.2\.8-android\.apk$/);
      assert(await save.isEnabled());
      assert(await page.evaluate(() => document.body.scrollWidth <= innerWidth + 1));
      await page.screenshot({ path: path.join(QA_OUT, "cdn-" + width + ".png"), fullPage: true });
      await domain.fill("dl.example.com");
      assert(await save.isDisabled());
      assert(!(await preview.isVisible()));
      await test.click();
      await preview.waitFor();
      await save.click();
      await page.getByText(/新配置已生效/).waitFor();
      await page.reload();
      await button("对象存储").click();
      assert.equal(await domain.inputValue(), "dl.example.com");
      await domain.fill("");
      await test.click();
      await page.getByText(/连接测试通过，请保存/).waitFor();
      await save.click();
      await page.getByText(/新配置已生效/).waitFor();
      assert.equal(await domain.inputValue(), "");
      assert.deepEqual(errors, []);
      console.log("CDN admin", width, "passed");
      await page.close();
    }
  } finally {
    await browser.close();
  }
})().catch((e) => { console.error(e); process.exitCode = 1; });
