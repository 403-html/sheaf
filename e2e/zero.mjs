import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const post = (address, data) =>
  page.evaluate(
    async ([oneAddress, value]) => {
      await fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      });
    },
    [address, data],
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await post("pref", { Name: "intro", Value: "2" });
await post("builtin", { Name: "School", off: true });
await post("builtin", { Name: "Bank", auto: true });
await page.reload();
await page.locator("#list .row").first().waitFor();
const all = async () =>
  (await page.locator("#side .kind").allInnerTexts()).map((one) => one.replace(/\s+/g, " ").trim());
await page.evaluate(() => {
  location.hash = "g%2F2";
});
await page.waitForTimeout(500);
let index = await all();
if (!index.length) {
  await page.locator("#side .fold-btn, #side [aria-expanded]").first().click();
  await page.waitForTimeout(400);
  index = await all();
}
ok(
  "all groups that are on, with 0",
  ["Security 0", "Work 0", "Bank 14", "Health 0", "Government 0"].every((one) => index.includes(one)),
  index.join("|"),
);
ok("a group that is off is not there", !index.some((one) => /School/.test(one)), index.join("|"));
await page.locator("#list .row", { hasText: "mBank" }).locator(".acts button").last().click();
await page.locator("#side .kind", { hasText: /Bank\s*0/ }).waitFor({ timeout: 15000 });
ok("Bank stays with 0 after Archive", true);
await page.screenshot({ path: folder + "/zero.png", clip: { x: 0, y: 0, width: 700, height: 640 } });
await browser.close();
