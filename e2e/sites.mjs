import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(600);
};
const openParcel = async () => {
  await goTo("inbox");
  await page.fill("#q", "parcel waits");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(700);
  await page.locator("#list .row").first().click();
  await page.waitForTimeout(700);
  if (!(await page.locator("#read .sender").count())) await page.locator("#list .row.mail").first().click();
  await page.locator("#read iframe").waitFor();
  return page.locator("#read").innerText();
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
let text = await openParcel();
ok("off: no warning", !/Dangerous website/.test(text), text);
ok("off: links work", /allow-popups/.test(await page.locator("#read iframe").getAttribute("sandbox")));
await goTo("settings/layout");
const toggle = page.locator('#list [data-word="sites"]');
await toggle.click();
await page.locator("#list", { hasText: /1 websites?, updated/ }).waitFor();
ok("switch is on", (await toggle.getAttribute("aria-checked")) === "true");
await toggle.scrollIntoViewIfNeeded();
await page.screenshot({ path: folder + "/o/sites-set.png" });
await page.reload();
await page.waitForTimeout(1000);
text = await openParcel();
ok("on: warning", /Dangerous website: pay\.bad-parcel\.example/.test(text), text);
ok("links are off", (await page.locator("#read iframe").getAttribute("sandbox")) === "");
ok("no reply", (await page.locator('#read .tools [aria-label="Reply"]').count()) === 0);
const src = await page.locator("#read iframe").getAttribute("src");
ok(
  "the server blocks links too",
  !/allow-popups/.test(
    await page.evaluate(async (address) => (await fetch(address)).headers.get("content-security-policy"), src),
  ),
);
await page.screenshot({ path: folder + "/o/sites-mail.png" });
await page.route(/api\/mail\/\d+$/, async (route) => {
  const state = await (await route.fetch()).json();
  state.odd = state.bad.map((one) => ({ host: "odd.example", list: "PhishDestroy" }));
  state.bad = [];
  await route.fulfill({ json: state });
});
await page.reload();
await page.waitForTimeout(1000);
text = await openParcel();
ok(
  "community: soft note",
  /Be careful: odd\.example is on a community list.*PhishDestroy/.test(text) && !/Dangerous website/.test(text),
  text,
);
ok("community: reply stays", (await page.locator('#read .tools [aria-label="Reply"]').count()) === 1);
await page.screenshot({ path: folder + "/o/sites-odd.png" });
await goTo("settings/layout");
await toggle.click();
await page.waitForTimeout(500);
ok("off again", (await toggle.getAttribute("aria-checked")) === "false");
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
