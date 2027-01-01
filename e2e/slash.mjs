import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 900 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
const post = (u, d) =>
  p.evaluate(
    async ([u, d]) => {
      const r = await fetch("/api/" + u, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(d),
      });
      return [r.status, await r.text()];
    },
    [u, d],
  );
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
for (const n of ["Security", "HR", "Bank"]) await post("builtin", { Name: n, auto: true });
await post("pref", { Name: "intro", Value: "2" });
await p.reload();
await p.locator("#side a.nav").first().waitFor();
await p.evaluate(() => {
  location.hash = encodeURIComponent("rules/built");
});
await p
  .getByRole("button", { name: /new group|add/i })
  .first()
  .click();
const d = p.locator("dialog.box");
const n = d.locator("#group-name");
const w = d.locator(".slash");
ok("no warning at the start", await w.isHidden());
await n.pressSequentially("Work");
ok("still none", await w.isHidden());
await n.pressSequentially("/Taxes");
ok("warns while you type", /subfolder/.test(await w.innerText()));
await p.screenshot({ path: S + "/sl1.png" });
await n.fill("Work Taxes");
ok("goes away", await w.isHidden());
await n.fill("Work/Taxes");
await d.locator("button.btn, .textbtn").last().click();
await p.waitForTimeout(700);
ok("the group is still made", !(await d.count()), await d.innerText().catch(() => ""));
const id = await p.evaluate(async () => (await (await fetch("/api/state")).json()).accounts[1].id);
await p.evaluate((i) => {
  location.hash = encodeURIComponent("settings/accounts");
}, id);
await p.waitForTimeout(400);
await p.getByRole("button", { name: "Set up", exact: true }).click();
await d.waitFor();
await p.waitForTimeout(300);
const f = d.locator("input.field");
const go = d.locator(".textbtn").first();
const s = d.locator("label.sure input").last();
await s.check();
ok("a group with / waits", await go.isDisabled());
await d.getByLabel("Folder for Work/Taxes").fill("Taxes");
ok("button works", await go.isEnabled());
await f.first().fill("Bank/2026");
ok("warns and waits", /already have/.test(await w.innerText()) && (await go.isDisabled()), await w.innerText());
await p.screenshot({ path: S + "/sl2.png" });
await f.first().fill("Money");
ok("a name without / is fine", (await w.isHidden()) && (await go.isEnabled()));
await b.close();
