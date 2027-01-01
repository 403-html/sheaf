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
await post("pref", { Name: "intro", Value: "2" });
const r = await p.evaluate(async () => {
  const s = await (await fetch("/api/state")).json();
  return s.rows.find((r) => r.sender === "powiadomienia@allegro.pl" || (/allegro/.test(r.sender) && r.group === 3));
});
console.log(r.sender, "|", r.pattern, Object.values(r.counts));
const w = r.pattern.split(" ");
const pat = [w[0], "**", ...w.slice(2, -1), "**"].join(" ");
const pv = JSON.parse((await post("pattern/preview", { Sender: r.sender, Pattern: pat, Account: 0 }))[1]);
ok(
  "finds the same mails",
  pv.count === Object.values(r.counts).reduce((a, b) => a + b),
  JSON.stringify(pv).slice(0, 200),
);
const m = await post("pattern/make", { Sender: r.sender, Pattern: pat, Action: "keep", Account: 0 });
ok("rule saved", m[0] === 200, m[1]);
const bad = await post("pattern/make", { Sender: r.sender, Pattern: "a1b ** ** word", Action: "keep", Account: 0 });
console.log("two in a row:", bad.join(" "));
await p.reload();
const row = p.locator("#list .row.group", { hasText: "Allegro" }).first();
await row.waitFor();
console.log("row:", (await row.innerText()).replace(/\n/g, " "));
ok("two text parts", (await row.getByText("text", { exact: true }).count()) === 2);
await p.locator("#me .who, #me button").first().click();
await p.waitForTimeout(300);
const menu = await p.locator("[role=option]").allInnerTexts();
const whole = await p.locator('#side a[href="#inbox"] .num').innerText();
console.log(menu.map((x) => x.replace(/\n/g, " ")).join(" / "), "| Whole inbox", whole);
ok("same number", menu[0].replace(/\D/g, "") === whole.replace(/\D/g, ""));
await p.screenshot({ path: S + "/gap.png" });
await p.getByRole("option", { name: /Private/ }).click();
await p.waitForTimeout(400);
ok(
  "same for one account",
  menu.find((x) => /Private/.test(x)).replace(/\D/g, "") ===
    (await p.locator('#side a[href="#inbox"] .num').innerText()).replace(/\D/g, ""),
);
await b.close();
