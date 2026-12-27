// Optional smoke test for tools/preview-demo.sh. Only use a loopback demo.
const assert = require("node:assert/strict");
const { chromium } = require("playwright-core");
const base = new URL("http://" + (process.env.VISITORTRACE_LISTEN || "127.0.0.1:8790"));
assert.equal(base.hostname, "127.0.0.1");
const password = process.env.VISITORTRACE_PREVIEW_PASSWORD || "VisitorTrace2026";

async function checkConsole(browser) {
  const page = await browser.newPage({ locale: "zh-CN", viewport: { width: 390, height: 800 } });
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  page.setDefaultTimeout(8000);
  await page.goto(base + "admin/login?lang=zh-CN");
  await page.fill("[name=password]", password);
  await page.click("button[type=submit]");
  await page.waitForSelector(".activity-sites");
  assert.equal(await page.locator(".week-view li").count(), 7);
  assert.equal(await page.locator(".ops-details").evaluate(el => el.open), false);
  for (const metric of ["uv", "pv"]) {
    await page.locator(`[data-week-switch] [data-value="${metric}"]`).click();
    assert(await page.locator(".week-view strong").evaluateAll((items, value) =>
      items.every(item => item.textContent === item.dataset[value]), metric));
  }
  const link = page.locator(".activity-sites article div a").first();
  const path = await link.getAttribute("href");
  const site = path.split("/").at(-2);
  await link.click();
  await page.waitForSelector(".analytics-enhanced .coverage");
  await page.click('.range-nav a[href="?range=7d"]');
  await page.waitForURL("**?range=7d");
  await page.waitForSelector(".analytics-enhanced .trend-bar", { state: "attached" });
  assert.equal(await page.locator(".trend-bar").count(), 7);
  await page.click(".custom-range summary");
  await page.fill(".custom-range [name=start]", "2026-01-05");
  await page.fill(".custom-range [name=end]", "2026-01-04");
  assert.equal(await page.locator(".custom-range form").evaluate(el => el.checkValidity()), false);
  await page.click(".analytics-heading .header-actions a");
  await page.click('.site-section-nav a[href="#settings"]');
  const name = page.locator('#settings input[name="name"]');
  await name.fill("Unsaved name");
  await page.click('.site-section-nav a[href="#integration"]');
  await page.locator("#tracker-snippet").waitFor();
  await page.goBack();
  await name.waitFor();
  assert.equal(await name.inputValue(), "Unsaved name");
  assert.equal(await page.locator("#integration").isVisible(), false);
  await page.click('.side-nav a[href="/admin/records"]');
  await page.waitForSelector(".record-list");
  assert((await page.locator(".record-list").boundingBox()).y < 800);
  await page.fill("input[name=q]", "shanghai");
  await page.click(".records-filter button");
  await page.waitForURL(/q=shanghai/);
  await page.waitForSelector(".mobile-detail summary");
  for (const text of await page.locator(".record-list tbody tr").allInnerTexts()) {
    assert.match(text, /Shanghai/);
  }
  assert.match(await page.getAttribute('a[href*="records.csv"]', "href"), /q=shanghai/);
  await page.locator(".mobile-detail summary").first().click();
  await page.locator(".mobile-detail details[open] dl").first().waitFor();
  for (const width of [320, 390, 768, 1366]) {
    await page.setViewportSize({ width, height: 800 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), 0);
  }
  assert.deepEqual(errors, []);
  await page.close();
  return site;
}

async function checkFallback(browser, site) {
  const page = await browser.newPage();
  const url = base + "public/" + site + "/analytics";
  let images = 0;
  page.on("request", request => { if (request.url().includes("analytics-map.svg")) images++; });
  await page.goto(url);
  await page.waitForSelector(".analytics-enhanced #geo-chart svg");
  assert.equal(images, 0);
  await page.route("**/assets/analytics.js*", route => route.abort());
  await page.reload();
  await page.waitForFunction(() => document.querySelector(".map-fallback img")?.naturalWidth > 0);
  assert.equal(images, 1);
  await page.close();
  const staticPage = await browser.newPage({ javaScriptEnabled: false });
  await staticPage.goto(url);
  assert(await staticPage.locator(".map-fallback img").isVisible());
  await staticPage.close();
}

async function checkTracker(browser, site) {
  for (const [mode, expected] of [["default", ["/a", "/b"]], ["navigation", ["/a", "/b", "/a"]], ["manual", ["/b", "/b", "/a"]]]) {
    const page = await browser.newPage();
    await page.addInitScript(() => {
      window.hits = [];
      window.fetch = async (_, options) => {
        window.hits.push(JSON.parse(options.body).path);
        return { ok: true };
      };
    });
    await page.route("**/a", route => route.fulfill({
      contentType: "text/html",
      body: `<script data-mode="${mode}" src="/embed/tracker.js?site_id=${site}"></script>`,
    }));
    await page.goto(base + "a");
    const hits = await page.evaluate(() => {
      for (const path of ["/b", "/b?nav=2", "/a#section"]) window.VisitorTrace.track(path);
      return Promise.all(window.hits);
    });
    assert.deepEqual(hits, expected);
    await page.close();
  }
}

// Keep writes synthetic while exercising the real scripts and sandboxed frame.
async function checkWidgetRefresh(browser, site) {
  for (const mode of ["combined", "separate", "timeout", "failed"]) {
    const page = await browser.newPage();
    page.setDefaultTimeout(6000);
    const requests = [];
    page.on("request", request => {
      if (new URL(request.url()).pathname === "/embed/widget") requests.push(request);
    });
    await page.addInitScript(() => {
      window.posts = 0;
      window.fetch = () => {
        window.posts++;
        return new Promise((resolve, reject) => {
          window.finish = ok => ok ? resolve({ ok }) : reject(new Error("offline"));
        });
      };
      navigator.sendBeacon = () => { window.posts++; return true; };
    });
    const query = `site_id=${site}&w=480&h=246`;
    const html = mode === "separate"
      ? `<iframe sandbox="allow-scripts" src="/embed/widget?${query}"></iframe><script src="/embed/tracker.js?${query}"></script>`
      : `<script src="/embed/widget.js?${query}"></script>`;
    await page.route("**/embed-test", route => route.fulfill({ contentType: "text/html", body: "<!doctype html><body>" + html }));
    await page.goto(base + "embed-test");
    const map = page.frameLocator("iframe").locator("#widget-link");
    const started = mode === "separate" || mode === "timeout";
    if (started) await map.waitFor();
    assert.equal(requests.length, started ? 1 : 0);
    const loaded = page.waitForEvent("framenavigated", frame => frame.url().includes("/embed/widget?"));
    await page.evaluate(ok => window.finish(ok), mode !== "failed");
    await loaded;
    await map.waitFor();
    const expected = started ? 2 : 1;
    assert.equal(requests.length, expected);
    const frame = page.frames().find(frame => frame.url().includes("/embed/widget?"));
    await frame.evaluate(() => {
      for (let i = 0; i < 3; i++) document.dispatchEvent(new Event("visibilitychange"));
    });
    assert.equal(requests.length, expected);
    const refreshed = page.waitForEvent("framenavigated", frame => frame.url().includes("/embed/widget?"));
    await frame.evaluate(() => {
      const now = Date.now();
      Date.now = () => now + 31000;
      window.dispatchEvent(new Event("pageshow"));
    });
    await refreshed;
    await map.waitFor();
    assert.equal(requests.length, expected + 1);
    assert.equal(await page.evaluate(() => window.posts), 1);
    await page.close();
  }
}

(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN, args: ["--no-proxy-server"] });
  try {
    const site = await checkConsole(browser);
    await checkFallback(browser, site);
    await checkTracker(browser, site);
    await checkWidgetRefresh(browser, site);
    console.log("Console, date ranges, mobile search, fallback maps, Tracker modes and widget refresh passed.");
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
