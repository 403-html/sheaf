// The quick groups need space: one line in each row, and the next row comes under the mouse.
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
const goTo = (address) =>
  page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, address);
const rows = page.locator("#list .row");
const height = () => rows.first().evaluate((node) => node.getBoundingClientRect().height);
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await goTo("g/3");
await rows.first().waitFor();
const before = await height();
await goTo("settings/layout");
await page.locator('#list [data-word="quick"]').click();
for (const group of [3, 2, 6, 4, 1]) {
  await goTo("g/" + group);
  await page.locator(`#side [aria-current="page"][href="#g%2F${group}"]`).waitFor();
  const places = await rows.evaluateAll((nodes) =>
    nodes.map((node) => {
      const cell = node.querySelector(".at-acts").getBoundingClientRect();
      const tools = [...node.querySelectorAll(".acts button")].map((tool) => tool.getBoundingClientRect());
      const lines = new Set(tools.map((tool) => tool.top + tool.height / 2)).size;
      return tools[0].left >= cell.left - 0.5 && tools.at(-1).right <= cell.right + 0.5 && lines === 1;
    }),
  );
  ok("one line inside the column, group " + group, places.every(Boolean), places.join());
}
await goTo("g/3");
await rows.first().locator(".quick").first().waitFor();
ok("the row is as high as before", (await height()) === before, await height());
await page.screenshot({ path: folder + "/quick.png" });
const total = await rows.count();
const spot = await rows.first().locator('.quick[aria-label="Bank"]').boundingBox();
for (let i = 1; i <= 3; i++) {
  await page.mouse.click(spot.x + 8, spot.y + 8);
  await page.waitForFunction((left) => document.querySelectorAll("#list .row").length === left, total - i);
}
ok("three clicks at one place move three rows", (await rows.count()) === total - 3);
await page.setViewportSize({ width: 700, height: 700 });
ok("no overflow when narrow", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await browser.close();
