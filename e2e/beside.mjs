// A mail opens next to the draft, and the draft stays.
import { chromium } from "playwright";
const [out, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("dialog", (d) => d.accept());
p.on("pageerror", (e) => ok("page error " + e.message, false));
const form = p.locator("form.compose");
const read = p.locator("#read");
const box = (s) => p.locator(s).boundingBox();
const row = (i) => p.locator(".row.mail").nth(i);
const text = () => p.inputValue("[name=text]");
const to = (h) =>
  p.evaluate((h) => {
    location.hash = h;
  }, h);
const size = async (w, h) => {
  await p.setViewportSize({ width: w, height: h });
  await p.waitForTimeout(200);
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await to("inbox");
await row(0).waitFor();
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await p.fill("[name=text]", "My plan");
ok("the draft is alone at first", await read.isHidden());
await row(0).click();
await read.locator("h2").waitFor();
ok("no question", !(await p.locator("dialog.box").count()));
ok("the draft stays", (await text()) === "My plan");
let m = await box("#read");
let d = await box("#draft");
ok("normal window: the mail is above", m.y + m.height <= d.y && Math.abs(m.x - d.x) < 2);
await p.screenshot({ path: out + "/beside-normal.png" });
await size(1920, 1000);
m = await box("#read");
d = await box("#draft");
ok("wide window: side by side", m.x + m.width <= d.x && Math.abs(m.y - d.y) < 2);
await p.screenshot({ path: out + "/beside-wide.png" });
ok(
  "the address stays in its place",
  await p.locator("#draft .writer").evaluate((e) => {
    const a = e.getBoundingClientRect();
    const t = e.querySelector(".turn").getBoundingClientRect();
    const n = e.querySelector(".name").getBoundingClientRect();
    const next = e.parentElement.querySelector(".ib").getBoundingClientRect();
    return a.right <= next.left && n.right <= t.left + 1 && Math.abs(t.top + t.height / 2 - a.top - a.height / 2) < 4;
  }),
);
// The line between them.
const c = await box("#cut");
await p.mouse.move(c.x + 6, c.y + 300);
await p.mouse.down();
await p.mouse.move(c.x - 74, c.y + 300, { steps: 4 });
await p.mouse.up();
const w = (await box("#read")).width;
ok("drag the line", Math.abs(w - (m.width - 80)) < 4, `${m.width} ${w}`);
await p.locator("#cut").focus();
await p.keyboard.press("ArrowRight");
ok("arrow keys move the line", Math.abs((await box("#read")).width - w - 24) < 4);
await p.locator("#cut").dblclick();
ok("double click resets", Math.abs((await box("#read")).width - m.width) < 4);
// The handles move the two. The other one takes the space that is left.
const place = async () => {
  const m = await box("#read");
  const d = await box("#draft");
  return Math.abs(m.y - d.y) < 2 ? (m.x < d.x ? "left" : "right") : m.y < d.y ? "above" : "below";
};
const desk = await box("#desk");
const hold = (s) => p.locator(s + " .mover");
const drag = async (s, x, y, drop = true) => {
  const g = await hold(s).boundingBox();
  await p.mouse.move(g.x + 8, g.y + 12);
  await p.mouse.down();
  await p.mouse.move(desk.x + desk.width * x, desk.y + desk.height * y, { steps: 5 });
  if (drop) await p.mouse.up();
};
await drag("#read", 0.5, 0.95, false);
ok("the free half lights up", (await p.locator("#desk").getAttribute("data-drop")) === "below");
await p.screenshot({ path: out + "/beside-drag.png" });
await p.keyboard.press("Escape");
await p.mouse.up();
ok(
  "Escape stops it",
  (await place()) === "left" &&
    (await p.locator("#desk").getAttribute("data-drop")) === null &&
    (await read.isVisible()),
);
await drag("#read", 0.5, 0.95);
ok("drag the mail down", (await place()) === "below", await place());
await drag("#draft", 0.05, 0.5);
ok("drag the draft left", (await place()) === "right", await place());
ok("the text is still there", (await text()) === "My plan");
await hold("#draft").click();
ok("a click swaps", (await place()) === "left", await place());
await hold("#read").press("ArrowUp");
ok("arrow keys choose a side", (await place()) === "above", await place());
await hold("#read").press("Enter");
ok("Enter swaps", (await place()) === "below", await place());
await p.reload();
await row(0).waitFor();
await p.waitForTimeout(1500);
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await p.fill("[name=text]", "My plan");
await row(0).click();
await read.locator("h2").waitFor();
ok("the place stays after a restart", (await place()) === "below", await place());
await p.locator("#cut").dblclick({ position: { x: 300, y: 6 } });
ok("double click: automatic again", (await place()) === "left", await place());
// Keys act on the mail only outside of the text.
if (await p.locator("#hint").isVisible()) await p.locator("#hint").getByRole("button", { name: "Not now" }).click();
await p.locator("[name=text]").focus();
await p.keyboard.press("Escape");
ok("Escape leaves the text first", (await form.count()) === 1 && (await read.isVisible()));
await p.keyboard.press("Escape");
ok("then closes the mail", (await read.isHidden()) && (await form.count()) === 1);
await row(1).click();
await read.locator("h2").waitFor();
await to("g/3");
await p.waitForTimeout(300);
ok("another group keeps the draft", (await text()) === "My plan");
await to("settings/accounts");
await p.waitForTimeout(300);
ok("settings too", (await text()) === "My plan");
await p.locator("button.account").first().click();
await read.locator("h1, h2").first().waitFor();
ok("an account opens next to it", (await text()) === "My plan");
await p.screenshot({ path: out + "/beside-account.png" });
// Reply shows only the draft, as before. The mail can come back.
await to("inbox");
await row(0).waitFor();
await p.locator("#draft").getByRole("button", { name: "Discard" }).click();
await p.locator("dialog.box .opt").getByRole("button", { name: "Discard" }).click();
await row(2).click();
await read.locator("h2").waitFor();
await read.getByRole("button", { name: "Reply", exact: true }).click();
await form.waitFor();
ok("a reply has all the space", await read.isHidden());
await row(2).click();
ok("a click brings the mail back", (await read.isVisible()) && (await form.count()) === 1);
await read.getByRole("button", { name: "Close", exact: true }).click();
await p.fill("[name=text]", "Hello");
await p.fill("[name=subject]", "Holiday");
// A narrow window: the draft becomes a bar.
await size(1000, 760);
ok("narrow: only the draft", (await p.locator("#list").isHidden()) && (await p.locator("#dock").isHidden()));
await p.locator("#draft .shrink").click();
ok(
  "small: list and bar",
  (await p.locator("#list").isVisible()) &&
    (await p.locator("#draft").isHidden()) &&
    /Holiday/.test(await p.locator("#dock").innerText()),
);
await p.screenshot({ path: out + "/beside-dock.png" });
await row(3).click();
await read.locator("h2").waitFor();
ok("the mail over the bar", (await p.locator("#list").isHidden()) && (await p.locator("#dock").isVisible()));
await p.screenshot({ path: out + "/beside-dock2.png" });
await p.locator("#dock").click();
ok("both at once", (await read.isVisible()) && (await text()) === "Hello");
await p.screenshot({ path: out + "/beside-narrow.png" });
await to("g/3");
await p.waitForTimeout(300);
ok("the menu makes it small", (await p.locator("#list").isVisible()) && (await p.locator("#dock").isVisible()));
await size(420, 700);
await p.screenshot({ path: out + "/beside-phone.png" });
await p.locator("#dock").click();
ok("back to the draft", (await text()) === "Hello" && (await p.locator("#list").isHidden()));
await size(1400, 860);
ok(
  "a large window shows all again",
  (await p.locator("#list").isVisible()) &&
    (await p.locator("#draft").isVisible()) &&
    (await p.locator("#dock").isHidden()),
);
// Another draft still asks.
await p.keyboard.press("Control+s");
await p
  .locator(".saved")
  .filter({ hasText: /^Saved/ })
  .waitFor();
await p.locator("#draft").getByRole("button", { name: "Close", exact: true }).click();
await form.waitFor({ state: "detached" });
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await p.fill("[name=text]", "Second");
await to("drafts");
await p.locator(".row.mail", { hasText: "Holiday" }).click();
await p.locator("dialog.box").waitFor();
await p.locator("dialog.box .opt").getByRole("button", { name: "Keep writing" }).click();
ok("another draft asks", (await text()) === "Second");
await p.unrouteAll({ behavior: "ignoreErrors" });
await b.close();
