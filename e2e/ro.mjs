import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(400);
};
const items = async () => (await page.getByRole("menuitem").allInnerTexts()).join("|");
const esc = async () => {
  await page.keyboard.press("Escape");
  await page.waitForTimeout(100);
};
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.waitForTimeout(400);
await page.locator("#list .row.group").first().click({ button: "right" });
let text = await items();
ok("group menu", /Archive always/.test(text) && !/folder/i.test(text), text);
await esc();
await goTo("inbox");
await page.locator("#list .row.mail").first().click({ button: "right" });
text = await items();
ok("mail menu", /Archive/.test(text) && !/folder/i.test(text), text);
await esc();
await page.locator("#list .row .tick").first().click();
ok(
  "selection bar",
  !(await page
    .locator("#list")
    .getByRole("button", { name: /folder/i })
    .count()),
);
await page.locator("#list .row .tick").first().click();
await page.locator("#list .row.mail").first().click();
await page.locator(".whom").waitFor();
ok(
  "open mail",
  !(await page
    .locator("#read")
    .getByRole("button", { name: /folder/i })
    .count()),
);
await goTo("settings/layout");
const toggle = page.locator('#list [data-line="folders"]');
await toggle.click();
await page.waitForTimeout(200);
await page.locator(".folders-all > summary").click();
for (const data of await page.locator("#side details.tree summary").all()) await data.click();
await page.waitForTimeout(200);
const own = page.locator("#side .own");
const total = await own.count();
ok("own folders are there", total > 0);
ok(
  "no New folder, no menu button",
  !(await page.locator("#side .add").count()) && !(await own.locator("button").count()),
);
const col = (wanted) =>
  page
    .locator(wanted)
    .first()
    .evaluate((node) => getComputedStyle(node).color);
ok("dimmer than Sent", (await col("#side .own .nav")) !== (await col('#side a.nav[href="#sent"]')));
await own.first().scrollIntoViewIfNeeded();
await page.mouse.move(700, 5);
await page.screenshot({ path: folder + "/ro1.png" });
await own.first().click({ button: "right" });
await page.waitForTimeout(200);
ok("no menu on a folder", !(await page.getByRole("menuitem").count()));
await esc();
await own.first().locator("a").click();
await page.waitForTimeout(400);
ok(
  "a folder opens, without tools",
  !(await page
    .locator("#list > .bar")
    .getByRole("button", { name: /folder/i })
    .count()) && decodeURIComponent(await page.evaluate(() => location.hash)).startsWith("#f/"),
  await page.locator("#list").innerText(),
);
await goTo("settings/layout");
await page.screenshot({ path: folder + "/ro2.png" });
await toggle.click();
await page.waitForTimeout(300);
const sec = page.locator("#side .folders-all");
ok("the section is gone", !(await sec.count()) && !(await own.count()));
await page.reload();
await toggle.waitFor();
await page.waitForTimeout(500);
ok("still hidden after a reload", !(await sec.count()));
await toggle.click();
await page.waitForTimeout(300);
ok("back", (await own.count()) === total);
await browser.close();
