import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 900 } });
p.setDefaultTimeout(12000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const box = p.locator("dialog.box"),
  btn = (n) => box.getByRole("button", { name: n, exact: true }),
  start = () => p.getByRole("button", { name: "Set up", exact: true }).click(),
  post = (u, d) =>
    p.evaluate(
      ([u, d]) =>
        fetch("/api/" + u, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(d),
        }).then((r) => r.text()),
      [u, d],
    );
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
for (const Name of ["Security", "HR", "Bank"]) await post("builtin", { Name, auto: true });
await post("pref", { Name: "intro", Value: "2" });
await p.reload();
await p.locator("#side .nav").first().waitFor();
await p.waitForTimeout(800);
await p.evaluate(() => {
  location.hash = "settings%2Faccounts";
});
await p.getByRole("button", { name: "Set up", exact: true }).waitFor();
await p.screenshot({ path: S + "/o/same0.png" });
ok("the switch waits for Set up", await p.getByLabel("Keep these folders up to date").isDisabled());
ok("no groups from folders", !/Make groups from old/.test(await p.locator("body").innerText()));
await start();
await box.locator(".alarm").waitFor();
let t = await box.innerText();
const all = await p.evaluate(() => [...document.querySelectorAll("dialog.box .shelf .cut")].map((e) => e.textContent));
ok(
  "each account offers each protected group",
  all.length === 6 &&
    ["Security", "Work", "Bank", "Health", "Government", "School"].every(
      (n) => all.filter((x) => x === n).length === 1,
    ),
  all.join(),
);
console.log(t.slice(-420).replace(/\n+/g, " | "));
ok("both accounts", /Work/.test(t) && /Private/.test(t));
ok("nothing without the check mark", await btn("Do it").isDisabled());
await p.screenshot({ path: S + "/o/same2.png" });
await box.locator(".sure input").last().check();
await btn("Do it").click();
await box.locator(".busybox .alarm").waitFor();
t = await box.innerText();
ok("done", /Mails moved: [1-9]/.test(t) && !/start it again/.test(t), t);
await btn("OK").click();
await p.waitForTimeout(1000);
await start();
await box.waitFor();
t = await box.innerText();
await p.screenshot({ path: S + "/o/same3.png" });
console.log(t.replace(/\n+/g, " | "));
const left = /Sheaf tries to delete/.test(t);
ok("second time: no mail to move", left ? /move: 0/.test(t) : /already in place/.test(t), t);
ok("says that it is done", /already in place/.test(t), t);
await btn("OK").click();
const st = await p.evaluate(() => fetch("/api/state").then((r) => r.json()));
const f = st.accounts.map((a) => a.folders.map((x) => x.name));
ok(
  "all accounts have all groups",
  ["Security", "Work", "Bank", "Health"].every((n) => f.every((x) => x.includes(n))),
  JSON.stringify(f),
);
await p.route("**/api/state*", async (r) => {
  const x = await r.fetch(),
    j = await x.json();
  if (j.prefs) j.prefs["kept:2"] = "Kein Spam";
  await r.fulfill({ response: x, json: j });
});
await p.reload();
await p.getByRole("button", { name: "Set up", exact: true }).waitFor();
ok("now the switch works", await p.getByLabel("Keep these folders up to date").isEnabled());
const sw = p.getByLabel("Keep these folders up to date");
await sw.click();
await p.waitForTimeout(300);
ok("switch on", (await sw.getAttribute("aria-checked")) === "true");
await sw.evaluate((e) => e.scrollIntoView({ block: "center" }));
await p.screenshot({ path: S + "/o/same5.png" });
await p.locator("button.account", { hasText: "Private" }).click();
await p.locator("#boxes details summary").click();
await p.waitForTimeout(300);
ok("no such option in one account", !/Turn groups into folders/.test(await p.locator("#read").innerText()));
t = await p.locator("#boxes").innerText();
await p.locator("#boxes").screenshot({ path: S + "/o/same4.png" });
ok("the kept folder is there with a note", /Kept by your provider, Sheaf ignores them: [^\n]*Kein Spam/.test(t), t);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
