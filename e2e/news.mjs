import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage();
page.setDefaultTimeout(8000);
const ok = (oneName, passed) => {
  console.log(passed ? "ok  " : "FAIL", oneName);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
let scans = 0;
let asks = 0;
let name = 4;
let hold = null;
page.on("request", (request) => {
  if (request.url().endsWith("/api/scan")) scans++;
});
await page.route("**/api/news*", async (route) => {
  asks++;
  const since = +new URL(route.request().url()).searchParams.get("since");
  if (since === name)
    await new Promise((resolve) => {
      hold = resolve;
    });
  await route.fulfill({ json: name });
});
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.waitForTimeout(2500);
ok("one scan at the start", scans === 1 && asks === 2);
name = 5;
hold();
await page.waitForTimeout(3000);
ok("news starts a scan", scans === 2);
ok("waits again", asks === 3);
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
