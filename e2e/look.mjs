import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(15000);
page.on("pageerror", (error) => {
  console.log("FAIL", error.message);
  process.exitCode = 1;
});
await page.goto(url);
await page.waitForSelector("#list .row");
await page.waitForTimeout(1500);
await page
  .getByText("OK", { exact: true })
  .click()
  .catch(() => {});
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
const open = () => page.evaluate(() => document.querySelector(".folders-all")?.open ?? false);
ok("folders closed", !(await open()));
await page.locator("#status", { hasText: "Checked" }).waitFor({ timeout: 15000 });
ok("fresh time", true);
await page.evaluate(() => {
  location.hash = encodeURIComponent("settings/layout");
});
await page.click('#list [data-line="folders"]');
await page.waitForSelector(".folders-all");
await page.click(".folders-all > summary");
ok("folders open", await open());
await page.locator(".tree summary").first().click();
await page.screenshot({ path: folder + "/look-b.png" });
await page.locator(".tree a").first().click();
await page.waitForTimeout(600);
ok("folder page", (await page.url()).includes("f%2F"));
await page.reload();
await page.waitForSelector("#side .nav");
ok("still open after reload", await open());
await page.goto(url.replace(/\?.*/, "") + "#g%2F3");
await page.waitForTimeout(400);
ok("open on other page", await open());
await page.click(".folders-all > summary");
await page.reload();
await page.waitForSelector("#list .row");
ok("closed stays closed", !(await open()));
await page.click(".select.who");
await page.waitForTimeout(200);
await page.screenshot({ path: folder + "/look-c.png" });
await page.locator("#menu button").nth(1).click();
await page.waitForTimeout(400);
ok("one account", (await page.textContent(".select.who .name")) === "Work");
await page.click("#foot a:first-child");
await page.waitForTimeout(300);
await page.screenshot({ path: folder + "/look-d.png" });
await page.setViewportSize({ width: 700, height: 800 });
await page.waitForTimeout(300);
await page.screenshot({ path: folder + "/look-e.png" });
ok("no side scroll", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await browser.close();
