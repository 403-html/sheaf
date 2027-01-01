// "Save draft" keeps the editor open, and the next save replaces the draft.
import { chromium } from "playwright";
const [out, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const form = p.locator("form.compose");
const keep = p.locator(".keep");
const saved = p.locator(".saved");
const drafts = () =>
  p.evaluate(() => {
    location.hash = "drafts";
  });
let saves = 0;
p.on("request", (r) => {
  if (r.url().endsWith("draft/save")) saves++;
});
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await form.waitFor();
ok("nothing to save at first", await keep.isDisabled());
await p.fill("[name=subject]", "Trip");
await p.fill("[name=text]", "One");
ok("text turns it on", await keep.isEnabled());
await p.setInputFiles("input[type=file]", [
  { name: "a.txt", mimeType: "text/plain", buffer: Buffer.from("aaa") },
  { name: "b.txt", mimeType: "text/plain", buffer: Buffer.from("bb") },
]);
await keep.click();
await saved.filter({ hasText: /^Saved \d/ }).waitFor();
ok("the editor stays", (await p.inputValue("[name=text]")) === "One");
ok("saved: off again", await keep.isDisabled());
ok("the account is fixed now", await p.locator(".writer").isDisabled());
await p.screenshot({ path: out + "/savedraft1.png" });
await p.locator(".attached button").first().click();
ok("a removed file is a change", await keep.isEnabled());
await p.locator("[name=text]").focus();
await p.keyboard.press("End");
await p.keyboard.type(" two");
await p.keyboard.press("Control+s");
await p.waitForFunction(
  () => document.querySelector(".keep").disabled && !/…/.test(document.querySelector(".saved").textContent),
);
ok("Ctrl + S saves", saves === 2, saves);
ok("the focus stays", await p.evaluate(() => document.activeElement.name === "text"));
// Text that comes during a slow save is not lost.
await p.route("**/draft/save", async (r) => {
  await new Promise((f) => setTimeout(f, 500));
  await r.continue();
});
await p.keyboard.type(" three");
await p.keyboard.press("Control+s");
await p.keyboard.type(" four");
await saved.filter({ hasText: /^Saved \d/ }).waitFor();
ok("later text is a new change", await keep.isEnabled());
await keep.click();
await p.locator("#draft").getByRole("button", { name: "Close", exact: true }).click();
await form.waitFor({ state: "detached" });
ok("close waits for the save, without a question", !(await p.locator("dialog.box").count()));
await p.unroute("**/draft/save");
await drafts();
const rows = p.locator(".row.mail", { hasText: "Trip" });
await rows.first().waitFor();
ok("one draft, not four", (await rows.count()) === 1, await rows.count());
await rows.first().click();
await form.waitFor();
ok(
  "the last text",
  (await p.inputValue("[name=text]")).trim() === "One two three four",
  await p.inputValue("[name=text]"),
);
ok(
  "the file that stayed",
  /b\.txt/.test(await p.locator(".attached").innerText()) && !/a\.txt/.test(await p.locator(".attached").innerText()),
);
// In the drafts folder the list follows the save.
await p.fill("[name=subject]", "Trip north");
await p.keyboard.press("Control+s");
await p.locator(".row.mail", { hasText: "Trip north" }).waitFor();
ok("the list shows the new subject", (await p.locator(".row.mail", { hasText: "Trip" }).count()) === 1);
ok("still writing", (await form.count()) === 1);
// A failure keeps everything.
await p.route("**/draft/save", (r) =>
  r.fulfill({ status: 500, contentType: "application/json", body: '{"error":"This account has no drafts folder"}' }),
);
await p.fill("[name=text]", "x");
await keep.click();
await p.locator("#toast", { hasText: "no drafts folder" }).waitFor();
ok("a failure keeps the text", (await p.inputValue("[name=text]")) === "x" && (await keep.isEnabled()));
await p.unroute("**/draft/save");
// A server that does not name the new draft: the editor closes, so no copy is made.
await p.route("**/draft/save", async (r) => {
  const a = await r.fetch();
  await r.fulfill({ response: a, body: '{"note":""}' });
});
await keep.click();
await form.waitFor({ state: "detached" });
ok("no name: it closes", (await p.locator("#toast", { hasText: "Draft saved" }).count()) === 1);
await p.unrouteAll({ behavior: "ignoreErrors" });
// The buttons fit, also with the long Polish text.
await p.evaluate(() => {
  location.hash = "settings/language";
});
await p.locator("#list").getByText("Polski").first().click();
await p.locator("#new").getByRole("button", { name: "Napisz" }).click();
await form.waitFor();
await p.fill("[name=text]", "x");
for (const w of [420, 700, 1100, 1400]) {
  await p.setViewportSize({ width: w, height: 800 });
  await p.waitForTimeout(150);
  const wide = await p
    .locator("#draft > .bar")
    .first()
    .evaluate((e) =>
      [...e.children].some((c) => c.getBoundingClientRect().right > e.getBoundingClientRect().right + 1),
    );
  ok("fits " + w, !wide);
  await p.screenshot({ path: `${out}/savedraft-${w}.png` });
}
await b.close();
