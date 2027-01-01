import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 700 } });
p.setDefaultTimeout(8000);
let bad = 0;
const ok = (n, v) => {
  if (!v) bad++;
  console.log(v ? "ok  " : "FAIL", n);
};
p.on("pageerror", (e) => ok("PAGEERROR " + e.message, false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.getByRole("button", { name: "Not now" }).click();
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  const row = s.rows.find((x) => x.group === 6);
  const [i, j] = s.accounts.map((a) => a.id);
  Object.assign(row, {
    counts: { [i]: 3, [j]: 2 },
    latest: 1798000000,
    last: "NEW ONE",
    parts: {
      [i]: { latest: 1798000000, last: "NEW ONE", examples: [], folder: "", locked: 0 },
      [j]: { latest: 1700000000, last: "OLD ONE", examples: [], folder: "", locked: 0 },
    },
  });
  await r.fulfill({ json: s });
});
await p.reload();
await p.evaluate(() => {
  location.hash = "g%2F6";
});
await p.locator(".row.group", { hasText: "NEW ONE" }).waitFor();
ok("all accounts", true);
for (const [n, t] of [
  ["Private", "OLD ONE"],
  ["Work", "NEW ONE"],
]) {
  await p.locator("#me .who").click();
  await p.getByRole("option", { name: new RegExp("^" + n) }).click();
  await p.waitForTimeout(300);
  const x = await p.locator(".row.group", { hasText: / ONE/ }).innerText();
  ok(n + ": " + x.replace(/\s+/g, " "), x.includes(t) && (n === "Work" || /Nov 23|Nov/.test(x)));
}
await p.unrouteAll({ behavior: "ignoreErrors" });
await b.close();
process.exit(bad ? 1 : 0);
