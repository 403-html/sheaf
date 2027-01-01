import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(600);
};
const openParcel = async () => {
  await go("inbox");
  await p.fill("#q", "parcel waits");
  await p.keyboard.press("Enter");
  await p.waitForTimeout(700);
  await p.locator("#list .row").first().click();
  await p.waitForTimeout(700);
  if (!(await p.locator("#read .sender").count())) await p.locator("#list .row.mail").first().click();
  await p.locator("#read iframe").waitFor();
  return p.locator("#read").innerText();
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
let t = await openParcel();
ok("off: no warning", !/Dangerous website/.test(t), t);
ok("off: links work", /allow-popups/.test(await p.locator("#read iframe").getAttribute("sandbox")));
await go("settings/layout");
const sw = p.locator('#list [data-word="sites"]');
await sw.click();
await p.locator("#list", { hasText: /1 websites?, updated/ }).waitFor();
ok("switch is on", (await sw.getAttribute("aria-checked")) === "true");
await sw.scrollIntoViewIfNeeded();
await p.screenshot({ path: S + "/o/sites-set.png" });
await p.reload();
await p.waitForTimeout(1000);
t = await openParcel();
ok("on: warning", /Dangerous website: pay\.bad-parcel\.example/.test(t), t);
ok("links are off", (await p.locator("#read iframe").getAttribute("sandbox")) === "");
ok("no reply", (await p.locator('#read .tools [aria-label="Reply"]').count()) === 0);
const src = await p.locator("#read iframe").getAttribute("src");
ok(
  "the server blocks links too",
  !/allow-popups/.test(await p.evaluate(async (u) => (await fetch(u)).headers.get("content-security-policy"), src)),
);
await p.screenshot({ path: S + "/o/sites-mail.png" });
await p.route(/api\/mail\/\d+$/, async (r) => {
  const j = await (await r.fetch()).json();
  j.odd = j.bad.map((x) => ({ host: "odd.example", list: "PhishDestroy" }));
  j.bad = [];
  await r.fulfill({ json: j });
});
await p.reload();
await p.waitForTimeout(1000);
t = await openParcel();
ok(
  "community: soft note",
  /Be careful: odd\.example is on a community list.*PhishDestroy/.test(t) && !/Dangerous website/.test(t),
  t,
);
ok("community: reply stays", (await p.locator('#read .tools [aria-label="Reply"]').count()) === 1);
await p.screenshot({ path: S + "/o/sites-odd.png" });
await go("settings/layout");
await sw.click();
await p.waitForTimeout(500);
ok("off again", (await sw.getAttribute("aria-checked")) === "false");
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
