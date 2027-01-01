import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 700 } });
page.setDefaultTimeout(8000);
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await page.locator("#toast .ib").click();
let text = "Work: connecting";
await page.route("**/api/progress", (route) => route.fulfill({ json: text }));
await page.route("**/api/scan", async (route) => {
  await new Promise((resolve) => setTimeout(resolve, 3500));
  await route.continue();
});
const clip = { x: 250, y: 0, width: 1050, height: 110 };
await page.screenshot({ path: folder + "/l0.png", clip });
await page.locator("#status").hover();
await page.waitForTimeout(500);
await page.screenshot({ path: folder + "/l3.png", clip });
await page.locator("#status").click();
await page.mouse.move(600, 400);
await page.waitForTimeout(500);
await page.screenshot({ path: folder + "/l1.png", clip });
text = "Work: reading 120 of 300 new mails";
await page.waitForTimeout(1000);
await page.screenshot({ path: folder + "/l2.png", clip });
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
