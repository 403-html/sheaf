import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 800 } });
p.setDefaultTimeout(9000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.mouse.move(5, 5);
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const rows = p.locator("#list .row");
const num = async (h) =>
  Number((await p.locator(`#side a[href="#${encodeURIComponent(h)}"] .num`).innerText()).replace(/\D/g, ""));
const names = (r) => r.locator(".acts button").evaluateAll((x) => x.map((e) => e.getAttribute("aria-label")));
const q = (r, n) => r.locator(`.quick[aria-label="${n}"]`);
const high = () => rows.first().evaluate((e) => e.getBoundingClientRect().height);
let calls = [];
await p.route("**/api/batch", async (r) => {
  calls.push(r.request().postDataJSON().steps);
  await r.continue();
});
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.evaluate(async () => {
  const post = (u, d) =>
    fetch("/api/" + u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(d) });
  await post("pref", { Name: "intro", Value: "2" });
  await post("builtin", { Name: "School", off: true });
});
await p.reload();
await rows.first().waitFor();
await p.waitForTimeout(2000);
await go("g/3");
const h0 = await high();
const old = await names(rows.first());
ok("off at the start", old[0] === "Change group", old.join());
await go("settings/layout");
await p.locator('#list [data-word="quick"]').click();
await go("g/3");
const now = await names(rows.first());
ok(
  "the groups replace Change group",
  now.join() === ["Security", "Work", "Bank", "Health", "Government", ...old.slice(1)].join(),
  now.join(),
);
ok("the row is as high as before", (await high()) === h0, await high());
await p.screenshot({ path: S + "/quick1.png" });
await rows.first().click({ button: "right" });
ok("the right click still has it", /Change group/.test(await p.locator("#menu").innerText()));
await p.keyboard.press("Escape");
const n0 = await rows.count();
const spot = await q(rows.first(), "Bank").boundingBox();
for (let i = 0; i < 3; i++) {
  await p.mouse.click(spot.x + 8, spot.y + 8);
  await p.waitForTimeout(80);
}
ok(
  "three clicks at one place move three rows",
  (await rows.count()) === n0 - 3 && calls.length === 0,
  await rows.count(),
);
await p.locator("#toast", { hasText: "3 senders" }).waitFor({ timeout: 15000 });
ok("one request", calls.length === 1 && calls[0].length === 3);
calls = [];
const bx = await rows.first().boundingBox();
await p.mouse.move(bx.x + 300, bx.y + 20);
await p.waitForTimeout(150);
for (const k of "242") {
  await p.keyboard.press(k);
  await p.waitForTimeout(200);
}
ok("number keys do nothing", (await rows.count()) === n0 - 3 && calls.length === 0);
ok("no number in the tooltip", (await q(rows.first(), "Bank").getAttribute("data-tip")) === "Bank");
await go("g/2");
ok(
  "the own group is lit",
  (await rows.locator(".quick.here").count()) === (await rows.count()),
  JSON.stringify(
    await p.evaluate(async () =>
      (await (await fetch("/api/state")).json()).rows
        .filter((r) => r.group === 2)
        .map((r) => [r.sender, r.pattern, r.reasons]),
    ),
  ),
);
ok(
  "all icons have one size",
  new Set(
    await rows
      .first()
      .locator(".acts .icon")
      .evaluateAll((x) => x.map((e) => e.getBoundingClientRect().width)),
  ).size === 1,
);
await p.screenshot({ path: S + "/quick4.png" });
for (const g of [2, 6, 4, 1, 3]) {
  await go("g/" + g);
  const l = await rows.evaluateAll((x) =>
    x.map((e) => {
      const a = e.querySelector(".at-acts").getBoundingClientRect();
      const i = [...e.querySelectorAll(".acts button")].map((x) => x.getBoundingClientRect());
      return [
        Math.round(i[0].left - a.left),
        Math.round(i.at(-1).right - a.right),
        new Set(i.map((x) => x.top + x.height / 2)).size,
      ];
    }),
  );
  ok(
    "inside the column, one line, group " + g,
    l.every((x) => x[0] >= 0 && x[1] <= 0 && x[2] === 1),
    JSON.stringify(l),
  );
  if (g === 6) await p.screenshot({ path: S + "/quick5.png" });
}
await go("g/7");
ok("not in Spam", (await p.locator("#list .quick").count()) === 0);
await go("g/5");
const s0 = await rows.count();
const x0 = await num("g/2/Health");
await rows.first().hover();
await p.screenshot({ path: S + "/quick3.png" });
await q(rows.first(), "Health").click();
ok("Single: the mail goes at once", (await rows.count()) === s0 - 1, await rows.count());
ok("and counts in its group", (await num("g/2/Health")) === x0 + 1);
await p.waitForTimeout(4500);
ok("and stays there", (await rows.count()) === s0 - 1 && (await num("g/2/Health")) === x0 + 1);
await p.setViewportSize({ width: 700, height: 700 });
await go("g/3");
await p.screenshot({ path: S + "/quick2.png" });
ok("no overflow when narrow", !(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth)));
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
