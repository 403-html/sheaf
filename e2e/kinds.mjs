import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 860 } });
p.setDefaultTimeout(15000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.evaluate(async () => {
  for (const Name of ["Security", "HR", "Bank"])
    await fetch("api/builtin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Name, auto: true }),
    });
});
await p.reload();
await p.locator("#side .kind").first().waitFor();
await p.waitForTimeout(1500);
console.log((await p.locator("#side .kind").allInnerTexts()).map((x) => x.replace(/\n/g, " ")).join(" | "));
const s = await p.evaluate(async () => (await fetch("api/state")).json());
const kinds = new Set(s.rows.filter((r) => r.group === 2).flatMap((r) => r.reasons));
ok("all kinds that have mail", (await p.locator("#side .kind").filter({ hasNotText: /\D0$/ }).count()) === kinds.size);
const one = p.locator("#side .kind a").first();
const name = await one.locator(".name").innerText();
const n = await one.locator(".num").innerText();
await one.click();
await p.waitForTimeout(400);
ok(
  "page of the kind",
  (await p.locator("#list .bar").first().innerText()).includes(name) &&
    (await p.locator("#list .bar").first().innerText()).includes(n),
);
ok(
  "marked in the menu",
  (await one.getAttribute("aria-current")) === "page" && (await p.locator('#side [aria-current="page"]').count()) === 1,
);
await p.screenshot({ path: S + "/kinds.png" });
await p.reload();
await p
  .locator(".row.group")
  .first()
  .waitFor()
  .catch(() => {});
ok("stays after a reload", (await p.locator(".row.group").count()) > 0);
await p.locator(".row.group").first().click();
await p.locator(".row.mail").first().click();
await p.locator(".facts").waitFor();
ok("mail names the kind", (await p.locator(".facts").innerText()).includes(name));
p.on("response", (r) => r.url().includes("api/mails") && console.log(r.status(), r.url().split("/api/")[1]));
await p.goBack();
await p.waitForTimeout(400);
console.log("at", await p.evaluate(() => location.hash));
await p.fill("#q", "github");
await p.keyboard.press("Enter");
await p
  .locator(".row.group")
  .nth(1)
  .waitFor()
  .catch(() => {});
console.log((await p.locator("#list").innerText()).slice(0, 300));
ok("search from there", (await p.locator(".row.group").count()) > 1);
await b.close();
