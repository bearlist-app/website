const { chromium } = require("playwright"),
  assert = require("node:assert/strict"),
  fs = require("fs");
const url = process.env.TEST_URL,
  out = process.env.QA_OUT;
fs.mkdirSync(out, { recursive: true });
(async () => {
  const browser = await chromium.launch({
    channel: process.env.QA_CHANNEL || "msedge",
    headless: true,
  });
  try {
    const errors = [];
    async function page(width, height, ua) {
      const p = await browser.newPage({
        viewport: { width, height },
        userAgent: ua,
      });
      p.setDefaultTimeout(12000);
      p.on("pageerror", (e) => errors.push(e.message));
      p.on("console", (m) => {
        if (m.type() === "error" && !/401/.test(m.text()))
          errors.push(m.text());
      });
      return p;
    }
    const open = async (p, path) => {
      await p.goto(url + path);
      await p.waitForLoadState("networkidle");
    };
    const shot = async (p, n) => {
      await p.screenshot({ path: out + "/" + n + ".png", fullPage: true });
      assert(
        await p.evaluate(() => document.body.scrollWidth <= innerWidth + 1),
        n + " overflow",
      );
      console.log(n, "pass");
    };
    const button = (p, name) => p.getByRole("button", { name, exact: true });
    const pc = await page(
      1536,
      1024,
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/130.0",
    );
    await open(pc, "/");
    await shot(pc, "home");
    await button(pc, "日历与看板").click();
    await pc.getByText("换个视角，安排日程").waitFor();
    await pc.getByText("其他平台").click();
    await pc.waitForLoadState("networkidle");
    await shot(pc, "download");
    assert.equal(await pc.locator('a[href="/deploy"]').count(), 0);
    assert.doesNotMatch(await pc.innerText("body"), /自建|部署指南|Docker/);
    await pc.getByText("SHA-256").first().click();
    assert((await pc.locator("code").textContent()).length === 64);
    const dl = pc.waitForEvent("download");
    await pc.getByText("下载 Windows 版").click();
    assert.match((await dl).suggestedFilename(), /\.msi$/);
    await open(pc, "/history");
    await pc.getByLabel("平台").selectOption("");
    await shot(pc, "history");
    await button(pc, "完整功能清单").click();
    await pc.getByText(/四象限与时间线/).first().waitFor();
    await pc.locator("input").fill("不存在");
    await pc.getByText("没有匹配的版本").waitFor();
    await pc.locator("input").fill("四象限");
    await pc.getByText("v2.2.0", { exact: false }).first().waitFor();
    await pc.setViewportSize({ width: 390, height: 844 });
    await open(pc, "/");
    await shot(pc, "narrow");
    assert((await pc.innerText("body")).includes("Windows"));
    for (const [os, ua, w, h] of [
      ["android", "Mozilla/5.0 (Linux; Android 14) Mobile", 390, 844],
      ["ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17) Mobile", 375, 812],
      ["tablet", "Mozilla/5.0 (iPad; CPU OS 17) Mobile", 1024, 768],
      ["harmony", "Mozilla/5.0 (Linux; Android; HarmonyOS) Mobile", 390, 844],
    ]) {
      const p = await page(w, h, ua);
      for (const [name, path] of [
        ["home", "/"],
        ["download", "/download"],
        ["history", "/history?id=unknown"],
      ]) {
        await open(p, path);
        await shot(p, os + name);
        if (name === "download") {
          const center = p.locator(".download-center");
          assert.equal(
            (await center
              .locator(".dl-later")
              .filter({ hasText: "稍后提供" })
              .count()) >= 2,
            true,
          );
          assert.equal(
            await center
              .locator(".dl-row")
              .filter({ hasText: /HarmonyOS|iOS/ })
              .locator("a")
              .count(),
            0,
          );
          if (os === "android") {
            const apk = p.waitForEvent("download");
            await p.getByText("下载 Android 版").click();
            assert.match((await apk).suggestedFilename(), /\.apk$/);
          } else {
            await p.locator(".dl-hero").getByText("稍后提供").waitFor();
          }
          if (w < 760) {
            await button(p, "电脑端").click();
            await p.locator(".dl-row").filter({ hasText: "Windows" }).waitFor();
            await button(p, "手机端").click();
          }
        } else {
          assert.doesNotMatch(
            await p.locator("main, .sky").first().innerText(),
            /Windows|Linux|macOS|网页|PWA|自建|桌面|MSI|Docker/,
          );
        }
        if (name === "history" && os !== "harmony")
          assert(
            (await p.innerText("body")).includes(
              os === "android" ? "v2.2.0" : "暂无版本记录",
            ),
          );
      }
      await p.close();
    }
    const ad = await page(1536, 1024);
    await open(ad, "/admin");
    await ad.locator("input[type=password]").fill(process.env.TEST_PASSWORD);
    await button(ad, "登录").click();
    await button(ad, "对象存储").click();
    await shot(ad, "cos");
    await button(ad, "测试连接").click();
    await ad.getByText(/连接测试通过/).waitFor();
    await ad.getByLabel("访问凭证").selectOption("managed");
    const id = ad.getByLabel("SecretId"),
      sk = ad.locator("#cos-secret");
    const save = button(ad, "保存并启用"),
      test = button(ad, "测试连接");
    assert(await save.isDisabled());
    await id.fill("AKIDbrowser1234");
    await sk.fill("mock-secret-for-local-test");
    await button(ad, "显示密钥").click();
    assert.equal(await sk.getAttribute("type"), "text");
    await test.click();
    await save.waitFor();
    await ad.getByText(/连接测试通过/).waitFor();
    assert.equal(await sk.getAttribute("type"), "password");
    await id.fill("AKIDbrowser5678");
    assert(await save.isDisabled());
    await test.click();
    await save.click();
    await ad.getByText(/新配置已生效/).waitFor();
    assert.equal(await sk.inputValue(), "");
    assert.equal(await id.inputValue(), "");
    assert.match(await id.getAttribute("placeholder"), /••••5678/);
    await shot(ad, "cos-managed");
    await ad.reload();
    await button(ad, "对象存储").click();
    assert.equal(await sk.inputValue(), "");
    assert.match(await id.getAttribute("placeholder"), /••••5678/);
    await test.click();
    await ad.getByText(/连接测试通过/).waitFor();
    await button(ad, "数据备份").click();
    await ad.getByRole("switch").click();
    await button(ad, "保存设置").click();
    await ad.getByText("备份设置已保存").waitFor();
    await button(ad, "立即备份").click();
    await ad.getByText("已验证").waitFor();
    await button(ad, "操作日志").click();
    await button(ad, "数据备份").click();
    await shot(ad, "backup");
    await button(ad, "版本管理").click();
    await shot(ad, "admin");
    await button(ad, "编辑说明").first().click();
    await ad.getByLabel("标题").fill("新的版本说明");
    await button(ad, "保存说明").click();
    await ad.getByText("说明已更新").waitFor();
    await button(ad, "发布令牌").click();
    await ad.getByPlaceholder("例如 Jenkins").fill("Browser");
    await button(ad, "创建令牌").click();
    await ad.getByText(/请立即复制/).waitFor();
    await button(ad, "数据备份").click();
    const confirm = async (d) => {
      if (d.type() === "prompt") await d.accept("恢复");
      else await d.accept();
    };
    ad.on("dialog", confirm);
    await button(ad, "恢复").first().click();
    await button(ad, "登录").waitFor();
    await ad.locator("input[type=password]").fill(process.env.TEST_PASSWORD);
    await button(ad, "登录").click();
    await button(ad, "版本管理").click();
    await ad
      .getByText("账号切换与签名更新", { exact: false })
      .first()
      .waitFor();
    assert(!(await ad.innerText("body")).includes("新的版本说明"));
    await button(ad, "退出登录").click();
    await button(ad, "登录").waitFor();
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
