// The window gets the number of new mails while the user looks at another window.
import { chromium } from "playwright";
const [, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage();
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
let more = 0;
const focus = true;
const told = [];
p.on("request", (r) => {
  if (r.url().endsWith("/window/news")) told.push(r.postDataJSON().N);
});
await p.addInitScript(() => {
  window.looking = true;
  document.hasFocus = () => window.looking;
});
await p.route("**/api/state", async (r) => {
  const res = await r.fetch();
  const s = await res.json();
  const put = (g, n) => {
    const row = s.rows.find((x) => x.group === g);
    s.fresh[row.key] = { 1: n };
  };
  s.fresh = {};
  if (more) {
    put(3, more);
    put(7, 50);
    put(1, 9);
  }
  await r.fulfill({ json: s });
});
const again = () =>
  p
    .evaluate(() =>
      fetch("/api/pref", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: '{"Name":"details","Value":"1"}',
      }),
    )
    .then(() => p.locator("#status").click())
    .then(() => p.waitForTimeout(2500));
await p.goto(url + "&window");
await p.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await p.waitForTimeout(500);
await p.locator("#hint button").first().click();
await p.evaluate(() => {
  location.hash = "inbox";
});
more = 2;
await again();
ok("nothing while the user looks", !told.length, told.join());
await p.evaluate(() => {
  window.looking = false;
});
more = 5;
await again();
ok("counts new mail, without spam and suspicious", told.join() === "3", told.join());
more = 6;
await again();
ok("adds up", told.join() === "3,4", told.join());
await p.evaluate(() => {
  window.looking = true;
  dispatchEvent(new Event("focus"));
});
await p.waitForTimeout(300);
ok("a look clears it", told.join() === "3,4,0", told.join());
await p.unrouteAll({ behavior: "ignoreErrors" });
await b.close();
