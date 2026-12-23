const { chromium } = require("playwright"),
  assert = require("node:assert/strict"),
  fs = require("node:fs"),
  path = require("node:path");
const { TEST_URL, TEST_PASSWORD, QA_PC_DIR, QA_OUT } = process.env;
(async () => {
  const browser = await chromium.launch({
    channel: process.env.QA_CHANNEL || "msedge",
    headless: true,
  });
  try {
    const p = await browser.newPage();
    p.setDefaultTimeout(10000);
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    p.on("request", (r) => {
      if (!r.url().startsWith(TEST_URL + "/")) errors.push("external request");
    });
    await p.goto(TEST_URL + "/admin");
    await p.waitForLoadState("networkidle");
    await p.getByLabel("管理员密码").fill(TEST_PASSWORD);
    const click = (name) =>
      p.getByRole("button", { name, exact: true }).click();
    await click("登录");
    await click("上传新版本");
    const load = (files) =>
      p
        .locator("input[type=file]")
        .setInputFiles(files.map((f) => path.join(QA_PC_DIR, f)));
    const files = fs
      .readdirSync(QA_PC_DIR)
      .filter((f) => /\.(msi|pkg|deb|json)$/.test(f));
    await load(files.filter((f) => f !== "windows-amd64.json"));
    await click("上传并保存草稿");
    assert(await p.locator("input[name=title]:invalid").count());
    await p.getByLabel("版本标题").fill("桌面端同步和更新");
    await p
      .getByLabel("本次更新内容")
      .fill("新增桌面端更新检查\n优化任务同步速度");
    await p
      .getByLabel("完整功能清单")
      .fill("任务清单与日历\n习惯与纪念日\n多端同步");
    await click("上传并保存草稿");
    await p.getByText(/缺少 windows-amd64.json/).waitFor();
    await load(files);
    const config = JSON.parse(
      fs.readFileSync(path.join(QA_PC_DIR, "clients.json")),
    );
    await p.waitForFunction(
      (v) => document.querySelector("input[type=number]").value === String(v),
      config.buildNumber,
    );
    assert.equal(await p.getByLabel("版本号").inputValue(), config.version);
    await p.getByLabel("版本号").fill("0.0.1");
    await click("上传并保存草稿");
    await p.getByText("版本号或构建号与 clients.json 不一致").waitFor();
    await p.getByLabel("版本号").fill(config.version);
    for (const width of [390, 1440]) {
      await p.setViewportSize({ width, height: 900 });
      if (QA_OUT)
        await p.screenshot({
          path: path.join(QA_OUT, "admin-" + width + ".png"),
          fullPage: true,
        });
      assert(
        await p.evaluate(() => document.body.scrollWidth <= innerWidth + 1),
        "overflow " + width,
      );
    }
    await p.getByText("Linux x64 · 单独填写说明").click();
    await p.getByLabel("Linux x64 更新内容").fill("优化 Linux 托盘");
    await click("上传并保存草稿");
    await p.getByText(/草稿已保存/).waitFor({ timeout: 90000 });
    await p.getByRole("button", { name: "确认发布全部平台（3）" }).waitFor();
    assert.equal(await p.getByRole("button", { name: /确认发布/ }).count(), 1);
    await p.getByText("新增桌面端更新检查", { exact: true }).waitFor();
    await p.getByRole("tab", { name: "Linux x64" }).click();
    await p.getByText("优化 Linux 托盘", { exact: true }).waitFor();
    assert.equal(
      await p.getByText("新增桌面端更新检查", { exact: true }).count(),
      0,
    );
    assert.deepEqual(errors, []);
    console.log("Admin upload and review OK");
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
