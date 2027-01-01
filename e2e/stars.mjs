import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (oneName, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", oneName, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
const until = async (value) => {
  for (let i = 0; i < 40 && (await num()) !== value; i++) await page.waitForTimeout(100);
  return (await num()) === value;
};
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const hint = page.locator("#hint");
const row = (i) => page.locator("#list .row.mail").nth(i);
const num = async () =>
  Number(
    await page
      .locator('#side a[href="#starred"] .num')
      .innerText()
      .catch(() => "0"),
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
ok("first bubble", /Whole inbox/.test(await hint.innerText()));
await hint.getByRole("button", { name: "OK" }).click();
await page.waitForTimeout(200);
const name = await num();
ok(
  "second bubble with the number",
  (await hint.innerText()).startsWith(`${name} starred mails`),
  await hint.innerText(),
);
await page.screenshot({ path: folder + "/st1.png" });
await hint.getByRole("button", { name: "Review" }).click();
await row(0).waitFor();
ok("opens the starred mail", (await page.url()).endsWith("#starred") && (await hint.isHidden()));
await page.reload();
await row(0).waitFor();
ok("bubble does not come back", await hint.isHidden());
await row(0).hover();
await row(0).getByRole("button", { name: "Remove star" }).click();
ok("the number goes down", await until(name - 1), `${name} ${await num()}`);
await goTo("inbox");
await page.waitForTimeout(300);
const subj = await page.locator("#list .row.mail:not(:has(.starred))").nth(3).innerText();
console.log(subj.replace(/\n/g, "|"));
const all = page.locator("#list .row.mail:not(:has(.starred))");
const plain = { last: () => all.nth(3) };
await plain.last().hover();
ok("no way to add on a row", !(await plain.last().getByRole("button", { name: "Star", exact: true }).count()));
await plain.last().click({ button: "right" });
ok(
  "not in the menu",
  !(await page.getByRole("menuitem").allInnerTexts()).includes("Star") &&
    (await page.getByRole("menuitem").count()) > 2,
);
await page.keyboard.press("Escape");
await plain.last().click();
await page.locator("#read .whom").waitFor();
ok("not in the open mail", !(await page.locator("#read").getByRole("button", { name: "Star", exact: true }).count()));
await page.keyboard.press("s");
await page.waitForTimeout(400);
ok("key s adds nothing", (await num()) === name - 1);
await goTo("settings/layout");
const toggle = page.locator('#list [data-word="stars-new"]');
ok("switch is off", (await toggle.getAttribute("aria-checked")) === "false");
await toggle.click();
ok(
  "switch on, focus stays",
  (await toggle.getAttribute("aria-checked")) === "true" &&
    (await toggle.evaluate((node) => node === document.activeElement)),
);
await toggle.scrollIntoViewIfNeeded();
await page.screenshot({ path: folder + "/st2.png" });
const keep = page.locator('#list [data-word="stars-keep"]');
const off = async () =>
  page.evaluate(
    async () => (await (await fetch("/api/state")).json()).builtins.find((second) => second.name === "Starred").off,
  );
ok("keep is on", (await keep.getAttribute("aria-checked")) === "true");
await keep.click();
await page.waitForTimeout(2500);
ok(
  "keep goes off, focus stays",
  (await off()) &&
    (await keep.getAttribute("aria-checked")) === "false" &&
    (await keep.evaluate((node) => node === document.activeElement)),
);
await keep.click();
await page.waitForTimeout(2500);
ok("and on", !(await off()));
await goTo("rules/built");
ok(
  "not between the groups",
  !(await page.locator('#list [data-rule="Starred"]').count()) &&
    (await page.locator('#list [data-rule="Bank"]').count()) === 1,
);
await goTo("inbox");
await plain.last().hover();
await plain.last().getByRole("button", { name: "Star", exact: true }).click();
ok("now a star can be added", await until(name), `${name} ${await num()}`);
await browser.close();
