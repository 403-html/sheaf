import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
p.setDefaultTimeout(9000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(400);
};
const tt = () => p.locator("#toast").innerText();
const t = (s) => p.locator("#toast", { hasText: s }).waitFor({ timeout: 15000 });
const st = () => p.evaluate(async () => (await fetch("api/state")).json());
const num = async (h) =>
  Number(
    ((await p.locator(`#side a[href="#${encodeURIComponent(h)}"] .num`).allInnerTexts())[0] ?? "0").replace(/\D/g, ""),
  );
let calls = [];
let flags = [];
await p.route("**/api/batch", async (r) => {
  calls.push(r.request().postDataJSON().steps);
  await r.continue();
});
await p.route("**/api/flag", async (r) => {
  flags.push(r.request().postDataJSON());
  await r.continue();
});
await p.goto(url);
await t("new");
await p.locator("#hint button").first().click();
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "look", Value: JSON.stringify({ stars: true }) }),
  }),
);
await p.reload();
await p.locator("#list .row").first().waitFor();
const pick = async (r, name) => {
  await r.hover();
  await r
    .getByRole("button", { name: /change group|group/i })
    .first()
    .click();
  await p.locator("#menu").getByText(name, { exact: true }).click();
};
await go("g/3");
const rows = p.locator("#list .row.group");
const n0 = await rows.count();
const whole = await num("inbox");
const pat = await num("g/3");
for (const g of ["Bank", "Work", "Health"]) await pick(rows.first(), g);
ok("three rows left at once, nothing sent", (await rows.count()) === n0 - 3 && calls.length === 0, await rows.count());
ok(
  "they show in their groups",
  (await num("g/2/Bank")) > 0 && (await num("g/2/HR")) > 0 && (await num("g/2/Health")) > 0,
);
ok("whole inbox is the same", (await num("inbox")) === whole && (await num("g/3")) < pat);
console.log(await tt());
await p.screenshot({ path: S + "/multi.png" });
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await t("Nothing changed");
ok("cancel brings them back", (await rows.count()) === n0 && (await num("g/2/Bank")) === 0);
await p.waitForTimeout(2800);
ok("nothing sent", calls.length === 0);
for (const g of ["Bank", "Work"]) await pick(rows.first(), g);
const bank = await num("g/2/Bank");
await go("g/2/Bank");
await rows.first().click();
await p.locator(".row.mail").first().waitFor();
await t("2 senders");
ok("one request", calls.length === 1 && calls[0].length === 2);
await p.waitForTimeout(500);
ok(
  "the open group stays open",
  (await p.locator(".row.mail").count()) > 0 && (await num("g/2/Bank")) === bank,
  `${await p.locator(".row.mail").count()} ${await num("g/2/Bank")}`,
);
// a move and an archive together
calls = [];
await go("g/3");
await pick(rows.first(), "Health");
{
  const r = rows.first();
  await r.hover();
  await r
    .getByRole("button", { name: /^Archive/ })
    .last()
    .click();
  if (await p.locator("#menu").isVisible()) await p.locator("#menu button, #menu [role=menuitem]").last().click();
}
await t(/archived/);
console.log(await tt());
ok("mixed in one request", calls.length === 1 && calls[0].length === 2);
// people and suspicious
calls = [];
await go("g/6");
const pn = await rows.count();
await rows.first().hover();
await rows.first().getByRole("button", { name: "Change group" }).click();
await p.keyboard.press("Escape");
await rows.first().click({ button: "right" });
await p.locator("#menu").getByText("Not a person").click();
ok("not a person leaves at once", (await rows.count()) === pn - 1 && calls.length === 0);
await t(/Saved|saved/);
ok("and stays away", (await rows.count()) === pn - 1);
// rules
await go("rules");
calls = [];
const rr = p.locator("#list .row");
const rn = await rr.count();
console.log("rules", rn);
for (let i = 0; i < 3; i++) {
  await rr.first().hover();
  await rr.first().getByRole("button", { name: "Remove", exact: true }).click();
}
ok("three rules gone at once", (await rr.count()) === rn - 3 && calls.length === 0, await rr.count());
console.log(await tt());
await t("3 rules removed");
ok("one request, they stay away", calls.length === 1 && (await rr.count()) === rn - 3);
// read and star
await go("inbox");
flags = [];
const mail = p.locator(".row.mail");
for (let i = 0; i < 4; i++) {
  await mail.nth(i).click({ button: "right" });
  await p
    .locator("#menu")
    .getByText(/^Star$|^Remove star$/)
    .click();
}
await p.waitForTimeout(1500);
console.log(JSON.stringify(flags));
ok("stars go together", flags.length > 0 && flags.length <= 2 && flags.flatMap((f) => f.IDs).length === 4);
const stars = (await st()).rows.flatMap((r) => Object.values(r.starred)).reduce((a, b) => a + b, 0);
ok("the number fits", (await num("starred")) === stars, `${await num("starred")} ${stars}`);
await mail.nth(1).click({ button: "right" });
await p
  .locator("#menu")
  .getByText(/^Star$|^Remove star$/)
  .click();
const cls = await p.locator(".row.mail").nth(1).innerHTML();
await go("unread");
await go("inbox");
await p.waitForTimeout(1200);
ok(
  "a fast page change keeps the star",
  (await st()).rows.flatMap((r) => Object.values(r.starred)).reduce((a, b) => a + b, 0) !== stars,
);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
