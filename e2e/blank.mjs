import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 700 } });
p.setDefaultTimeout(8000);
let bad = 0;
const ok = (n, v) => {
  if (!v) bad++;
  console.log(v ? "ok  " : "FAIL", n);
};
p.on("pageerror", (e) => ok("PAGEERROR " + e.message, false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.screenshot({ path: S + "/b0.png" });
await p.locator("#hint button").click();
await p.getByRole("button", { name: "Not now" }).click();
const go = async (h) => {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(350);
  },
  e = async () =>
    (
      await p
        .locator("#list .empty")
        .innerText()
        .catch(() => "-")
    ).replace(/\n+/g, " | ");
await p.locator(".row .acts .ib").nth(3).click();
await p.locator("#toast.waits").waitFor();
await p.waitForTimeout(700);
await p.screenshot({ path: S + "/b1.png" });
await p.locator("#toast", { hasText: "archived" }).waitFor();
await p.screenshot({ path: S + "/b2.png" });
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await p.locator("#toast", { hasText: "put back" }).waitFor();
await go("g/2/Health");
console.log(await e());
await p.screenshot({ path: S + "/b3.png" });
await p.route("**/api/inside?**", async (r) => {
  await new Promise((f) => setTimeout(f, 900));
  await r.fulfill({ json: { total: 0, items: [] } });
});
await go("inbox");
await p.locator("#q").fill("zzqqxx");
await p.keyboard.press("Enter");
await p.waitForTimeout(400);
console.log(await e());
await p.waitForTimeout(900);
console.log(await e());
await p.screenshot({ path: S + "/b4.png" });
await p.getByRole("button", { name: "Search in spam" }).click();
await p.waitForTimeout(400);
console.log(await e());
await p.getByRole("button", { name: "Clear the search" }).last().click();
await p.route("**/api/mails?**", (r) => r.fulfill({ json: { total: 0, items: [], keys: {} } }));
await p.route("**/api/place", (r) => r.fulfill({ json: { total: 0, items: [] } }));
await p.route("**/api/unsubs", (r) => r.fulfill({ json: [] }));
let mode = "";
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  s.rows = [];
  s.batches = [];
  s.accounts.forEach((a, i) => {
    a.fromName = "Alex Doe";
    if (mode === "dead" || (mode === "one" && !i)) {
      a.lastError = "login failed";
      if (mode === "dead") a.lastScan = 0;
    }
  });
  await r.fulfill({ json: s });
});
await p.reload();
await p.waitForTimeout(1500);
for (const h of [
  "g/1",
  "g/2",
  "g/3",
  "g/4",
  "g/5",
  "g/6",
  "g/7",
  "unread",
  "starred",
  "unsub",
  "sent",
  "drafts",
  "archive",
  "trash",
  "rules/yours",
  "log",
  "inbox",
]) {
  await go(h);
  const t = await e();
  console.log(h, t);
  ok(h, /\|/.test(t) && !/blank-|\{/.test(t));
}
await p.screenshot({ path: S + "/b5.png" });
await p.locator("#me .who").click();
await p.getByRole("option", { name: /^Work/ }).click();
await p.waitForTimeout(300);
ok("other accounts", /Show all accounts/.test(await e()));
await p.getByRole("button", { name: "Show all accounts" }).click();
mode = "one";
await p.reload();
await p.waitForTimeout(1500);
console.log("one:", await p.locator("#signal").innerText());
await p.screenshot({ path: S + "/b6.png" });
mode = "dead";
await p.reload();
await p.waitForTimeout(1500);
await go("inbox");
console.log("dead:", await e(), await p.locator("#signal").innerText());
await p.setViewportSize({ width: 390, height: 700 });
await p.locator("#status").click();
await p.locator("#toast:visible").waitFor();
await p.screenshot({ path: S + "/b7.png" });
ok("no overflow", await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
process.exit(bad ? 1 : 0);
