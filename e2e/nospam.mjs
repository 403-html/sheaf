import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 760 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(600);
  },
  spam = (l) => l.locator('[aria-label*="pam"]').count(),
  menu = async () => {
    const t = await p.locator("#menu").innerText();
    await p.keyboard.press("Escape");
    return t;
  };
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.evaluate(async () => {
  const post = (u, d) =>
    fetch("/api/" + u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(d) });
  for (const n of ["Security", "HR", "Bank"]) await post("builtin", { Name: n, auto: true });
  await post("pref", { Name: "intro", Value: "2" });
});
await p.reload();
await p.locator("#list .row").first().waitFor();
await go("g/3");
ok("Patterns keeps it", (await spam(p.locator("#list .row").first())) > 0);
await go("g/6");
ok("People keeps it", (await spam(p.locator("#list .row").first())) > 0);
await go("g/2");
const row = p.locator("#list .row", { hasText: "mBank" });
ok("no button in the list", (await spam(p.locator("#list"))) === 0);
await row.click({ button: "right" });
let t = await menu();
ok("not in the row menu", /archive/i.test(t) && !/spam/i.test(t), t);
await row.getByRole("button", { name: /group/i }).click();
t = await menu();
ok("not in change group", /Patterns/.test(t) && !/spam/i.test(t), t);
await row.click();
await p.waitForTimeout(700);
ok("not in the open group", (await spam(p.locator("#list"))) === 0);
const m = p.locator("#list .row.mail").first();
await m.click({ button: "right" });
t = await menu();
ok("not in the mail menu", /archive/i.test(t) && !/spam/i.test(t), t);
await m.click();
await p.waitForTimeout(700);
ok(
  "not in the open mail",
  (await p.locator("#read .tools button").count()) > 3 && (await spam(p.locator("#read .tools"))) === 0,
);
const n = await p.locator("#list .row.mail").count();
await p.keyboard.press("!");
await p.waitForTimeout(500);
ok("the key does nothing", (await p.locator("#list .row.mail").count()) === n);
await b.close();
