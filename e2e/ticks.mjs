import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 800 } });
p.setDefaultTimeout(9000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.mouse.move(5, 5);
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const rows = p.locator("#list .row");
const tick = (i) => rows.nth(i).locator(".tick");
const all = p.locator("#list .th .tick");
const title = () => p.locator("#list .bar h1").innerText();
const bar = () => p.locator("#list .bar button").evaluateAll((x) => x.map((e) => e.getAttribute("aria-label")).join());
let calls = [];
let hold = 0;
await p.route("**/api/batch", async (r) => {
  calls.push(r.request().postDataJSON().steps);
  await r.continue();
});
await p.route("**/api/queued", (r) => (hold > 0 ? (hold--, r.fulfill({ json: 7 })) : r.continue()));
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
await p.waitForTimeout(1500);
for (const h of ["g/3", "g/6", "g/1", "g/4", "g/5", "g/7", "inbox", "unread", "starred"]) {
  await go(h);
  const n = await rows.count();
  ok(
    "a checkbox in each row and the header: " + h,
    n > 0 && (await p.locator("#list .row .tick").count()) === n && (await all.count()) === 1,
    n,
  );
}
await go("g/5");
ok(
  "Single: the actions show without the mouse",
  (await rows.first().locator(".acts button").first().isVisible()) && (await rows.first().locator(".when").isVisible()),
);
console.log(
  "    ",
  await rows
    .first()
    .locator(".acts button")
    .evaluateAll((x) => x.map((e) => e.getAttribute("aria-label")).join()),
);
await p.screenshot({ path: S + "/ticks1.png" });
await go("g/3");
const n = await rows.count();
await tick(0).click();
await tick(1).click();
ok("two selected", (await title()) === "2 selected");
ok("the group did not open", (await p.evaluate(() => location.hash)).includes("g%2F3"));
console.log("    ", await bar());
await p.screenshot({ path: S + "/ticks2.png" });
await rows.first().click({ button: "right" });
const m = await p.locator("#menu").innerText();
ok("right click acts on both", !/Open/.test(m) && /Archive once/.test(m), m);
await p.keyboard.press("Escape");
await p.waitForTimeout(200);
await p.keyboard.press("Escape");
await p.waitForTimeout(100);
ok("Esc clears", (await title()) === "Patterns", await title());
await all.click();
ok("all", (await title()) === n + " selected");
await all.click();
ok("none", (await title()) === "Patterns");
await tick(0).click();
await all.click();
ok("a click on the half state clears", (await title()) === "Patterns");
await tick(1).click();
await tick(2).click();
await tick(3).click();
await p.locator('#list .bar [aria-label="Archive once"]').click();
ok("three rows leave at once", (await rows.count()) === n - 3);
await p.locator("#toast", { hasText: "archived" }).waitFor({ timeout: 15000 });
ok(
  "one request, three steps",
  calls.length === 1 && calls[0].length === 3 && calls[0].every((s) => s.action === "once"),
);
ok("they stay away", (await rows.count()) === n - 3);
await p.locator("#toast button").first().click();
await p.locator("#toast", { hasText: /back/i }).waitFor({ timeout: 15000 });
await p.waitForTimeout(300);
ok("undo of all three", (await rows.count()) === n, await rows.count());
calls = [];
await tick(0).click();
await tick(1).click();
await p.locator('#list .bar [aria-label="Change group"]').click();
await p.locator("#menu [role=menuitem]", { hasText: "Work" }).click();
ok("change group of two", (await rows.count()) === n - 2);
await p.locator("#toast", { hasText: "2 senders" }).waitFor({ timeout: 15000 });
ok("to Work", calls[0].map((s) => s.to).join() === "HR,HR");
await go("g/2");
ok(
  "Protected has them, with checkboxes",
  (await rows.count()) >= 2 && (await p.locator("#list .row .tick").count()) === (await rows.count()),
  JSON.stringify(await rows.allInnerTexts()),
);
await all.click();
ok("no spam for protected", !/Spam/.test(await bar()), await bar());
await go("g/6");
await tick(0).click();
await tick(1).click();
await p.locator('#list .bar [aria-label^="Spam always"]').click();
const d = p.locator("dialog[open]");
await d.waitFor();
console.log("    ", (await d.innerText()).replace(/\n/g, " | "));
await d.getByRole("button", { name: "Cancel" }).click();
await p.waitForTimeout(200);
ok("cancel keeps the selection", (await title()) === "2 selected");
await go("g/1");
await all.click();
console.log("     1:", await bar());
await go("g/7");
await all.click();
console.log("     7:", await bar());
await p.setViewportSize({ width: 700, height: 700 });
await go("g/5");
await p.screenshot({ path: S + "/ticks3.png" });
await go("g/4");
await p.screenshot({ path: S + "/ticks4.png" });
ok("no overflow when narrow", !(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth)));
await p.setViewportSize({ width: 1440, height: 800 });
hold = 3;
await p.reload();
await p.locator("#status", { hasText: "still works" }).waitFor();
ok("after a reload it tells what waits", true);
await p.locator("#toast", { hasText: "Saved" }).waitFor();
ok("and then it is done", true);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
