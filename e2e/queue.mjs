import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 800 } });
p.setDefaultTimeout(20000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = h;
  }, encodeURIComponent(h));
  await p.waitForTimeout(300);
};
const t = (s) => p.locator("#toast", { hasText: s }).waitFor();
const tt = () => p.locator("#toast").innerText();
const st = () => p.evaluate(async () => (await fetch("api/state")).json());
let calls = [];
let slow = 0;
await p.route("**/api/batch", async (r) => {
  calls.push(r.request().postDataJSON().steps);
  await new Promise((f) => setTimeout(f, slow));
  await r.continue();
});
await p.goto(url);
await t("new");
await p.locator("#hint button").click();
// mails, one by one
await go("inbox");
const row = () => p.locator(".row.mail");
const first = async () => await row().first().innerText();
const n = async () => Number((await p.locator("#list .bar .num").first().innerText()).replace(/\D/g, ""));
const total = await n();
for (let i = 0; i < 4; i++) {
  await row().first().hover();
  await row().first().getByRole("button", { name: "Archive" }).click();
}
ok("four gone at once, nothing sent", (await n()) === total - 4 && calls.length === 0);
ok("toast " + (await tt()), /4 mails wait/.test(await tt()));
await p.screenshot({ path: S + "/queue1.png" });
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await t("Nothing changed");
ok("cancel brings them back", (await n()) === total);
await p.waitForTimeout(3000);
ok("cancel sends nothing", calls.length === 0);
const before = (await st()).batches.length;
slow = 1500;
for (let i = 0; i < 3; i++) {
  await row().first().hover();
  await row().first().getByRole("button", { name: "Archive" }).click();
}
await row().first().hover();
await row().first().getByRole("button", { name: "Delete" }).click();
await p.waitForFunction(() => document.querySelector("#status.on"));
ok("scan is off while it works", await p.locator("#status").isDisabled());
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
ok("more clicks work meanwhile", (await n()) === total - 5);
await t(/archived.*(trash|deleted)/);
console.log("result:", await tt());
ok("two requests, first has 2 steps", calls.length === 2 && calls[0].length === 2 && calls[1].length === 1);
ok("numbers stay", (await n()) === total - 5);
slow = 0;
calls = [];
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await t("back");
ok("undo takes all, in one request", calls.length === 1 && (await n()) === total);
// groups, fast, without "List changed"
await go("g/3");
calls = [];
const rows = p.locator("#list .row");
const names = [];
const rn = await rows.count();
for (let i = 0; i < 3; i++) {
  const r = rows.first();
  names.push((await r.innerText()).split("\n")[0]);
  await r.hover();
  await r
    .getByRole("button", { name: /Archive once|Archive always|Archive/ })
    .first()
    .click();
  if ((await p.locator("#menu [role=menuitem]").count()) && (await p.locator("#menu").isVisible()))
    await p.locator("[role=menuitem]").last().click();
}
ok("three groups gone at once", (await rows.count()) === rn - 3 && calls.length === 0);
await t(/archived/);
console.log("groups:", names.join(" | "), "->", await tt());
ok("one request, no error", calls.length === 1 && calls[0].length === 3 && !(await p.locator("#toast.bad").count()));
const back = (await rows.count()) - (rn - 3);
const left = (await st()).rows.filter((r) => r.group === 3 && Object.values(r.counts).reduce((a, b) => a + b, 0) > 0);
const star = (r) => Object.values(r.starred).reduce((a, b) => a + b, 0);
const all = (r) => Object.values(r.counts).reduce((a, b) => a + b, 0);
const only = left.filter((r) => star(r) === all(r));
console.log("rows back:", back, "rows with only starred mail:", only.length);
ok(
  "only starred mail comes back, and the message says it",
  back === only.length && (!back || /kept|stay/.test(await tt())),
);
// another action goes after the queue
await go("inbox");
calls = [];
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
await p.locator("#status").click();
await p.waitForFunction(() => document.querySelector("#scan .spin"));
await p.waitForTimeout(1200);
ok("scan sends the queue first", calls.length === 1);
await t(/No new|new|archived/);
await p.waitForTimeout(800);
// closing the page sends the queue
const m0 = (await st()).batches.length;
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
await p.unroute("**/api/batch");
await p.goto("about:blank");
await p.waitForTimeout(1500);
await p.goto(url);
await p.waitForTimeout(800);
ok("a closed page still sends", (await st()).batches.length === m0 + 1);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
