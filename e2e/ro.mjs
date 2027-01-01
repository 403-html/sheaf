import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
const go = async (h) => {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(400);
  },
  items = async () => (await p.getByRole("menuitem").allInnerTexts()).join("|"),
  esc = async () => {
    await p.keyboard.press("Escape");
    await p.waitForTimeout(100);
  };
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.waitForTimeout(400);
await p.locator("#list .row.group").first().click({ button: "right" });
let t = await items();
ok("group menu", /Archive always/.test(t) && !/folder/i.test(t), t);
await esc();
await go("inbox");
await p.locator("#list .row.mail").first().click({ button: "right" });
t = await items();
ok("mail menu", /Archive/.test(t) && !/folder/i.test(t), t);
await esc();
await p.locator("#list .row .tick").first().click();
ok(
  "selection bar",
  !(await p
    .locator("#list")
    .getByRole("button", { name: /folder/i })
    .count()),
);
await p.locator("#list .row .tick").first().click();
await p.locator("#list .row.mail").first().click();
await p.locator(".whom").waitFor();
ok(
  "open mail",
  !(await p
    .locator("#read")
    .getByRole("button", { name: /folder/i })
    .count()),
);
await go("settings/layout");
const sw = p.locator('#list [data-line="folders"]');
await sw.click();
await p.waitForTimeout(200);
await p.locator(".folders-all > summary").click();
for (const d of await p.locator("#side details.tree summary").all()) await d.click();
await p.waitForTimeout(200);
const own = p.locator("#side .own"),
  n = await own.count();
ok("own folders are there", n > 0);
ok("no New folder, no menu button", !(await p.locator("#side .add").count()) && !(await own.locator("button").count()));
const col = (s) =>
  p
    .locator(s)
    .first()
    .evaluate((e) => getComputedStyle(e).color);
ok("dimmer than Sent", (await col("#side .own .nav")) !== (await col('#side a.nav[href="#sent"]')));
await own.first().scrollIntoViewIfNeeded();
await p.mouse.move(700, 5);
await p.screenshot({ path: S + "/ro1.png" });
await own.first().click({ button: "right" });
await p.waitForTimeout(200);
ok("no menu on a folder", !(await p.getByRole("menuitem").count()));
await esc();
await own.first().locator("a").click();
await p.waitForTimeout(400);
ok(
  "a folder opens, without tools",
  !(await p
    .locator("#list > .bar")
    .getByRole("button", { name: /folder/i })
    .count()) && decodeURIComponent(await p.evaluate(() => location.hash)).startsWith("#f/"),
  await p.locator("#list").innerText(),
);
await go("settings/layout");
await p.screenshot({ path: S + "/ro2.png" });
await sw.click();
await p.waitForTimeout(300);
const sec = p.locator("#side .folders-all");
ok("the section is gone", !(await sec.count()) && !(await own.count()));
await p.reload();
await sw.waitFor();
await p.waitForTimeout(500);
ok("still hidden after a reload", !(await sec.count()));
await sw.click();
await p.waitForTimeout(300);
ok("back", (await own.count()) === n);
await b.close();
