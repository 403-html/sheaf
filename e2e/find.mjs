import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 800 } });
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
const q = p.locator("#q");
const f = p.locator("#found");
const txt = async () => (await f.innerText()).replace(/\s+/g, " ");
const type = async (t) => {
  await q.fill(t);
  await p.waitForTimeout(450);
};
await type("GITHUB");
ok("case: " + (await txt()).slice(0, 160), /Groups/.test(await txt()) && (await f.locator("mark").count()) > 0);
await p.screenshot({ path: S + "/find1.png" });
await type("gthub");
ok("typo: " + (await txt()).slice(0, 120), /Similar/.test(await txt()) && (await f.locator("mark").count()) > 0);
await p.screenshot({ path: S + "/find2.png" });
await type("prot");
ok("go to a page", /Go to Protected/.test(await txt()));
await p.keyboard.press("ArrowDown");
await p.keyboard.press("Enter");
await p.waitForTimeout(300);
ok("opens it", /g%2F2/.test(p.url()) && (await q.inputValue()) === "");
await p.evaluate(() => {
  location.hash = "inbox";
});
await p.waitForTimeout(200);
await q.fill("gthub");
await p.keyboard.press("Enter");
await p.waitForTimeout(700);
ok(
  "note",
  /These are similar/.test(await p.locator("#list").innerText()) && (await p.locator(".row.mail").count()) > 0,
);
await p.screenshot({ path: S + "/find3.png" });
await q.fill("");
await p.waitForTimeout(300);
ok("last searches: " + (await txt()), /Last searches/.test(await txt()) && /gthub/.test(await txt()));
await p.screenshot({ path: S + "/find4.png" });
{
  const n = await f.locator(".opt").count();
  await f.getByRole("button", { name: 'Remove "gthub"' }).click();
  await p.waitForTimeout(200);
  ok(
    "x removes one search, box stays: " + n,
    ((await f.isHidden()) || !/gthub/.test(await txt())) &&
      (await q.inputValue()) === "" &&
      (n === 1 ? await f.isHidden() : (await f.locator(".opt").count()) === n - 1),
  );
}
const subj = await p.evaluate(async () => (await (await fetch("api/inside?q=hello")).json()).total);
console.log("text hits for hello", subj);
for (const w of ["hello", "content", "text", "please", "demo"])
  console.log(
    w,
    await p.evaluate(async (w) => {
      const r = await (await fetch("api/inside?q=" + w)).json();
      return [r.total, r.items[0]?.hit, r.errors];
    }, w),
  );
// late text results
await p.route("**/api/inside?**", async (r) => {
  const m = await (await p.request.get(new URL("api/mails?limit=300", p.url()).href)).json();
  await new Promise((f) => setTimeout(f, 700));
  await r.fulfill({ json: { total: 2, items: m.items.slice(-2).map((x, i) => ({ ...x, hit: i ? "head" : "text" })) } });
});
await q.fill("anna");
await p.keyboard.press("Enter");
await p.waitForTimeout(350);
const n = await p.locator(".row.mail").count();
ok("looking", /Searching the text/.test(await p.locator("#list .bar").innerText()));
await p.waitForTimeout(900);
ok(
  "text hits come last",
  (await p.locator(".row.mail").count()) === n + 2 &&
    /in the headers/.test(await p.locator(".row.mail").last().innerText()),
);
await p.screenshot({ path: S + "/find5.png" });
await p.locator(".row.mail").last().hover();
await p.locator(".row.mail").last().getByRole("button", { name: "Archive" }).click();
await p.waitForTimeout(200);
ok("archive a text hit", (await p.locator(".row.mail").count()) === n + 1);
// status
await p.route("**/api/progress", (r) => r.fulfill({ json: "Work: archiving 120 of 300 mails" }));
await p.route("**/api/batch", async (r) => {
  await new Promise((f) => setTimeout(f, 1500));
  await r.continue();
});
await p.locator("#status.on", { hasText: "archiving 120 of 300" }).waitFor();
ok("status", await p.locator("#toast").isHidden());
await p.screenshot({ path: S + "/find6.png" });
await p.locator("#toast", { hasText: "archived" }).waitFor();
await p.locator("#toast").getByRole("button", { name: "Close" }).click();
await p.locator("#status:not(.on)").waitFor();
ok("idle: " + (await p.locator("#status").innerText()), /Checked/.test(await p.locator("#status").innerText()));
ok("stays away", (await p.locator(".row.mail").count()) === n + 1);
await p.setViewportSize({ width: 390, height: 700 });
await q.click();
await type("git");
ok("no phone overflow", await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await p.screenshot({ path: S + "/find7.png" });
await p.keyboard.press("Escape");
await p.setViewportSize({ width: 1300, height: 800 });
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "lang", Value: "pl" }),
  }),
);
await p.reload();
await p.locator("#side .nav").first().waitFor();
await p.waitForTimeout(500);
ok(
  "tools fit in Polish",
  await p.evaluate(() => [...document.querySelectorAll("#foot span")].every((s) => s.scrollWidth <= s.clientWidth)),
);
await p.locator("#foot a").last().click();
await p.waitForTimeout(300);
await p.screenshot({ path: S + "/find8.png" });
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
process.exit(bad ? 1 : 0);
