// The right click: where the menu opens, and how it closes. The fast tests check what is in it.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const WIDTH = 1300;
const HEIGHT = 800;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: WIDTH, height: HEIGHT } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const menu = page.locator("#menu");
const row = page.locator(".row.group").first();
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await row.click({ button: "right", position: { x: 300, y: 20 } });
await menu.waitFor();
const rowBox = await row.boundingBox();
const box = await menu.boundingBox();
ok("opens at the mouse", Math.abs(box.x - rowBox.x - 300) < 3 && Math.abs(box.y - rowBox.y - 20) < 8);
await page.screenshot({ path: folder + "/ctx.png" });
await page.keyboard.press("Escape");
ok("Escape closes", !(await menu.isVisible()) && !(await page.locator(".row.held").count()));
await row.click({ button: "right", position: { x: rowBox.width - 10, y: 20 } });
const edge = await menu.boundingBox();
ok("stays inside the window", edge.x + edge.width <= WIDTH && edge.y + edge.height <= HEIGHT);
await menu.getByRole("menuitem", { name: "Change group" }).click();
await menu.getByRole("menuitem", { name: "Bank" }).waitFor();
ok("a second menu opens from the first", await menu.isVisible());
await page.keyboard.press("Escape");
await page.keyboard.down("Shift");
await row.click({ button: "right" });
await page.keyboard.up("Shift");
ok("Shift gives the browser menu", !(await menu.isVisible()));
await browser.close();
