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
const nav = (hash) => page.locator(`#side a.nav[href="#${encodeURIComponent(hash)}"] .arrived`);
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.evaluate(async () => {
  for (const Name of ["Bank", "Security"])
    await fetch("api/builtin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Name, auto: true }),
    });
});
// New mail, as the server would tell it, until the page tells about the visit.
const seen = new Set();
const posts = [];
await page.route("**/api/visit", async (route) => {
  const body = route.request().postDataJSON();
  posts.push(body);
  body.Places.forEach((one) => seen.add(one));
  await route.continue();
});
let cut = 0;
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  state.fresh = {};
  state.since = {};
  const put = (row, name) => {
    if (!row) return;
    const id = Object.keys(row.counts)[0];
    const place = (row.group === 2 ? "2/" + row.reasons[0] : row.group) + "@" + id;
    if (name && !seen.has(place)) {
      state.fresh[row.key] = { [id]: name };
      state.since[row.key] = { [id]: cut };
    }
  };
  const group = (name) => state.rows.filter((one) => one.group === name);
  put(group(6)[0], 2);
  put(group(6).at(-1), 1);
  put(group(4)[0], 1);
  put(
    group(2).find((row) => row.reasons[0] === "Bank"),
    3,
  );
  await route.fulfill({ json: state });
});
const key = await page.evaluate(
  async () => (await (await fetch("api/state")).json()).rows.filter((one) => one.group === 6)[0].key,
);
const two = await page.evaluate(
  async (value) =>
    (await (await fetch("api/mails?" + new URLSearchParams({ key: value, limit: 50 }))).json()).items.map(
      (one) => one.id,
    ),
  key,
);
console.log("ids", two.slice(0, 5));
cut = two[0] - 1;
let run = 0;
while (two[run] > cut) run++;
await page.evaluate(
  async ([value, ids]) => {
    const post = (address, data) =>
      fetch("/api/" + address, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
      });
    await post("read/all", { Account: 0, Key: value });
    await post("flag", { IDs: ids, Seen: true, On: false });
    const last = (await (await fetch("api/state")).json()).rows.filter((one) => one.group === 6).at(-1).key;
    const oneLine = (await (await fetch("api/mails?" + new URLSearchParams({ key: last, limit: 5 }))).json()).items[0]
      .id;
    await post("flag", { IDs: [oneLine], Seen: true, On: false });
  },
  [key, two.slice(0, run)],
);
await goTo("inbox");
await page.reload();
await page.locator("#side .kind").first().waitFor();
await page.waitForTimeout(1200);
ok("People has 3", (await nav("g/6").innerText()) === "3");
ok("Bank has 3", (await nav("g/2/Bank").innerText()) === "3");
ok("Protected is quiet when open", !(await nav("g/2").isVisible()));
ok("no post before a visit", posts.length === 0);
await page.screenshot({ path: folder + "/fr1.png" });
await page.locator("#side .foldrow .ib").click();
await page.waitForTimeout(200);
ok("closed Protected tells it", (await nav("g/2").innerText()) === "3");
await page.locator("#side .foldrow .ib").click();
await goTo("g/6");
ok("the mark goes away", (await nav("g/6").count()) === 0);
ok("rows keep it", (await page.locator("#list .arrived").count()) === 2, await page.locator("#list .arrived").count());
{
  const part = page.locator("#list .row.group");
  ok(
    "new senders first",
    (await part.nth(0).locator(".arrived").count()) + (await part.nth(1).locator(".arrived").count()) === 2,
  );
  ok(
    "the line is below them",
    (await part.nth(1).locator(".recent").count()) === 1 && (await page.locator(".recent").count()) === 1,
  );
  ok("text", (await page.locator(".recent").innerText()) === "Above are recent mails");
  const rect = await part.evaluateAll((nodes) => nodes.map((node) => node.getBoundingClientRect().height));
  ok("same height", new Set(rect).size === 1, rect);
}
ok(
  "one post",
  posts.length === 1 && posts[0].Places.every((one) => one.startsWith("6@")) && posts[0].Newest > 0,
  JSON.stringify(posts),
);
await page.screenshot({ path: folder + "/fr2.png" });
await page.locator("#list .row.group").first().click();
await page.locator(".row.mail").first().waitFor();
await page.waitForTimeout(400);
{
  const node = await page
    .locator(".row.mail")
    .evaluateAll((nodes) => nodes.findIndex((oneNode) => oneNode.querySelector(".recent")));
  ok("line in the mails", node === run - 1, `${node} ${run}`);
  await page.screenshot({ path: folder + "/fr4.png" });
}
const read = (i) => page.locator(".row.mail").nth(i).click();
const line = () =>
  page.locator(".row.mail").evaluateAll((nodes) => nodes.findIndex((node) => node.querySelector(".recent")));
const findUnread = () => page.locator(".row.mail").evaluateAll((nodes) => nodes.map((node) => node.className));
console.log("unread", (await findUnread()).slice(0, 3));
for (let i = 0; i < run; i++) {
  await read(i);
  await page.waitForFunction((index) => !document.querySelectorAll(".row.mail")[index].classList.contains("new"), i);
  await page.waitForTimeout(400);
}
ok("no line after all new mails are read", (await line()) === -1, await line());
await page.evaluate(() => {
  location.hash = encodeURIComponent("g/6");
});
await page.waitForTimeout(700);
console.log(
  "rows",
  await page
    .locator("#list .row.group")
    .evaluateAll((nodes) => nodes.slice(0, 4).map((node) => node.innerText.replace(/\n+/g, " "))),
  await page.evaluate(async () =>
    (await (await fetch("api/state")).json()).rows
      .filter((one) => one.group === 6)
      .map((row) => [row.name, row.unread]),
  ),
);
await page
  .waitForFunction(() => document.querySelectorAll("#list .arrived").length === 1, null, { timeout: 6000 })
  .catch(() => {});
ok(
  "the row loses its mark",
  (await page.locator("#list .arrived").count()) === 1,
  await page.locator("#list .arrived").count(),
);
ok(
  "the line moves up",
  (await page.locator("#list .row.group").nth(0).locator(".recent").count()) === 1 &&
    (await page.locator(".recent").count()) === 1,
);
await page.screenshot({ path: folder + "/fr5.png" });
await goTo("g/3");
await goTo("g/6");
ok("later they are gone", (await page.locator("#list .arrived").count()) === 0);
await page.setViewportSize({ width: 800, height: 800 });
ok("a narrow page tells it on Protected", await nav("g/2").isVisible());
await page.setViewportSize({ width: 1400, height: 860 });
await goTo("g/2/Bank");
ok(
  "a kind is its own place",
  posts.at(-1).Places.every((one) => one.startsWith("2/Bank@")),
);
await page.setViewportSize({ width: 420, height: 800 });
await goTo("inbox");
await page.screenshot({ path: folder + "/fr3.png" });
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
