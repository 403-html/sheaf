import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 420 } });
page.setDefaultTimeout(9000);
const ok = (oneName, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", oneName, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const top = () => page.locator("#list .scroll").evaluate((node) => node.scrollTop);
const rows = page.locator("#list .row.group");
const inView = async (name) =>
  page.locator("#list .row.was-open").evaluateAll((nodes, title) => {
    const rect = document.querySelector("#list .scroll").getBoundingClientRect();
    const oneRect = nodes[0]?.getBoundingClientRect();
    return (
      nodes.length === 1 &&
      nodes[0].innerText.includes(title) &&
      oneRect.top >= rect.top - 1 &&
      oneRect.bottom <= rect.bottom + 1
    );
  }, name);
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
await page.waitForTimeout(2500);
await goTo("g/3");
ok("no mark at the start", (await page.locator(".was-open").count()) === 0);
await page.locator("#list .scroll").evaluate((node) => {
  node.scrollTop = 260;
});
await page.waitForTimeout(200);
const start = await top();
const box = await page.locator("#list .scroll").boundingBox();
await page.mouse.click(box.x + 400, box.y + 150);
await page.locator(".row.mail").first().waitFor();
ok("the group starts at the top", (await top()) === 0);
const name = (await page.locator(".row.mail").first().innerText()).split("\n").find((one) => one.length > 2);
await page.locator("#list .bar button").first().click();
await rows.first().waitFor();
await page.waitForTimeout(400);
ok("same place with the button", Math.abs((await top()) - start) < 3, `${await top()} ${start}`);
ok("the row is marked and in view", await inView(name), name);
await page.screenshot({ path: folder + "/place.png" });
await page.locator("#list .row.was-open").click();
await page.locator(".row.mail").first().waitFor();
await page.goBack();
await rows.first().waitFor();
await page.waitForTimeout(400);
ok("same place with Back of the browser", Math.abs((await top()) - start) < 3, await top());
await goTo("g/6");
await goTo("g/3");
ok(
  "another visit starts at the top",
  (await top()) === 0 && (await page.locator(".was-open").count()) === 0,
  await top(),
);
await page.locator("#list .scroll").evaluate((node) => {
  node.scrollTop = 260;
});
await page.waitForTimeout(200);
await page.mouse.click(box.x + 400, box.y + 150);
await page.locator(".row.mail").first().waitFor();
await page
  .locator("#list .bar")
  .getByRole("button", { name: /^Archive/ })
  .last()
  .click();
await page.waitForTimeout(300);
if (await page.locator("#menu").isVisible()) await page.locator("#menu button").last().click();
await page.locator("#toast", { hasText: /archived/ }).waitFor();
await goTo("g/3");
ok("the place stays if the row is gone", (await top()) > 150, await top());
await browser.close();
