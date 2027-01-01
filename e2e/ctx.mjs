import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const context = await browser.newContext({
  viewport: { width: 1300, height: 800 },
  permissions: ["clipboard-read", "clipboard-write"],
});
const page = await context.newPage();
page.setDefaultTimeout(20000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
const menu = page.locator("#menu");
const items = async () => await menu.locator("button .name").allInnerTexts();
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = target;
  }, encodeURIComponent(hash));
  await page.waitForTimeout(500);
};
const readState = () => page.evaluate(async () => (await fetch("api/state")).json());
const item = (name) => menu.getByRole("menuitem", { name: name, exact: true });
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await page.click(".select.who");
await page.getByRole("option", { name: "Private" }).click();
await page.waitForTimeout(300);
const row = (name) => page.locator(".row.group", { hasText: name }).first();
await row("Allegro").click({ button: "right", position: { x: 300, y: 20 } });
await page.waitForTimeout(400);
ok("stays open", await menu.isVisible());
console.log(await items());
await page.screenshot({ path: folder + "/ctx1.png" });
const box = await row("Allegro").boundingBox();
const oneBox = await menu.boundingBox();
ok("opens at the mouse", Math.abs(oneBox.x - box.x - 300) < 3 && Math.abs(oneBox.y - box.y - 20) < 8);
await page.keyboard.press("Escape");
ok("Escape closes", !(await menu.isVisible()) && !(await page.locator(".row.held").count()));
await row("Allegro").click({ button: "right" });
await item("Copy address").click();
await page.locator("#toast", { hasText: "copied" }).waitFor();
ok("copy", (await page.evaluate(() => navigator.clipboard.readText())) === "powiadomienia@allegro.pl");
// a second menu opens from the first
await row("Stadtwerke").click({ button: "right" });
ok("no move to a folder", !(await items()).some((one) => /folder/i.test(one)));
await page.keyboard.press("Escape");
await goTo("g/3");
await row("Amazon").click({ button: "right" });
await item("Find mail from this address").click();
await page.waitForTimeout(900);
ok(
  "search by sender",
  (await page.locator("#q").inputValue()) === "versand@amazon.de" &&
    (await page.locator(".row.group").count()) > 0 &&
    (await page.locator(".row.mail").count()) === 0,
);
await page.screenshot({ path: folder + "/ctx4.png" });
await goTo("inbox");
await page.waitForTimeout(300);
await page.locator("#q").fill("");
await page.keyboard.press("Enter");
await page.waitForTimeout(500);
await page
  .locator(".row.mail", { hasText: "Amazon" })
  .first()
  .click({ button: "right", position: { x: 260, y: 15 } });
await item("Find mail from this address").click();
await page.waitForTimeout(900);
ok(
  "groups first, from a mail too",
  (await page.locator(".row.group").count()) > 0 && (await page.locator(".row.mail").count()) === 0,
);
await page.locator("#list .bar .choice button").nth(1).click();
await page.waitForTimeout(500);
ok("Mails tab", (await page.locator(".row.mail").count()) > 5);
await page.locator("#q").fill("");
await page.keyboard.press("Enter");
// mails
await goTo("settings/layout");
await page.click('#list [data-word="stars-new"]');
await goTo("inbox");
const mail = (i) => page.locator(".row.mail").nth(i);
await mail(1).click({ button: "right", position: { x: 260, y: 15 } });
await page.waitForTimeout(300);
console.log(await items());
await page.screenshot({ path: folder + "/ctx3.png" });
const before = (await readState()).rows.reduce((sum, one) => sum + (one.starred[2] ?? 0), 0);
await menu.getByRole("menuitem", { name: /star/i }).first().click();
await page.waitForTimeout(500);
ok("star", (await readState()).rows.reduce((sum, one) => sum + (one.starred[2] ?? 0), 0) !== before);
await mail(0).locator("input").first().check();
await mail(2).locator("input").first().check();
await mail(2).click({ button: "right", position: { x: 260, y: 15 } });
const many = await items();
ok("selection: no single actions", !many.includes("Open") && many.includes("Archive"));
await page.keyboard.press("Escape");
await mail(4).click({ button: "right", position: { x: 260, y: 15 } });
ok("other mail: its own menu", (await items()).includes("Open"));
await page.keyboard.press("Escape");
await goTo("g/1");
if (await page.locator(".row.group").count()) {
  await page.locator(".row.group").first().click({ button: "right" });
  const text = await items();
  console.log(text);
  ok("suspicious has no archive and no move", !text.some((one) => /archive|Move to folder/i.test(one)));
  await page.keyboard.press("Escape");
}
await goTo("g/7");
if (await page.locator(".row.group").count()) {
  await page.locator(".row.group").first().click({ button: "right" });
  console.log(await items());
  await page.keyboard.press("Escape");
}
// left menu
await page.locator('#side a[title="People"]').click({ button: "right" });
ok("left menu", (await items()).join() === "Mark all as read");
await page.keyboard.press("Escape");
await goTo("g/3");
await page.keyboard.down("Shift");
await row("Amazon").click({ button: "right" });
await page.keyboard.up("Shift");
ok("Shift gives the browser menu", !(await menu.isVisible()));
await row("Amazon").click({ button: "right", position: { x: 960, y: 20 } });
const otherBox = await menu.boundingBox();
ok("inside the window", otherBox.x + otherBox.width <= 1300 && otherBox.y + otherBox.height <= 800);
await browser.close();
