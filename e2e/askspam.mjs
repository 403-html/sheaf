import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(9000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const rows = page.locator("#list .row");
const spam = (row) => row.locator('.acts [aria-label^="Spam always"]').click();
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await page.reload();
await rows.first().waitFor();
await page.waitForTimeout(2000);
await goTo("g/6");
const total = await rows.count();
await spam(rows.first());
const dialog = page.locator("dialog[open]");
await dialog.waitFor();
ok("asks at the start", (await rows.count()) === total);
await dialog.getByRole("button", { name: "Cancel" }).click();
await page.waitForTimeout(300);
ok("cancel keeps all", (await rows.count()) === total);
await goTo("settings/layout");
const warning = page.locator('#list [data-word="ask"]');
ok("the switch is on", (await warning.getAttribute("aria-checked")) === "true");
await warning.click();
await warning.scrollIntoViewIfNeeded();
await page.screenshot({ path: folder + "/ask.png" });
await page.reload();
await warning.waitFor();
ok("off stays after a reload", (await warning.getAttribute("aria-checked")) === "false");
await goTo("g/6");
await rows.first().waitFor();
await spam(rows.first());
await page.waitForTimeout(300);
ok("no question, the row leaves", !(await dialog.count()) && (await rows.count()) === total - 1, await rows.count());
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await page.locator("#toast", { hasText: "Nothing changed" }).waitFor();
ok("Undo brings it back", (await rows.count()) === total);
await browser.close();
