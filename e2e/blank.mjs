import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 700 } });
page.setDefaultTimeout(8000);
let bad = 0;
const ok = (name, passed) => {
  if (!passed) bad++;
  console.log(passed ? "ok  " : "FAIL", name);
};
page.on("pageerror", (error) => ok("PAGEERROR " + error.message, false));
await page.goto(url);
await ready(page);
await page.screenshot({ path: folder + "/b0.png" });
await page.locator("#hint button").click();
await page.getByRole("button", { name: "Not now" }).click();
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(350);
};
const text = async () =>
  (
    await page
      .locator("#list .empty")
      .innerText()
      .catch(() => "-")
  ).replace(/\n+/g, " | ");
await page.locator(".row .acts .ib").nth(3).click();
await page.locator("#toast.waits").waitFor();
await page.waitForTimeout(700);
await page.screenshot({ path: folder + "/b1.png" });
await page.locator("#toast", { hasText: "archived" }).waitFor();
await page.screenshot({ path: folder + "/b2.png" });
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await page.locator("#toast", { hasText: "put back" }).waitFor();
await goTo("g/2/Health");
console.log(await text());
await page.screenshot({ path: folder + "/b3.png" });
await page.route("**/api/inside?**", async (route) => {
  await new Promise((resolve) => setTimeout(resolve, 900));
  await route.fulfill({ json: { total: 0, items: [] } });
});
await goTo("inbox");
await page.locator("#q").fill("zzqqxx");
await page.keyboard.press("Enter");
await page.waitForTimeout(400);
console.log(await text());
await page.waitForTimeout(900);
console.log(await text());
await page.screenshot({ path: folder + "/b4.png" });
await page.getByRole("button", { name: "Search in spam" }).click();
await page.waitForTimeout(400);
console.log(await text());
await page.getByRole("button", { name: "Clear the search" }).last().click();
await page.route("**/api/mails?**", (route) => route.fulfill({ json: { total: 0, items: [], keys: {} } }));
await page.route("**/api/place", (route) => route.fulfill({ json: { total: 0, items: [] } }));
await page.route("**/api/unsubs", (route) => route.fulfill({ json: [] }));
let mode = "";
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  state.rows = [];
  state.batches = [];
  state.accounts.forEach((first, i) => {
    first.fromName = "Alex Doe";
    if (mode === "dead" || (mode === "one" && !i)) {
      first.lastError = "login failed";
      if (mode === "dead") first.lastScan = 0;
    }
  });
  await route.fulfill({ json: state });
});
await page.reload();
await page.waitForTimeout(1500);
for (const hash of [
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
  await goTo(hash);
  const oneText = await text();
  console.log(hash, oneText);
  ok(hash, /\|/.test(oneText) && !/blank-|\{/.test(oneText));
}
await page.screenshot({ path: folder + "/b5.png" });
await page.locator("#me .who").click();
await page.getByRole("option", { name: /^Work/ }).click();
await page.waitForTimeout(300);
ok("other accounts", /Show all accounts/.test(await text()));
await page.getByRole("button", { name: "Show all accounts" }).click();
mode = "one";
await page.reload();
await page.waitForTimeout(1500);
console.log("one:", await page.locator("#signal").innerText());
await page.screenshot({ path: folder + "/b6.png" });
mode = "dead";
await page.reload();
await page.waitForTimeout(1500);
await goTo("inbox");
console.log("dead:", await text(), await page.locator("#signal").innerText());
await page.setViewportSize({ width: 390, height: 700 });
await page.locator("#status").click();
await page.locator("#toast:visible").waitFor();
await page.screenshot({ path: folder + "/b7.png" });
ok("no overflow", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
process.exit(bad ? 1 : 0);
