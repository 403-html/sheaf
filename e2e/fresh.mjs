import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(20000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const nav = (h) => p.locator(`#side a.nav[href="#${encodeURIComponent(h)}"] .arrived`);
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.evaluate(async () => {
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
await p.route("**/api/visit", async (r) => {
  const q = r.request().postDataJSON();
  posts.push(q);
  q.Places.forEach((x) => seen.add(x));
  await r.continue();
});
let cut = 0;
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  s.fresh = {};
  s.since = {};
  const put = (row, n) => {
    if (!row) return;
    const id = Object.keys(row.counts)[0];
    const pl = (row.group === 2 ? "2/" + row.reasons[0] : row.group) + "@" + id;
    if (n && !seen.has(pl)) {
      s.fresh[row.key] = { [id]: n };
      s.since[row.key] = { [id]: cut };
    }
  };
  const g = (n) => s.rows.filter((x) => x.group === n);
  put(g(6)[0], 2);
  put(g(6).at(-1), 1);
  put(g(4)[0], 1);
  put(
    g(2).find((x) => x.reasons[0] === "Bank"),
    3,
  );
  await r.fulfill({ json: s });
});
const key = await p.evaluate(
  async () => (await (await fetch("api/state")).json()).rows.filter((x) => x.group === 6)[0].key,
);
const two = await p.evaluate(
  async (k) =>
    (await (await fetch("api/mails?" + new URLSearchParams({ key: k, limit: 50 }))).json()).items.map((x) => x.id),
  key,
);
console.log("ids", two.slice(0, 5));
cut = two[0] - 1;
let run = 0;
while (two[run] > cut) run++;
await p.evaluate(
  async ([k, ids]) => {
    const post = (u, d) =>
      fetch("/api/" + u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(d) });
    await post("read/all", { Account: 0, Key: k });
    await post("flag", { IDs: ids, Seen: true, On: false });
    const last = (await (await fetch("api/state")).json()).rows.filter((x) => x.group === 6).at(-1).key;
    const l = (await (await fetch("api/mails?" + new URLSearchParams({ key: last, limit: 5 }))).json()).items[0].id;
    await post("flag", { IDs: [l], Seen: true, On: false });
  },
  [key, two.slice(0, run)],
);
await go("inbox");
await p.reload();
await p.locator("#side .kind").first().waitFor();
await p.waitForTimeout(1200);
ok("People has 3", (await nav("g/6").innerText()) === "3");
ok("Bank has 3", (await nav("g/2/Bank").innerText()) === "3");
ok("Protected is quiet when open", !(await nav("g/2").isVisible()));
ok("no post before a visit", posts.length === 0);
await p.screenshot({ path: S + "/fr1.png" });
await p.locator("#side .foldrow .ib").click();
await p.waitForTimeout(200);
ok("closed Protected tells it", (await nav("g/2").innerText()) === "3");
await p.locator("#side .foldrow .ib").click();
await go("g/6");
ok("the mark goes away", (await nav("g/6").count()) === 0);
ok("rows keep it", (await p.locator("#list .arrived").count()) === 2, await p.locator("#list .arrived").count());
{
  const r = p.locator("#list .row.group");
  ok(
    "new senders first",
    (await r.nth(0).locator(".arrived").count()) + (await r.nth(1).locator(".arrived").count()) === 2,
  );
  ok(
    "the line is below them",
    (await r.nth(1).locator(".recent").count()) === 1 && (await p.locator(".recent").count()) === 1,
  );
  ok("text", (await p.locator(".recent").innerText()) === "Above are recent mails");
  const h = await r.evaluateAll((x) => x.map((e) => e.getBoundingClientRect().height));
  ok("same height", new Set(h).size === 1, h);
}
ok(
  "one post",
  posts.length === 1 && posts[0].Places.every((x) => x.startsWith("6@")) && posts[0].Newest > 0,
  JSON.stringify(posts),
);
await p.screenshot({ path: S + "/fr2.png" });
await p.locator("#list .row.group").first().click();
await p.locator(".row.mail").first().waitFor();
await p.waitForTimeout(400);
{
  const at = await p.locator(".row.mail").evaluateAll((x) => x.findIndex((e) => e.querySelector(".recent")));
  ok("line in the mails", at === run - 1, `${at} ${run}`);
  await p.screenshot({ path: S + "/fr4.png" });
}
const read = (i) => p.locator(".row.mail").nth(i).click();
const line = () => p.locator(".row.mail").evaluateAll((x) => x.findIndex((e) => e.querySelector(".recent")));
const un = () => p.locator(".row.mail").evaluateAll((x) => x.map((e) => e.className));
console.log("unread", (await un()).slice(0, 3));
for (let i = 0; i < run; i++) {
  await read(i);
  await p.waitForFunction((i) => !document.querySelectorAll(".row.mail")[i].classList.contains("new"), i);
  await p.waitForTimeout(400);
}
ok("no line after all new mails are read", (await line()) === -1, await line());
await p.evaluate((k) => {
  location.hash = encodeURIComponent("g/6");
}, 0);
await p.waitForTimeout(700);
console.log(
  "rows",
  await p.locator("#list .row.group").evaluateAll((x) => x.slice(0, 4).map((e) => e.innerText.replace(/\n+/g, " "))),
  await p.evaluate(async () =>
    (await (await fetch("api/state")).json()).rows.filter((x) => x.group === 6).map((r) => [r.name, r.unread]),
  ),
);
await p
  .waitForFunction(() => document.querySelectorAll("#list .arrived").length === 1, null, { timeout: 6000 })
  .catch(() => {});
ok(
  "the row loses its mark",
  (await p.locator("#list .arrived").count()) === 1,
  await p.locator("#list .arrived").count(),
);
ok(
  "the line moves up",
  (await p.locator("#list .row.group").nth(0).locator(".recent").count()) === 1 &&
    (await p.locator(".recent").count()) === 1,
);
await p.screenshot({ path: S + "/fr5.png" });
await go("g/3");
await go("g/6");
ok("later they are gone", (await p.locator("#list .arrived").count()) === 0);
await p.setViewportSize({ width: 800, height: 800 });
ok("a narrow page tells it on Protected", await nav("g/2").isVisible());
await p.setViewportSize({ width: 1400, height: 860 });
await go("g/2/Bank");
ok(
  "a kind is its own place",
  posts.at(-1).Places.every((x) => x.startsWith("2/Bank@")),
);
await p.setViewportSize({ width: 420, height: 800 });
await go("inbox");
await p.screenshot({ path: S + "/fr3.png" });
await p.unrouteAll({ behavior: "ignoreErrors" });
await b.close();
