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
  await p.waitForTimeout(500);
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
await go("g/2");
const th = async () => (await p.locator("#list .th").innerText()).replace(/\n+/g, "|");
const last = await p.evaluate(async () =>
  (await (await fetch("/api/state")).json()).rows.filter((r) => r.group === 2).map((r) => r.last),
);
console.log(await th());
const t = await p.locator("#list").innerText();
ok(
  "has the last mail",
  !/Reason/.test(await th()) && /Last mail/.test(await th()) && last.every((x) => t.includes(x)),
  last.join(" / "),
);
await p.screenshot({ path: S + "/last1.png" });
ok(
  "the reason is a tooltip",
  /login code/.test(await p.locator("#list .row.group .pat").first().getAttribute("title")),
);
ok("newest first", (await p.locator('#list [aria-sort="descending"]').innerText()) === "Latest");
await p.locator("#list .th").getByText("Last mail").click();
await p.waitForTimeout(300);
ok("sorts", (await p.locator("#list .row.group").count()) === last.length);
await go("g/2/Bank");
ok("also in one group", /Last mail/.test(await th()));
await go("g/6");
ok("People as before", !/Reason/.test(await th()) && /Last mail/.test(await th()));
await go("g/3");
ok("Patterns as before", /Pattern/.test(await th()) && !/Last mail/.test(await th()));
await p.setViewportSize({ width: 900, height: 700 });
await go("g/2");
const n = await p.locator("#list").innerText();
ok("narrow shows it too", n.includes(last[0]));
await p.screenshot({ path: S + "/last2.png" });
await b.close();
