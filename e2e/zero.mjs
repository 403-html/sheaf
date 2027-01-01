import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const post = (u, d) =>
  p.evaluate(
    async ([u, d]) => {
      await fetch("/api/" + u, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(d),
      });
    },
    [u, d],
  );
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await post("pref", { Name: "intro", Value: "2" });
await post("builtin", { Name: "School", off: true });
await post("builtin", { Name: "Bank", auto: true });
await p.reload();
await p.locator("#list .row").first().waitFor();
const all = async () => (await p.locator("#side .kind").allInnerTexts()).map((x) => x.replace(/\s+/g, " ").trim());
await p.evaluate(() => {
  location.hash = "g%2F2";
});
await p.waitForTimeout(500);
let k = await all();
if (!k.length) {
  await p.locator("#side .fold-btn, #side [aria-expanded]").first().click();
  await p.waitForTimeout(400);
  k = await all();
}
ok(
  "all groups that are on, with 0",
  ["Security 0", "Work 0", "Bank 14", "Health 0", "Government 0"].every((x) => k.includes(x)),
  k.join("|"),
);
ok("a group that is off is not there", !k.some((x) => /School/.test(x)), k.join("|"));
await p.locator("#list .row", { hasText: "mBank" }).locator(".acts button").last().click();
await p.locator("#side .kind", { hasText: /Bank\s*0/ }).waitFor({ timeout: 15000 });
ok("Bank stays with 0 after Archive", true);
await p.screenshot({ path: S + "/zero.png", clip: { x: 0, y: 0, width: 700, height: 640 } });
await b.close();
