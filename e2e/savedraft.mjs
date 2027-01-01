// "Save draft" keeps the editor open, and the next save replaces the draft.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [out, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const form = page.locator("form.compose");
const keep = page.locator(".keep");
const saved = page.locator(".saved");
const drafts = () =>
  page.evaluate(() => {
    location.hash = "drafts";
  });
let saves = 0;
page.on("request", (request) => {
  if (request.url().endsWith("draft/save")) saves++;
});
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await form.waitFor();
ok("nothing to save at first", await keep.isDisabled());
await page.fill("[name=subject]", "Trip");
await page.fill("[name=text]", "One");
ok("text turns it on", await keep.isEnabled());
await page.setInputFiles("input[type=file]", [
  { name: "a.txt", mimeType: "text/plain", buffer: Buffer.from("aaa") },
  { name: "b.txt", mimeType: "text/plain", buffer: Buffer.from("bb") },
]);
await keep.click();
await saved.filter({ hasText: /^Saved \d/ }).waitFor();
ok("the editor stays", (await page.inputValue("[name=text]")) === "One");
ok("saved: off again", await keep.isDisabled());
ok("the account is fixed now", await page.locator(".writer").isDisabled());
await page.screenshot({ path: out + "/savedraft1.png" });
await page.locator(".attached button").first().click();
ok("a removed file is a change", await keep.isEnabled());
await page.locator("[name=text]").focus();
await page.keyboard.press("End");
await page.keyboard.type(" two");
await page.keyboard.press("Control+s");
await page.waitForFunction(
  () => document.querySelector(".keep").disabled && !/…/.test(document.querySelector(".saved").textContent),
);
ok("Ctrl + S saves", saves === 2, saves);
ok("the focus stays", await page.evaluate(() => document.activeElement.name === "text"));
// Text that comes during a slow save is not lost.
await page.route("**/draft/save", async (route) => {
  await new Promise((resolve) => setTimeout(resolve, 500));
  await route.continue();
});
await page.keyboard.type(" three");
await page.keyboard.press("Control+s");
await page.keyboard.type(" four");
await saved.filter({ hasText: /^Saved \d/ }).waitFor();
ok("later text is a new change", await keep.isEnabled());
await keep.click();
await page.locator("#draft").getByRole("button", { name: "Close", exact: true }).click();
await form.waitFor({ state: "detached" });
ok("close waits for the save, without a question", !(await page.locator("dialog.box").count()));
await page.unroute("**/draft/save");
await drafts();
const rows = page.locator(".row.mail", { hasText: "Trip" });
await rows.first().waitFor();
ok("one draft, not four", (await rows.count()) === 1, await rows.count());
await rows.first().click();
await form.waitFor();
ok(
  "the last text",
  (await page.inputValue("[name=text]")).trim() === "One two three four",
  await page.inputValue("[name=text]"),
);
ok(
  "the file that stayed",
  /b\.txt/.test(await page.locator(".attached").innerText()) &&
    !/a\.txt/.test(await page.locator(".attached").innerText()),
);
// In the drafts folder the list follows the save.
await page.fill("[name=subject]", "Trip north");
await page.keyboard.press("Control+s");
await page.locator(".row.mail", { hasText: "Trip north" }).waitFor();
ok("the list shows the new subject", (await page.locator(".row.mail", { hasText: "Trip" }).count()) === 1);
ok("still writing", (await form.count()) === 1);
// A failure keeps everything.
await page.route("**/draft/save", (route) =>
  route.fulfill({
    status: 500,
    contentType: "application/json",
    body: '{"error":"This account has no drafts folder"}',
  }),
);
await page.fill("[name=text]", "x");
await keep.click();
await page.locator("#toast", { hasText: "no drafts folder" }).waitFor();
ok("a failure keeps the text", (await page.inputValue("[name=text]")) === "x" && (await keep.isEnabled()));
await page.unroute("**/draft/save");
// A server that does not name the new draft: the editor closes, so no copy is made.
await page.route("**/draft/save", async (route) => {
  const first = await route.fetch();
  await route.fulfill({ response: first, body: '{"note":""}' });
});
await keep.click();
await form.waitFor({ state: "detached" });
ok("no name: it closes", (await page.locator("#toast", { hasText: "Draft saved" }).count()) === 1);
await page.unrouteAll({ behavior: "ignoreErrors" });
// The buttons fit, also with the long Polish text.
await page.evaluate(() => {
  location.hash = "settings/language";
});
await page.locator("#list").getByText("Polski").first().click();
await page.locator("#new").getByRole("button", { name: "Napisz" }).click();
await form.waitFor();
await page.fill("[name=text]", "x");
for (const word of [420, 700, 1100, 1400]) {
  await page.setViewportSize({ width: word, height: 800 });
  await page.waitForTimeout(150);
  const wide = await page
    .locator("#draft > .bar")
    .first()
    .evaluate((node) =>
      [...node.children].some((part) => part.getBoundingClientRect().right > node.getBoundingClientRect().right + 1),
    );
  ok("fits " + word, !wide);
  await page.screenshot({ path: `${out}/savedraft-${word}.png` });
}
await browser.close();
