const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const path = require("node:path");
const { TEST_URL, TEST_PASSWORD, QA_OUT, QA_CHANNEL } = process.env;
(async () => {
  const browser = await chromium.launch({
    channel: QA_CHANNEL || "msedge",
    headless: true,
  });
  try {
    const p = await browser.newPage();
    p.setDefaultTimeout(6000);
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    await p.goto(TEST_URL + "/admin");
    await p.getByLabel("管理员密码").fill(TEST_PASSWORD);
    const click = (name) =>
      p.getByRole("button", { name, exact: true }).click();
    await click("登录");
    const card = p.getByRole("region", { name: "版本 2.2.6" });
    await card.waitFor();
    assert.equal(await p.locator("section.review-card").count(), 2);
    assert.equal(await card.getByRole("tab").count(), 3);
    await card.getByRole("tab", { name: /Windows x64/ }).press("ArrowRight");
    assert.equal(
      await card.getByText("查看").getAttribute("href"),
      "/history?id=darwin-arm64-2.2.6",
    );
    assert.equal(
      await p
        .getByRole("region", { name: "版本 2.2.5" })
        .getByText("查看")
        .getAttribute("href"),
      "/history?id=windows-amd64-2.2.5",
    );
    await card.getByText("编辑说明").click();
    await p.locator(".editor h3").filter({ hasText: "darwin-arm64" }).waitFor();
    await p.locator(".editor").getByText("取消").click();
    const prompt = p.waitForEvent("dialog").then(async (d) => {
      const msg = d.message();
      await d.dismiss();
      return msg;
    });
    await card.getByText("撤回").click();
    assert.match(await prompt, /macOS.*2.2.6/);
    const shot = async (name) => {
      await p.evaluate(() => window.scrollTo(0, 0));
      if (QA_OUT)
        await p.screenshot({
          path: path.join(QA_OUT, name + ".png"),
          fullPage: true,
        });
      assert(
        await p.evaluate(() => document.body.scrollWidth <= innerWidth + 1),
        name + " overflow",
      );
    };
    for (const width of [1440, 390, 320]) {
      await p.setViewportSize({ width, height: 900 });
      await shot("versions-" + width);
    }
    await p.setViewportSize({ width: 1440, height: 900 });
    await p.locator("details").getByRole("tab", { name: "Linux x64" }).click();
    await click("拒绝草稿");
    const submit = p.getByRole("button", { name: "确认拒绝全部平台（3）" });
    await p.getByLabel("拒绝原因").fill("   ");
    assert(await submit.isDisabled());
    await click("取消");
    await click("拒绝草稿");
    await p.getByLabel("拒绝原因").fill("请补充 Linux 安装环境说明");
    await shot("reject");
    await submit.click();
    await p.getByText("已拒绝", { exact: true }).waitFor();
    await p.reload();
    await p.locator("details summary").filter({ hasText: "已拒绝" }).click();
    await p.getByText(/请补充 Linux 安装环境说明/).waitFor();
    assert.equal(
      await p.getByRole("button", { name: /确认发布|拒绝草稿/ }).count(),
      0,
    );
    await click("上传新版本");
    const input = p.locator("input[type=file]");
    assert.match(await input.getAttribute("accept"), /\.msix/);
    const pkg = (ext) => ({
      name: "BearList-2.2.13-windows-amd64." + ext,
      mimeType: "application/octet-stream", buffer: Buffer.from("test")
    });
    await input.setInputFiles([pkg("msix"), pkg("msi")]);
    await p.locator(".package-name").filter({hasText:"Windows x64 · MSIX"}).waitFor();
    assert.equal(await p.locator(".package-name").count(),2);
    await p.getByLabel("构建号").fill("20213");
    await p.locator("input[name=title]").fill("Windows 双安装包");
    await p.locator("textarea[name=changes]").fill("新增 MSIX 下载");
    await p.locator("textarea[name=features]").fill("任务管理");
    await click("上传并保存草稿");
    await p.getByText(/缺少 windows-amd64-msix.json/).waitFor();
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
