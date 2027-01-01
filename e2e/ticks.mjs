import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 800 } });
page.setDefaultTimeout(9000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.mouse.move(5, 5);
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const rows = page.locator("#list .row");
const tick = (i) => rows.nth(i).locator(".tick");
const all = page.locator("#list .th .tick");
const title = () => page.locator("#list .bar h1").innerText();
const bar = () =>
  page.locator("#list .bar button").evaluateAll((nodes) => nodes.map((node) => node.getAttribute("aria-label")).join());
let calls = [];
let hold = 0;
await page.route("**/api/batch", async (route) => {
  calls.push(route.request().postDataJSON().steps);
  await route.continue();
});
await page.route("**/api/queued", (route) => (hold > 0 ? (hold--, route.fulfill({ json: 7 })) : route.continue()));
await page.goto(url);
await ready(page);
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await page.reload();
await rows.first().waitFor();
await page.waitForTimeout(1500);
for (const hash of ["g/3", "g/6", "g/1", "g/4", "g/5", "g/7", "inbox", "unread", "starred"]) {
  await goTo(hash);
  const oneTotal = await rows.count();
  ok(
    "a checkbox in each row and the header: " + hash,
    oneTotal > 0 && (await page.locator("#list .row .tick").count()) === oneTotal && (await all.count()) === 1,
    oneTotal,
  );
}
await goTo("g/5");
ok(
  "Single: the actions show without the mouse",
  (await rows.first().locator(".acts button").first().isVisible()) && (await rows.first().locator(".when").isVisible()),
);
console.log(
  "    ",
  await rows
    .first()
    .locator(".acts button")
    .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("aria-label")).join()),
);
await page.screenshot({ path: folder + "/ticks1.png" });
await goTo("g/3");
const total = await rows.count();
await tick(0).click();
await tick(1).click();
ok("two selected", (await title()) === "2 selected");
ok("the group did not open", (await page.evaluate(() => location.hash)).includes("g%2F3"));
console.log("    ", await bar());
await page.screenshot({ path: folder + "/ticks2.png" });
await rows.first().click({ button: "right" });
const text = await page.locator("#menu").innerText();
ok("right click acts on both", !/Open/.test(text) && /Archive once/.test(text), text);
await page.keyboard.press("Escape");
await page.waitForTimeout(200);
await page.keyboard.press("Escape");
await page.waitForTimeout(100);
ok("Esc clears", (await title()) === "Patterns", await title());
await all.click();
ok("all", (await title()) === total + " selected");
await all.click();
ok("none", (await title()) === "Patterns");
await tick(0).click();
await all.click();
ok("a click on the half state clears", (await title()) === "Patterns");
await tick(1).click();
await tick(2).click();
await tick(3).click();
await page.locator('#list .bar [aria-label="Archive once"]').click();
ok("three rows leave at once", (await rows.count()) === total - 3);
await page.locator("#toast", { hasText: "archived" }).waitFor({ timeout: 15000 });
ok(
  "one request, three steps",
  calls.length === 1 && calls[0].length === 3 && calls[0].every((wanted) => wanted.action === "once"),
);
ok("they stay away", (await rows.count()) === total - 3);
await page.locator("#toast button").first().click();
await page.locator("#toast", { hasText: /back/i }).waitFor({ timeout: 15000 });
await page.waitForTimeout(300);
ok("undo of all three", (await rows.count()) === total, await rows.count());
calls = [];
await tick(0).click();
await tick(1).click();
await page.locator('#list .bar [aria-label="Change group"]').click();
await page.locator("#menu [role=menuitem]", { hasText: "Work" }).click();
ok("change group of two", (await rows.count()) === total - 2);
await page.locator("#toast", { hasText: "2 senders" }).waitFor({ timeout: 15000 });
ok("to Work", calls[0].map((wanted) => wanted.to).join() === "HR,HR");
await goTo("g/2");
ok(
  "Protected has them, with checkboxes",
  (await rows.count()) >= 2 && (await page.locator("#list .row .tick").count()) === (await rows.count()),
  JSON.stringify(await rows.allInnerTexts()),
);
await all.click();
ok("no spam for protected", !/Spam/.test(await bar()), await bar());
await goTo("g/6");
await tick(0).click();
await tick(1).click();
await page.locator('#list .bar [aria-label^="Spam always"]').click();
const dialog = page.locator("dialog[open]");
await dialog.waitFor();
console.log("    ", (await dialog.innerText()).replace(/\n/g, " | "));
await dialog.getByRole("button", { name: "Cancel" }).click();
await page.waitForTimeout(200);
ok("cancel keeps the selection", (await title()) === "2 selected");
await goTo("g/1");
await all.click();
console.log("     1:", await bar());
await goTo("g/7");
await all.click();
console.log("     7:", await bar());
await page.setViewportSize({ width: 700, height: 700 });
await goTo("g/5");
await page.screenshot({ path: folder + "/ticks3.png" });
await goTo("g/4");
await page.screenshot({ path: folder + "/ticks4.png" });
ok("no overflow when narrow", !(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)));
await page.setViewportSize({ width: 1440, height: 800 });
hold = 3;
await page.reload();
await page.locator("#status", { hasText: "still works" }).waitFor();
ok("after a reload it tells what waits", true);
await page.locator("#toast", { hasText: "Saved" }).waitFor();
ok("and then it is done", true);
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
