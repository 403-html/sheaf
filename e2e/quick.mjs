import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 800 } });
page.setDefaultTimeout(9000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.mouse.move(5, 5);
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const rows = page.locator("#list .row");
const num = async (hash) =>
  Number((await page.locator(`#side a[href="#${encodeURIComponent(hash)}"] .num`).innerText()).replace(/\D/g, ""));
const names = (row) =>
  row.locator(".acts button").evaluateAll((nodes) => nodes.map((node) => node.getAttribute("aria-label")));
const find = (row, name) => row.locator(`.quick[aria-label="${name}"]`);
const high = () => rows.first().evaluate((node) => node.getBoundingClientRect().height);
let calls = [];
await page.route("**/api/batch", async (route) => {
  calls.push(route.request().postDataJSON().steps);
  await route.continue();
});
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.evaluate(async () => {
  const post = (address, data) =>
    fetch("/api/" + address, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
  await post("pref", { Name: "intro", Value: "2" });
  await post("builtin", { Name: "School", off: true });
});
await page.reload();
await rows.first().waitFor();
await page.waitForTimeout(2000);
await goTo("g/3");
const heightBefore = await high();
const old = await names(rows.first());
ok("off at the start", old[0] === "Change group", old.join());
await goTo("settings/layout");
await page.locator('#list [data-word="quick"]').click();
await goTo("g/3");
const now = await names(rows.first());
ok(
  "the groups replace Change group",
  now.join() === ["Security", "Work", "Bank", "Health", "Government", ...old.slice(1)].join(),
  now.join(),
);
ok("the row is as high as before", (await high()) === heightBefore, await high());
await page.screenshot({ path: folder + "/quick1.png" });
await rows.first().click({ button: "right" });
ok("the right click still has it", /Change group/.test(await page.locator("#menu").innerText()));
await page.keyboard.press("Escape");
const total = await rows.count();
const spot = await find(rows.first(), "Bank").boundingBox();
for (let i = 0; i < 3; i++) {
  await page.mouse.click(spot.x + 8, spot.y + 8);
  await page.waitForTimeout(80);
}
ok(
  "three clicks at one place move three rows",
  (await rows.count()) === total - 3 && calls.length === 0,
  await rows.count(),
);
await page.locator("#toast", { hasText: "3 senders" }).waitFor({ timeout: 15000 });
ok("one request", calls.length === 1 && calls[0].length === 3);
calls = [];
const box = await rows.first().boundingBox();
await page.mouse.move(box.x + 300, box.y + 20);
await page.waitForTimeout(150);
for (const index of "242") {
  await page.keyboard.press(index);
  await page.waitForTimeout(200);
}
ok("number keys do nothing", (await rows.count()) === total - 3 && calls.length === 0);
ok("no number in the tooltip", (await find(rows.first(), "Bank").getAttribute("data-tip")) === "Bank");
await goTo("g/2");
ok(
  "the own group is lit",
  (await rows.locator(".quick.here").count()) === (await rows.count()),
  JSON.stringify(
    await page.evaluate(async () =>
      (await (await fetch("/api/state")).json()).rows
        .filter((row) => row.group === 2)
        .map((row) => [row.sender, row.pattern, row.reasons]),
    ),
  ),
);
ok(
  "all icons have one size",
  new Set(
    await rows
      .first()
      .locator(".acts .icon")
      .evaluateAll((nodes) => nodes.map((node) => node.getBoundingClientRect().width)),
  ).size === 1,
);
await page.screenshot({ path: folder + "/quick4.png" });
for (const group of [2, 6, 4, 1, 3]) {
  await goTo("g/" + group);
  const rect = await rows.evaluateAll((nodes) =>
    nodes.map((node) => {
      const oneRect = node.querySelector(".at-acts").getBoundingClientRect();
      const i = [...node.querySelectorAll(".acts button")].map((one) => one.getBoundingClientRect());
      return [
        Math.round(i[0].left - oneRect.left),
        Math.round(i.at(-1).right - oneRect.right),
        new Set(i.map((one) => one.top + one.height / 2)).size,
      ];
    }),
  );
  ok(
    "inside the column, one line, group " + group,
    rect.every((one) => one[0] >= 0 && one[1] <= 0 && one[2] === 1),
    JSON.stringify(rect),
  );
  if (group === 6) await page.screenshot({ path: folder + "/quick5.png" });
}
await goTo("g/7");
ok("not in Spam", (await page.locator("#list .quick").count()) === 0);
await goTo("g/5");
const oneTotal = await rows.count();
const healthBefore = await num("g/2/Health");
await rows.first().hover();
await page.screenshot({ path: folder + "/quick3.png" });
await find(rows.first(), "Health").click();
ok("Single: the mail goes at once", (await rows.count()) === oneTotal - 1, await rows.count());
ok("and counts in its group", (await num("g/2/Health")) === healthBefore + 1);
await page.waitForTimeout(4500);
ok("and stays there", (await rows.count()) === oneTotal - 1 && (await num("g/2/Health")) === healthBefore + 1);
await page.setViewportSize({ width: 700, height: 700 });
await goTo("g/3");
await page.screenshot({ path: folder + "/quick2.png" });
ok("no overflow when narrow", !(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)));
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
