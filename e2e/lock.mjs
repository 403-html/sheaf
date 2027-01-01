import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(20000);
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
  await page.waitForTimeout(500);
};
const readState = () => page.evaluate(async () => (await fetch("api/state")).json());
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.waitForTimeout(400);
let state = await readState();
ok("Protected starts empty", !state.rows.some((row) => row.group === 2));
console.log(
  state.rows
    .filter((row) => row.locked)
    .map((row) => `${row.group} ${row.sender} ${row.pattern} ${row.locked} ${row.locks} ${row.lockedBy}`)
    .join("\n"),
);
await goTo("g/2");
ok("the empty page tells what to do", (await page.locator("#list").innerText()).includes("Change group"));
await page.screenshot({ path: folder + "/lk1.png" });
await goTo("g/3");
ok("locks in the list", (await page.locator("#list .lock").count()) > 0);
await page.locator("#list .lock").first().hover();
await page.waitForTimeout(500);
await page.screenshot({ path: folder + "/lk2.png" });
await goTo("rules/built");
await page.locator('[data-rule="Bank"] button.cut').first().click();
await page.screenshot({ path: folder + "/lk3.png" });
await page.locator('[data-rule="Bank"] .auto [role=switch], [data-rule="Bank"] .auto input').first().click();
await page.waitForTimeout(900);
state = await readState();
ok(
  "the switch fills the group",
  state.rows.some((row) => row.group === 2 && row.reasons[0] === "Bank"),
);
ok("the menu shows Bank", (await page.locator("#side .kind", { hasText: "Bank" }).count()) === 1);
await goTo("settings/layout");
await page.click('#list [data-line="folders"]');
await goTo("g/3");
await page
  .locator("#side details.tree, #side .foldtop, #side summary")
  .first()
  .waitFor()
  .catch(() => {});
let done;
for (const account of state.accounts)
  for (const one of account.folders.filter((oneFolder) => oneFolder.role === "spam")) {
    if (done) continue;
    await goTo(`f/${account.id}/${one.name}`);
    await page.waitForTimeout(900);
    if (await page.locator("#list .row.mail").count()) done = one;
  }
ok(
  "the spam folder is in the menu",
  (await page.locator("#side a.nav", { hasText: done.name }).count()) >= 1,
  await page.locator("#side").innerText(),
);
await page.screenshot({ path: folder + "/lk4.png" });
await page.locator("#list .row.mail").first().click();
await page.waitForTimeout(900);
ok("a spam mail has the warning", /spam folder|scam|fake|looks like/i.test(await page.locator("#read").innerText()));
ok("no images or links", (await page.locator("#read a.file").count()) === 0);
await page.screenshot({ path: folder + "/lk5.png" });
await page.setViewportSize({ width: 420, height: 800 });
await goTo("g/3");
await page.screenshot({ path: folder + "/lk6.png" });
await browser.close();
