import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 800 } });
page.setDefaultTimeout(20000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = target;
  }, encodeURIComponent(hash));
  await page.waitForTimeout(300);
};
const toast = (wanted) => page.locator("#toast", { hasText: wanted }).waitFor();
const text = () => page.locator("#toast").innerText();
const readState = () => page.evaluate(async () => (await fetch("api/state")).json());
let calls = [];
let slow = 0;
await page.route("**/api/batch", async (route) => {
  calls.push(route.request().postDataJSON().steps);
  await new Promise((resolve) => setTimeout(resolve, slow));
  await route.continue();
});
await page.goto(url);
await toast("new");
await page.locator("#hint button").click();
// mails, one by one
await goTo("inbox");
const row = () => page.locator(".row.mail");
const first = async () => await row().first().innerText();
const oneText = async () => Number((await page.locator("#list .bar .num").first().innerText()).replace(/\D/g, ""));
const total = await oneText();
for (let i = 0; i < 4; i++) {
  await row().first().hover();
  await row().first().getByRole("button", { name: "Archive" }).click();
}
ok("four gone at once, nothing sent", (await oneText()) === total - 4 && calls.length === 0);
ok("toast " + (await text()), /4 mails wait/.test(await text()));
await page.screenshot({ path: folder + "/queue1.png" });
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await toast("Nothing changed");
ok("cancel brings them back", (await oneText()) === total);
await page.waitForTimeout(3000);
ok("cancel sends nothing", calls.length === 0);
const before = (await readState()).batches.length;
slow = 1500;
for (let i = 0; i < 3; i++) {
  await row().first().hover();
  await row().first().getByRole("button", { name: "Archive" }).click();
}
await row().first().hover();
await row().first().getByRole("button", { name: "Delete" }).click();
await page.waitForFunction(() => document.querySelector("#status.on"));
ok("scan is off while it works", await page.locator("#status").isDisabled());
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
ok("more clicks work meanwhile", (await oneText()) === total - 5);
await toast(/archived.*(trash|deleted)/);
console.log("result:", await text());
ok("two requests, first has 2 steps", calls.length === 2 && calls[0].length === 2 && calls[1].length === 1);
ok("numbers stay", (await oneText()) === total - 5);
slow = 0;
calls = [];
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await toast("back");
ok("undo takes all, in one request", calls.length === 1 && (await oneText()) === total);
// groups, fast, without "List changed"
await goTo("g/3");
calls = [];
const rows = page.locator("#list .row");
const names = [];
const oneTotal = await rows.count();
for (let i = 0; i < 3; i++) {
  const node = rows.first();
  names.push((await node.innerText()).split("\n")[0]);
  await node.hover();
  await node
    .getByRole("button", { name: /Archive once|Archive always|Archive/ })
    .first()
    .click();
  if ((await page.locator("#menu [role=menuitem]").count()) && (await page.locator("#menu").isVisible()))
    await page.locator("[role=menuitem]").last().click();
}
ok("three groups gone at once", (await rows.count()) === oneTotal - 3 && calls.length === 0);
await toast(/archived/);
console.log("groups:", names.join(" | "), "->", await text());
ok("one request, no error", calls.length === 1 && calls[0].length === 3 && !(await page.locator("#toast.bad").count()));
const back = (await rows.count()) - (oneTotal - 3);
const left = (await readState()).rows.filter(
  (oneRow) => oneRow.group === 3 && Object.values(oneRow.counts).reduce((sum, one) => sum + one, 0) > 0,
);
const star = (oneRow) => Object.values(oneRow.starred).reduce((sum, one) => sum + one, 0);
const all = (oneRow) => Object.values(oneRow.counts).reduce((sum, one) => sum + one, 0);
const only = left.filter((oneRow) => star(oneRow) === all(oneRow));
console.log("rows back:", back, "rows with only starred mail:", only.length);
ok(
  "only starred mail comes back, and the message says it",
  back === only.length && (!back || /kept|stay/.test(await text())),
);
// another action goes after the queue
await goTo("inbox");
calls = [];
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
await page.locator("#status").click();
await page.waitForFunction(() => document.querySelector("#scan .spin"));
await page.waitForTimeout(1200);
ok("scan sends the queue first", calls.length === 1);
await toast(/No new|new|archived/);
await page.waitForTimeout(800);
// closing the page sends the queue
const movesBefore = (await readState()).batches.length;
await row().first().hover();
await row().first().getByRole("button", { name: "Archive" }).click();
await page.unroute("**/api/batch");
await page.goto("about:blank");
await page.waitForTimeout(1500);
await page.goto(url);
await page.waitForTimeout(800);
ok("a closed page still sends", (await readState()).batches.length === movesBefore + 1);
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
