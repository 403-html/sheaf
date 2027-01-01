import { chromium } from "playwright";
const url = process.argv[3];
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 800 } });
const reqs = [];
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
for (let i = 0; i < 3; i++) {
  const oneStart = Date.now();
  await page.reload({ waitUntil: "commit" });
  await page.locator(".row").first().waitFor();
  console.log("reload to first row ms", Date.now() - oneStart);
  await page.waitForTimeout(1500);
}
page.on("request", (request) =>
  reqs.push(
    request
      .url()
      .replace(/.*\/api/, "api")
      .slice(0, 60),
  ),
);
await page.evaluate(() => {
  window.long = [];
  new PerformanceObserver((line) =>
    line.getEntries().forEach((node) => window.long.push(Math.round(node.duration))),
  ).observe({
    entryTypes: ["longtask"],
  });
});
for (const hash of ["g/3", "g/6", "inbox", "unread", "rules", "settings/layout", "g/3"]) {
  const oneStart = await page.evaluate(async (target) => {
    const otherStart = performance.now();
    location.hash = encodeURIComponent(target);
    await new Promise((resolve) => setTimeout(resolve, 0));
    const node = document.querySelector("#list");
    await new Promise((resolve) => {
      const mail = new MutationObserver(() => {
        mail.disconnect();
        resolve();
      });
      mail.observe(node, { childList: true, subtree: true });
      setTimeout(resolve, 1000);
    });
    return Math.round(performance.now() - otherStart);
  }, hash);
  await page.waitForTimeout(300);
  console.log("page", hash, oneStart, "nodes", await page.evaluate(() => document.querySelectorAll("*").length));
}
await page.evaluate(() => {
  location.hash = "inbox";
});
await page.waitForTimeout(400);
reqs.length = 0;
console.log("long before", await page.evaluate(() => window.long.splice(0)));
await page.locator(".row.mail").first().hover();
await page.locator(".row.mail").first().getByRole("button", { name: "Archive" }).click();
const start = Date.now();
await page.locator("#toast", { hasText: "archived" }).waitFor();
console.log("archive total ms", Date.now() - start);
await page.waitForTimeout(300);
console.log(reqs.join(" | "));
console.log("long tasks", await page.evaluate(() => window.long));
reqs.length = 0;
await page.locator("#status").click();
await page.waitForTimeout(2500);
console.log("scan:", reqs.join(" | "));
console.log("long", await page.evaluate(() => window.long));
await browser.close();
