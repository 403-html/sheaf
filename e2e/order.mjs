// A real mouse moves a group. The fast tests check the rest of the order.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const line = (id) => page.locator(`#list [data-unit="kinds"][data-id="${id}"]`);
const ids = () =>
  page.locator('#list [data-unit="kinds"]').evaluateAll((nodes) => nodes.map((node) => node.dataset.id).join());
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.evaluate(() => {
  location.hash = encodeURIComponent("rules/built");
});
await line("Bank").waitFor();
ok("Bank is not first", !(await ids()).startsWith("Bank"), await ids());
const grip = await line("Bank").locator(".grip").boundingBox();
const first = await line("Security").boundingBox();
await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
await page.mouse.down();
await page.mouse.move(grip.x + grip.width / 2, first.y + 4, { steps: 8 });
ok("a line shows the place", await page.locator(".drop-before").isVisible());
await page.screenshot({ path: folder + "/order.png" });
await page.mouse.up();
ok("Bank is first", (await ids()).startsWith("Bank,Security"), await ids());
await page.reload();
await line("Bank").waitFor();
ok("also after a reload", (await ids()).startsWith("Bank,Security"), await ids());
await browser.close();
