import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const c = await b.newContext({
  viewport: { width: 1300, height: 800 },
  permissions: ["clipboard-read", "clipboard-write"],
});
const p = await c.newPage();
p.setDefaultTimeout(20000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
const m = p.locator("#menu");
const items = async () => await m.locator("button .name").allInnerTexts();
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = h;
  }, encodeURIComponent(h));
  await p.waitForTimeout(500);
};
const st = () => p.evaluate(async () => (await fetch("api/state")).json());
const it = (n) => m.getByRole("menuitem", { name: n, exact: true });
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.click(".select.who");
await p.getByRole("option", { name: "Private" }).click();
await p.waitForTimeout(300);
const row = (n) => p.locator(".row.group", { hasText: n }).first();
await row("Allegro").click({ button: "right", position: { x: 300, y: 20 } });
await p.waitForTimeout(400);
ok("stays open", await m.isVisible());
console.log(await items());
await p.screenshot({ path: S + "/ctx1.png" });
const r = await row("Allegro").boundingBox();
const q = await m.boundingBox();
ok("opens at the mouse", Math.abs(q.x - r.x - 300) < 3 && Math.abs(q.y - r.y - 20) < 8);
await p.keyboard.press("Escape");
ok("Escape closes", !(await m.isVisible()) && !(await p.locator(".row.held").count()));
await row("Allegro").click({ button: "right" });
await it("Copy address").click();
await p.locator("#toast", { hasText: "copied" }).waitFor();
ok("copy", (await p.evaluate(() => navigator.clipboard.readText())) === "powiadomienia@allegro.pl");
// a second menu opens from the first
await row("Stadtwerke").click({ button: "right" });
ok("no move to a folder", !(await items()).some((x) => /folder/i.test(x)));
await p.keyboard.press("Escape");
await go("g/3");
await row("Amazon").click({ button: "right" });
await it("Find mail from this address").click();
await p.waitForTimeout(900);
ok(
  "search by sender",
  (await p.locator("#q").inputValue()) === "versand@amazon.de" &&
    (await p.locator(".row.group").count()) > 0 &&
    (await p.locator(".row.mail").count()) === 0,
);
await p.screenshot({ path: S + "/ctx4.png" });
await go("inbox");
await p.waitForTimeout(300);
await p.locator("#q").fill("");
await p.keyboard.press("Enter");
await p.waitForTimeout(500);
await p
  .locator(".row.mail", { hasText: "Amazon" })
  .first()
  .click({ button: "right", position: { x: 260, y: 15 } });
await it("Find mail from this address").click();
await p.waitForTimeout(900);
ok(
  "groups first, from a mail too",
  (await p.locator(".row.group").count()) > 0 && (await p.locator(".row.mail").count()) === 0,
);
await p.locator("#list .bar .choice button").nth(1).click();
await p.waitForTimeout(500);
ok("Mails tab", (await p.locator(".row.mail").count()) > 5);
await p.locator("#q").fill("");
await p.keyboard.press("Enter");
// mails
await go("settings/layout");
await p.click('#list [data-word="stars-new"]');
await go("inbox");
const mail = (i) => p.locator(".row.mail").nth(i);
await mail(1).click({ button: "right", position: { x: 260, y: 15 } });
await p.waitForTimeout(300);
console.log(await items());
await p.screenshot({ path: S + "/ctx3.png" });
const n0 = (await st()).rows.reduce((a, r) => a + (r.starred[2] ?? 0), 0);
await m.getByRole("menuitem", { name: /star/i }).first().click();
await p.waitForTimeout(500);
ok("star", (await st()).rows.reduce((a, r) => a + (r.starred[2] ?? 0), 0) !== n0);
await mail(0).locator("input").first().check();
await mail(2).locator("input").first().check();
await mail(2).click({ button: "right", position: { x: 260, y: 15 } });
const many = await items();
ok("selection: no single actions", !many.includes("Open") && many.includes("Archive"));
await p.keyboard.press("Escape");
await mail(4).click({ button: "right", position: { x: 260, y: 15 } });
ok("other mail: its own menu", (await items()).includes("Open"));
await p.keyboard.press("Escape");
await go("g/1");
if (await p.locator(".row.group").count()) {
  await p.locator(".row.group").first().click({ button: "right" });
  const s = await items();
  console.log(s);
  ok("suspicious has no archive and no move", !s.some((x) => /archive|Move to folder/i.test(x)));
  await p.keyboard.press("Escape");
}
await go("g/7");
if (await p.locator(".row.group").count()) {
  await p.locator(".row.group").first().click({ button: "right" });
  console.log(await items());
  await p.keyboard.press("Escape");
}
// left menu
await p.locator('#side a[title="People"]').click({ button: "right" });
ok("left menu", (await items()).join() === "Mark all as read");
await p.keyboard.press("Escape");
await go("g/3");
await p.keyboard.down("Shift");
await row("Amazon").click({ button: "right" });
await p.keyboard.up("Shift");
ok("Shift gives the browser menu", !(await m.isVisible()));
await row("Amazon").click({ button: "right", position: { x: 960, y: 20 } });
const e = await m.boundingBox();
ok("inside the window", e.x + e.width <= 1300 && e.y + e.height <= 800);
await b.close();
