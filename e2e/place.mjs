import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 420 } });
p.setDefaultTimeout(9000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const top = () => p.locator("#list .scroll").evaluate((e) => e.scrollTop);
const rows = p.locator("#list .row.group");
const inView = async (name) =>
  p.locator("#list .row.was-open").evaluateAll((x, name) => {
    const v = document.querySelector("#list .scroll").getBoundingClientRect();
    const r = x[0]?.getBoundingClientRect();
    return x.length === 1 && x[0].innerText.includes(name) && r.top >= v.top - 1 && r.bottom <= v.bottom + 1;
  }, name);
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await p.reload();
await rows.first().waitFor();
await p.waitForTimeout(2500);
await go("g/3");
ok("no mark at the start", (await p.locator(".was-open").count()) === 0);
await p.locator("#list .scroll").evaluate((e) => {
  e.scrollTop = 260;
});
await p.waitForTimeout(200);
const t0 = await top();
const v = await p.locator("#list .scroll").boundingBox();
await p.mouse.click(v.x + 400, v.y + 150);
await p.locator(".row.mail").first().waitFor();
ok("the group starts at the top", (await top()) === 0);
const name = (await p.locator(".row.mail").first().innerText()).split("\n").find((x) => x.length > 2);
await p.locator("#list .bar button").first().click();
await rows.first().waitFor();
await p.waitForTimeout(400);
ok("same place with the button", Math.abs((await top()) - t0) < 3, `${await top()} ${t0}`);
ok("the row is marked and in view", await inView(name), name);
await p.screenshot({ path: S + "/place.png" });
await p.locator("#list .row.was-open").click();
await p.locator(".row.mail").first().waitFor();
await p.goBack();
await rows.first().waitFor();
await p.waitForTimeout(400);
ok("same place with Back of the browser", Math.abs((await top()) - t0) < 3, await top());
await go("g/6");
await go("g/3");
ok("another visit starts at the top", (await top()) === 0 && (await p.locator(".was-open").count()) === 0, await top());
await p.locator("#list .scroll").evaluate((e) => {
  e.scrollTop = 260;
});
await p.waitForTimeout(200);
await p.mouse.click(v.x + 400, v.y + 150);
await p.locator(".row.mail").first().waitFor();
await p
  .locator("#list .bar")
  .getByRole("button", { name: /^Archive/ })
  .last()
  .click();
await p.waitForTimeout(300);
if (await p.locator("#menu").isVisible()) await p.locator("#menu button").last().click();
await p.locator("#toast", { hasText: /archived/ }).waitFor();
await go("g/3");
ok("the place stays if the row is gone", (await top()) > 150, await top());
await b.close();
