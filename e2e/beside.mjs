// A mail opens next to the draft, and the draft stays.
import { chromium } from "playwright";
const [out, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("dialog", (dialog) => dialog.accept());
page.on("pageerror", (error) => ok("page error " + error.message, false));
const form = page.locator("form.compose");
const read = page.locator("#read");
const box = (wanted) => page.locator(wanted).boundingBox();
const row = (i) => page.locator(".row.mail").nth(i);
const text = () => page.inputValue("[name=text]");
const to = (hash) =>
  page.evaluate((target) => {
    location.hash = target;
  }, hash);
const size = async (word, hash) => {
  await page.setViewportSize({ width: word, height: hash });
  await page.waitForTimeout(200);
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await to("inbox");
await row(0).waitFor();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=text]", "My plan");
ok("the draft is alone at first", await read.isHidden());
await row(0).click();
await read.locator("h2").waitFor();
ok("no question", !(await page.locator("dialog.box").count()));
ok("the draft stays", (await text()) === "My plan");
let readBox = await box("#read");
let draftBox = await box("#draft");
ok(
  "normal window: the mail is above",
  readBox.y + readBox.height <= draftBox.y && Math.abs(readBox.x - draftBox.x) < 2,
);
await page.screenshot({ path: out + "/beside-normal.png" });
await size(1920, 1000);
readBox = await box("#read");
draftBox = await box("#draft");
ok("wide window: side by side", readBox.x + readBox.width <= draftBox.x && Math.abs(readBox.y - draftBox.y) < 2);
await page.screenshot({ path: out + "/beside-wide.png" });
ok(
  "the address stays in its place",
  await page.locator("#draft .writer").evaluate((node) => {
    const rect = node.getBoundingClientRect();
    const oneRect = node.querySelector(".turn").getBoundingClientRect();
    const otherRect = node.querySelector(".name").getBoundingClientRect();
    const next = node.parentElement.querySelector(".ib").getBoundingClientRect();
    return (
      rect.right <= next.left &&
      otherRect.right <= oneRect.left + 1 &&
      Math.abs(oneRect.top + oneRect.height / 2 - rect.top - rect.height / 2) < 4
    );
  }),
);
// The line between them.
const cutBox = await box("#cut");
await page.mouse.move(cutBox.x + 6, cutBox.y + 300);
await page.mouse.down();
await page.mouse.move(cutBox.x - 74, cutBox.y + 300, { steps: 4 });
await page.mouse.up();
const oneReadBox = (await box("#read")).width;
ok("drag the line", Math.abs(oneReadBox - (readBox.width - 80)) < 4, `${readBox.width} ${oneReadBox}`);
await page.locator("#cut").focus();
await page.keyboard.press("ArrowRight");
ok("arrow keys move the line", Math.abs((await box("#read")).width - oneReadBox - 24) < 4);
await page.locator("#cut").dblclick();
ok("double click resets", Math.abs((await box("#read")).width - readBox.width) < 4);
// The handles move the two. The other one takes the space that is left.
const place = async () => {
  const otherReadBox = await box("#read");
  const oneDraftBox = await box("#draft");
  return Math.abs(otherReadBox.y - oneDraftBox.y) < 2
    ? otherReadBox.x < oneDraftBox.x
      ? "left"
      : "right"
    : otherReadBox.y < oneDraftBox.y
      ? "above"
      : "below";
};
const desk = await box("#desk");
const hold = (wanted) => page.locator(wanted + " .mover");
const drag = async (wanted, one, top, drop = true) => {
  const oneBox = await hold(wanted).boundingBox();
  await page.mouse.move(oneBox.x + 8, oneBox.y + 12);
  await page.mouse.down();
  await page.mouse.move(desk.x + desk.width * one, desk.y + desk.height * top, { steps: 5 });
  if (drop) await page.mouse.up();
};
await drag("#read", 0.5, 0.95, false);
ok("the free half lights up", (await page.locator("#desk").getAttribute("data-drop")) === "below");
await page.screenshot({ path: out + "/beside-drag.png" });
await page.keyboard.press("Escape");
await page.mouse.up();
ok(
  "Escape stops it",
  (await place()) === "left" &&
    (await page.locator("#desk").getAttribute("data-drop")) === null &&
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
await page.reload();
await row(0).waitFor();
await page.waitForTimeout(1500);
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=text]", "My plan");
await row(0).click();
await read.locator("h2").waitFor();
ok("the place stays after a restart", (await place()) === "below", await place());
await page.locator("#cut").dblclick({ position: { x: 300, y: 6 } });
ok("double click: automatic again", (await place()) === "left", await place());
// Keys act on the mail only outside of the text.
if (await page.locator("#hint").isVisible())
  await page.locator("#hint").getByRole("button", { name: "Not now" }).click();
await page.locator("[name=text]").focus();
await page.keyboard.press("Escape");
ok("Escape leaves the text first", (await form.count()) === 1 && (await read.isVisible()));
await page.keyboard.press("Escape");
ok("then closes the mail", (await read.isHidden()) && (await form.count()) === 1);
await row(1).click();
await read.locator("h2").waitFor();
await to("g/3");
await page.waitForTimeout(300);
ok("another group keeps the draft", (await text()) === "My plan");
await to("settings/accounts");
await page.waitForTimeout(300);
ok("settings too", (await text()) === "My plan");
await page.locator("button.account").first().click();
await read.locator("h1, h2").first().waitFor();
ok("an account opens next to it", (await text()) === "My plan");
await page.screenshot({ path: out + "/beside-account.png" });
// Reply shows only the draft, as before. The mail can come back.
await to("inbox");
await row(0).waitFor();
await page.locator("#draft").getByRole("button", { name: "Discard" }).click();
await page.locator("dialog.box .opt").getByRole("button", { name: "Discard" }).click();
await row(2).click();
await read.locator("h2").waitFor();
await read.getByRole("button", { name: "Reply", exact: true }).click();
await form.waitFor();
ok("a reply has all the space", await read.isHidden());
await row(2).click();
ok("a click brings the mail back", (await read.isVisible()) && (await form.count()) === 1);
await read.getByRole("button", { name: "Close", exact: true }).click();
await page.fill("[name=text]", "Hello");
await page.fill("[name=subject]", "Holiday");
// A narrow window: the draft becomes a bar.
await size(1000, 760);
ok("narrow: only the draft", (await page.locator("#list").isHidden()) && (await page.locator("#dock").isHidden()));
await page.locator("#draft .shrink").click();
ok(
  "small: list and bar",
  (await page.locator("#list").isVisible()) &&
    (await page.locator("#draft").isHidden()) &&
    /Holiday/.test(await page.locator("#dock").innerText()),
);
await page.screenshot({ path: out + "/beside-dock.png" });
await row(3).click();
await read.locator("h2").waitFor();
ok("the mail over the bar", (await page.locator("#list").isHidden()) && (await page.locator("#dock").isVisible()));
await page.screenshot({ path: out + "/beside-dock2.png" });
await page.locator("#dock").click();
ok("both at once", (await read.isVisible()) && (await text()) === "Hello");
await page.screenshot({ path: out + "/beside-narrow.png" });
await to("g/3");
await page.waitForTimeout(300);
ok("the menu makes it small", (await page.locator("#list").isVisible()) && (await page.locator("#dock").isVisible()));
await size(420, 700);
await page.screenshot({ path: out + "/beside-phone.png" });
await page.locator("#dock").click();
ok("back to the draft", (await text()) === "Hello" && (await page.locator("#list").isHidden()));
await size(1400, 860);
ok(
  "a large window shows all again",
  (await page.locator("#list").isVisible()) &&
    (await page.locator("#draft").isVisible()) &&
    (await page.locator("#dock").isHidden()),
);
// Another draft still asks.
await page.keyboard.press("Control+s");
await page
  .locator(".saved")
  .filter({ hasText: /^Saved/ })
  .waitFor();
await page.locator("#draft").getByRole("button", { name: "Close", exact: true }).click();
await form.waitFor({ state: "detached" });
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=text]", "Second");
await to("drafts");
await page.locator(".row.mail", { hasText: "Holiday" }).click();
await page.locator("dialog.box").waitFor();
await page.locator("dialog.box .opt").getByRole("button", { name: "Keep writing" }).click();
ok("another draft asks", (await text()) === "Second");
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
