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
  },
  st = () => p.evaluate(async () => (await fetch("api/state")).json());
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.waitForTimeout(400);
let s = await st();
ok("Protected starts empty", !s.rows.some((r) => r.group === 2));
console.log(
  s.rows
    .filter((r) => r.locked)
    .map((r) => `${r.group} ${r.sender} ${r.pattern} ${r.locked} ${r.locks} ${r.lockedBy}`)
    .join("\n"),
);
await go("g/2");
ok("the empty page tells what to do", (await p.locator("#list").innerText()).includes("Change group"));
await p.screenshot({ path: S + "/lk1.png" });
await go("g/3");
ok("locks in the list", (await p.locator("#list .lock").count()) > 0);
await p.locator("#list .lock").first().hover();
await p.waitForTimeout(500);
await p.screenshot({ path: S + "/lk2.png" });
await go("rules/built");
await p.locator('[data-rule="Bank"] button.cut').first().click();
await p.screenshot({ path: S + "/lk3.png" });
await p.locator('[data-rule="Bank"] .auto [role=switch], [data-rule="Bank"] .auto input').first().click();
await p.waitForTimeout(900);
s = await st();
ok(
  "the switch fills the group",
  s.rows.some((r) => r.group === 2 && r.reasons[0] === "Bank"),
);
ok("the menu shows Bank", (await p.locator("#side .kind", { hasText: "Bank" }).count()) === 1);
await go("settings/layout");
await p.click('#list [data-line="folders"]');
await go("g/3");
await p
  .locator("#side details.tree, #side .foldtop, #side summary")
  .first()
  .waitFor()
  .catch(() => {});
let f;
for (const a of s.accounts)
  for (const x of a.folders.filter((f) => f.role === "spam")) {
    if (f) continue;
    await go(`f/${a.id}/${x.name}`);
    await p.waitForTimeout(900);
    if (await p.locator("#list .row.mail").count()) f = x;
  }
ok(
  "the spam folder is in the menu",
  (await p.locator("#side a.nav", { hasText: f.name }).count()) >= 1,
  await p.locator("#side").innerText(),
);
await p.screenshot({ path: S + "/lk4.png" });
await p.locator("#list .row.mail").first().click();
await p.waitForTimeout(900);
ok("a spam mail has the warning", /spam folder|scam|fake|looks like/i.test(await p.locator("#read").innerText()));
ok("no images or links", (await p.locator("#read a.file").count()) === 0);
await p.screenshot({ path: S + "/lk5.png" });
await p.setViewportSize({ width: 420, height: 800 });
await go("g/3");
await p.screenshot({ path: S + "/lk6.png" });
await b.close();
