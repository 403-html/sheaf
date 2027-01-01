import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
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
  },
  rows = p.locator("#list .row"),
  spam = (r) => r.locator('.acts [aria-label^="Spam always"]').click();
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
await p.waitForTimeout(2000);
await go("g/6");
const n = await rows.count();
await spam(rows.first());
const d = p.locator("dialog[open]");
await d.waitFor();
ok("asks at the start", (await rows.count()) === n);
await d.getByRole("button", { name: "Cancel" }).click();
await p.waitForTimeout(300);
ok("cancel keeps all", (await rows.count()) === n);
await go("settings/layout");
const w = p.locator('#list [data-word="ask"]');
ok("the switch is on", (await w.getAttribute("aria-checked")) === "true");
await w.click();
await w.scrollIntoViewIfNeeded();
await p.screenshot({ path: S + "/ask.png" });
await p.reload();
await w.waitFor();
ok("off stays after a reload", (await w.getAttribute("aria-checked")) === "false");
await go("g/6");
await rows.first().waitFor();
await spam(rows.first());
await p.waitForTimeout(300);
ok("no question, the row leaves", !(await d.count()) && (await rows.count()) === n - 1, await rows.count());
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await p.locator("#toast", { hasText: "Nothing changed" }).waitFor();
ok("Undo brings it back", (await rows.count()) === n);
await b.close();
