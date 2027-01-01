// A list with thousands of mails: it draws only some rows, loads more while the user scrolls, and keeps its place.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const MOST_ROWS = 80; // in the page at the same time
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 700 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const list = () =>
  page.evaluate(() => {
    const table = document.querySelector("#list .table");
    const box = document.querySelector("#list .scroll").getBoundingClientRect();
    const rows = [...table.querySelectorAll(".row")];
    const index = (row) => Number(row.getAttribute("aria-rowindex")) - 2;
    const seen = rows.filter((row) => {
      const place = row.getBoundingClientRect();
      return place.bottom > box.top + 34 && place.top < box.bottom;
    });
    return {
      total: Number(table.getAttribute("aria-rowcount")) - 1,
      drawn: rows.length,
      heights: new Set(rows.map((row) => row.getBoundingClientRect().height)).size,
      first: index(seen[0]),
      last: index(seen.at(-1)),
      inOrder: rows.every((row, i) => !i || index(row) === index(rows[i - 1]) + 1),
    };
  });
const check = async (name) => {
  const now = await list();
  ok(name, now.drawn <= MOST_ROWS && now.heights === 1 && now.inOrder && now.first >= 0, JSON.stringify(now));
  return now;
};
const scroll = (to) =>
  page.locator("#list .scroll").evaluate(async (node, top) => {
    node.scrollTop = top;
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  }, to);
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.locator("#hint button.quiet").click(); // Escape would close this hint first
await page.route("**/api/mails?*offset=200*", (route) => route.abort());
await page.locator("#side .nav", { hasText: "Whole inbox" }).click();
await page.locator(".row.mail").first().waitFor();
await check("only some rows are in the page");

await scroll(1e7);
await page.locator("#toast.bad").waitFor();
ok("a failed load keeps the mails", (await list()).total === 200);
await page.unroute("**/api/mails?*offset=200*");
await page.locator(".more button").click();
await page.waitForFunction(() => document.querySelector("#list .table").ariaRowCount > 300);
while (await page.locator(".more").count()) await scroll(1e7);
await scroll(1e7);
const end = await check("the whole list loads during the scroll");
ok("the last mail is in sight", end.last === end.total - 1 && end.total > 1000, JSON.stringify(end));

await scroll(30000);
const before = await check("the middle of the list");
await page.locator(".row.mail .tick").nth(20).click();
ok("a click on a box keeps the place", (await list()).first === before.first, (await list()).first);
await page.locator(".row.mail .tick").nth(20).click();
await page.screenshot({ path: folder + "/long.png" });
await page.locator(".row.mail").nth(20).click();
await page.locator("#read .text, #read iframe").first().waitFor();
await page.keyboard.press("j");
await page.locator(".row.at").waitFor();
ok("the next mail is in sight", await page.locator(".row.at").isVisible());
await page.keyboard.press("Escape");
const closed = await check("after the mail closes");
ok("the place is the same", Math.abs(closed.first - before.first) < 3, `${closed.first} ${before.first}`);
await page.setViewportSize({ width: 390, height: 800 });
await page.waitForTimeout(200); // the new height of the rows
const narrow = await check("in a narrow window");
ok("the place is the same there", Math.abs(narrow.first - before.first) < 3, `${narrow.first} ${before.first}`);
await page.setViewportSize({ width: 1300, height: 700 });
await page.locator('#list [data-sort="from"]').click();
await page.waitForFunction(() => document.querySelector("#list .scroll").scrollTop === 0);
await check("sorted again, from the top");
await browser.close();
