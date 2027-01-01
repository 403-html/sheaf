import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(9000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(400);
};
const text = () => page.locator("#toast").innerText();
const toast = (wanted) => page.locator("#toast", { hasText: wanted }).waitFor({ timeout: 15000 });
const readState = () => page.evaluate(async () => (await fetch("api/state")).json());
const num = async (hash) =>
  Number(
    ((await page.locator(`#side a[href="#${encodeURIComponent(hash)}"] .num`).allInnerTexts())[0] ?? "0").replace(
      /\D/g,
      "",
    ),
  );
let calls = [];
let flags = [];
await page.route("**/api/batch", async (route) => {
  calls.push(route.request().postDataJSON().steps);
  await route.continue();
});
await page.route("**/api/flag", async (route) => {
  flags.push(route.request().postDataJSON());
  await route.continue();
});
await page.goto(url);
await toast("new");
await page.locator("#hint button").first().click();
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "look", Value: JSON.stringify({ stars: true }) }),
  }),
);
await page.reload();
await page.locator("#list .row").first().waitFor();
const pick = async (row, name) => {
  await row.hover();
  await row
    .getByRole("button", { name: /change group|group/i })
    .first()
    .click();
  await page.locator("#menu").getByText(name, { exact: true }).click();
};
await goTo("g/3");
const rows = page.locator("#list .row.group");
const total = await rows.count();
const whole = await num("inbox");
const pat = await num("g/3");
for (const group of ["Bank", "Work", "Health"]) await pick(rows.first(), group);
ok(
  "three rows left at once, nothing sent",
  (await rows.count()) === total - 3 && calls.length === 0,
  await rows.count(),
);
ok(
  "they show in their groups",
  (await num("g/2/Bank")) > 0 && (await num("g/2/HR")) > 0 && (await num("g/2/Health")) > 0,
);
ok("whole inbox is the same", (await num("inbox")) === whole && (await num("g/3")) < pat);
console.log(await text());
await page.screenshot({ path: folder + "/multi.png" });
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await toast("Nothing changed");
ok("cancel brings them back", (await rows.count()) === total && (await num("g/2/Bank")) === 0);
await page.waitForTimeout(2800);
ok("nothing sent", calls.length === 0);
for (const group of ["Bank", "Work"]) await pick(rows.first(), group);
const bank = await num("g/2/Bank");
await goTo("g/2/Bank");
await rows.first().click();
await page.locator(".row.mail").first().waitFor();
await toast("2 senders");
ok("one request", calls.length === 1 && calls[0].length === 2);
await page.waitForTimeout(500);
ok(
  "the open group stays open",
  (await page.locator(".row.mail").count()) > 0 && (await num("g/2/Bank")) === bank,
  `${await page.locator(".row.mail").count()} ${await num("g/2/Bank")}`,
);
// a move and an archive together
calls = [];
await goTo("g/3");
await pick(rows.first(), "Health");
{
  const row = rows.first();
  await row.hover();
  await row
    .getByRole("button", { name: /^Archive/ })
    .last()
    .click();
  if (await page.locator("#menu").isVisible()) await page.locator("#menu button, #menu [role=menuitem]").last().click();
}
await toast(/archived/);
console.log(await text());
ok("mixed in one request", calls.length === 1 && calls[0].length === 2);
// people and suspicious
calls = [];
await goTo("g/6");
const oneTotal = await rows.count();
await rows.first().hover();
await rows.first().getByRole("button", { name: "Change group" }).click();
await page.keyboard.press("Escape");
await rows.first().click({ button: "right" });
await page.locator("#menu").getByText("Not a person").click();
ok("not a person leaves at once", (await rows.count()) === oneTotal - 1 && calls.length === 0);
await toast(/Saved|saved/);
ok("and stays away", (await rows.count()) === oneTotal - 1);
// rules
await goTo("rules");
calls = [];
const part = page.locator("#list .row");
const otherTotal = await part.count();
console.log("rules", otherTotal);
for (let i = 0; i < 3; i++) {
  await part.first().hover();
  await part.first().getByRole("button", { name: "Remove", exact: true }).click();
}
ok("three rules gone at once", (await part.count()) === otherTotal - 3 && calls.length === 0, await part.count());
console.log(await text());
await toast("3 rules removed");
ok("one request, they stay away", calls.length === 1 && (await part.count()) === otherTotal - 3);
// read and star
await goTo("inbox");
flags = [];
const mail = page.locator(".row.mail");
for (let i = 0; i < 4; i++) {
  await mail.nth(i).click({ button: "right" });
  await page
    .locator("#menu")
    .getByText(/^Star$|^Remove star$/)
    .click();
}
await page.waitForTimeout(1500);
console.log(JSON.stringify(flags));
ok("stars go together", flags.length > 0 && flags.length <= 2 && flags.flatMap((done) => done.IDs).length === 4);
const stars = (await readState()).rows.flatMap((row) => Object.values(row.starred)).reduce((sum, one) => sum + one, 0);
ok("the number fits", (await num("starred")) === stars, `${await num("starred")} ${stars}`);
await mail.nth(1).click({ button: "right" });
await page
  .locator("#menu")
  .getByText(/^Star$|^Remove star$/)
  .click();
const cls = await page.locator(".row.mail").nth(1).innerHTML();
await goTo("unread");
await goTo("inbox");
await page.waitForTimeout(1200);
ok(
  "a fast page change keeps the star",
  (await readState()).rows.flatMap((row) => Object.values(row.starred)).reduce((sum, one) => sum + one, 0) !== stars,
);
await Promise.all(
  browser
    .contexts()
    .flatMap((onePart) => [onePart, ...onePart.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
