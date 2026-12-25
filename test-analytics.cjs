const { chromium } = require("playwright");
const assert = require("node:assert/strict");

// Use only a disposable local instance with a fresh, empty statistics database.
const { TEST_URL, TEST_PASSWORD } = process.env;
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(TEST_URL) && TEST_PASSWORD);

(async () => {
  const browser = await chromium.launch({ channel: process.env.QA_CHANNEL || "msedge" });
  try {
    const admin = await browser.newPage();
    const visitor = await browser.newPage({
      userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/128.0",
    });
    const errors = [];
    admin.on("pageerror", e => errors.push(e.message));
    const click = name => admin.getByRole("button", { name, exact: true }).click();
    const expectTotals = async expected => {
      await admin.waitForFunction(values =>
        [...document.querySelectorAll(".a-stat b")].slice(0,values.length).map(el => el.textContent).join() === values.join(),
        expected, { timeout: 12000 });
    };
    let unavailable = false, calls = 0, sample = false;
    await admin.route("**/api/admin/analytics", route => {
      calls++;
      if (unavailable) return route.fulfill({ status: 503, json: "暂时不可用" });
      if (!sample) return route.continue();
      const Day = route.request().postDataJSON().To;
      const Counts = ["windows-amd64","windows-amd64-msix","darwin-arm64","linux-amd64","android"]
        .map((Name, i) => ({ Day, Name, Kind: "file", Version: "2.2.13", N: i + 2 }));
      return route.fulfill({ json: {
        Counts, Visitors: 0, Daily: {}, Pages: {}, Views: 0,
        Active: 0, Landing: 0, Returning: 0, Converted: 0, Lost: 0,
      } });
    });
    await admin.clock.setFixedTime(new Date());
    await admin.addInitScript(() => Object.defineProperty(navigator, "doNotTrack", { value: "1" }));
    await admin.goto(TEST_URL + "/admin");
    await admin.locator("input[type=password]").fill(TEST_PASSWORD);
    await click("登录");
    await click("数据统计");
    await expectTotals(["0","0","—","0"]);
    await admin.getByText(/本机此浏览器的访问和下载/).waitFor();
    await visitor.goto(TEST_URL + "/");
    await visitor.getByRole("button", { name: "允许访客统计" }).click();
    await visitor.getByText("允许访客统计").waitFor({ state: "hidden" });
    await visitor.goto(TEST_URL + "/download");
    await visitor.reload();
    await expectTotals(["1","3","3.00","1"]);
    unavailable = true;
    await admin.getByRole("alert").filter({ hasText: "已保留上次结果" }).waitFor({ timeout: 10000 });
    await expectTotals(["1","3","3.00","1"]);
    await visitor.goto(TEST_URL + "/history");
    unavailable = false;
    await expectTotals(["1","4","4.00","1"]);
    await click("下载统计");
    await expectTotals(["0","0","0","0","0"]);
    sample = true;
    await expectTotals(["20","5","4","5","6"]);
    await admin.getByLabel("版本", { exact: true }).selectOption("2.2.13");
    await click("今天");
    await expectTotals(["20","5","4","5","6"]);
    for (const width of [320, 390, 1024, 1536]) {
      await admin.setViewportSize({ width, height: 870 });
      assert(await admin.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    }
    // Simulate the browser lifecycle and a Beijing date rollover without changing the server clock.
    const hide = hidden => admin.evaluate(value => {
      Object.defineProperty(document, "hidden", { value, configurable: true });
      document.dispatchEvent(new Event("visibilitychange"));
    }, hidden);
    await hide(true);
    const paused = calls;
    await admin.waitForTimeout(5500);
    assert.equal(calls, paused);
    const nextDay = new Date(Date.now() + 32 * 3600000).toISOString().slice(0, 10);
    await admin.clock.setFixedTime(new Date(Date.now() + 86400000));
    const resumed = admin.waitForRequest("**/api/admin/analytics", { timeout: 4500 });
    await hide(false);
    const range = (await resumed.catch(async error => { console.log(errors, calls, paused, await admin.locator(".a-hint").allTextContents()); throw error; })).postDataJSON();
    assert.deepEqual(range, { From: nextDay, To: nextDay });
    await expectTotals(["20","5","4","5","6"]);
    assert.equal(await admin.getByLabel("版本", { exact: true }).inputValue(), "2.2.13");
    await click("版本管理");
    await admin.locator(".analytics").waitFor({ state: "detached" });
    const stopped = calls;
    await admin.waitForTimeout(5500);
    assert.equal(calls, stopped);
    assert.deepEqual(errors, []);
    console.log("PASS live UV/PV, failed refresh, recovery, layouts and polling cleanup");
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
