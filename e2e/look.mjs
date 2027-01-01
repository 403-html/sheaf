import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
p.setDefaultTimeout(15000);
p.on("pageerror", (e) => {
  console.log("FAIL", e.message);
  process.exitCode = 1;
});
await p.goto(url);
await p.waitForSelector("#list .row");
await p.waitForTimeout(1500);
await p
  .getByText("OK", { exact: true })
  .click()
  .catch(() => {});
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
const open = () => p.evaluate(() => document.querySelector(".folders-all")?.open ?? false);
ok("folders closed", !(await open()));
await p.locator("#status", { hasText: "Checked" }).waitFor({ timeout: 15000 });
ok("fresh time", true);
await p.evaluate(() => {
  location.hash = encodeURIComponent("settings/layout");
});
await p.click('#list [data-line="folders"]');
await p.waitForSelector(".folders-all");
await p.click(".folders-all > summary");
ok("folders open", await open());
await p.locator(".tree summary").first().click();
await p.screenshot({ path: S + "/look-b.png" });
await p.locator(".tree a").first().click();
await p.waitForTimeout(600);
ok("folder page", (await p.url()).includes("f%2F"));
await p.reload();
await p.waitForSelector("#side .nav");
ok("still open after reload", await open());
await p.goto(url.replace(/\?.*/, "") + "#g%2F3");
await p.waitForTimeout(400);
ok("open on other page", await open());
await p.click(".folders-all > summary");
await p.reload();
await p.waitForSelector("#list .row");
ok("closed stays closed", !(await open()));
await p.click(".select.who");
await p.waitForTimeout(200);
await p.screenshot({ path: S + "/look-c.png" });
await p.locator("#menu button").nth(1).click();
await p.waitForTimeout(400);
ok("one account", (await p.textContent(".select.who .name")) === "Work");
await p.click("#foot a:first-child");
await p.waitForTimeout(300);
await p.screenshot({ path: S + "/look-d.png" });
await p.setViewportSize({ width: 700, height: 800 });
await p.waitForTimeout(300);
await p.screenshot({ path: S + "/look-e.png" });
ok("no side scroll", await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await b.close();
