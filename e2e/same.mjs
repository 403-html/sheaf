import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(12000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const box = page.locator("dialog.box");
const btn = (name) => box.getByRole("button", { name: name, exact: true });
const start = () => page.getByRole("button", { name: "Set up", exact: true }).click();
const post = (address, data) =>
  page.evaluate(
    ([oneAddress, value]) =>
      fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      }).then((row) => row.text()),
    [address, data],
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
for (const Name of ["Security", "HR", "Bank"]) await post("builtin", { Name, auto: true });
await post("pref", { Name: "intro", Value: "2" });
await page.reload();
await page.locator("#side .nav").first().waitFor();
await page.waitForTimeout(800);
await page.evaluate(() => {
  location.hash = "settings%2Faccounts";
});
await page.getByRole("button", { name: "Set up", exact: true }).waitFor();
await page.screenshot({ path: folder + "/o/same0.png" });
ok("the switch waits for Set up", await page.getByLabel("Keep these folders up to date").isDisabled());
ok("no groups from folders", !/Make groups from old/.test(await page.locator("body").innerText()));
await start();
await box.locator(".alarm").waitFor();
let text = await box.innerText();
const all = await page.evaluate(() =>
  [...document.querySelectorAll("dialog.box .shelf .cut")].map((node) => node.textContent),
);
ok(
  "each account offers each protected group",
  all.length === 6 &&
    ["Security", "Work", "Bank", "Health", "Government", "School"].every(
      (name) => all.filter((one) => one === name).length === 1,
    ),
  all.join(),
);
console.log(text.slice(-420).replace(/\n+/g, " | "));
ok("both accounts", /Work/.test(text) && /Private/.test(text));
ok("nothing without the check mark", await btn("Do it").isDisabled());
await page.screenshot({ path: folder + "/o/same2.png" });
await box.locator(".sure input").last().check();
await btn("Do it").click();
await box.locator(".busybox .alarm").waitFor();
text = await box.innerText();
ok("done", /Mails moved: [1-9]/.test(text) && !/start it again/.test(text), text);
await btn("OK").click();
await page.waitForTimeout(1000);
await start();
await box.waitFor();
text = await box.innerText();
await page.screenshot({ path: folder + "/o/same3.png" });
console.log(text.replace(/\n+/g, " | "));
const left = /Sheaf tries to delete/.test(text);
ok("second time: no mail to move", left ? /move: 0/.test(text) : /already in place/.test(text), text);
ok("says that it is done", /already in place/.test(text), text);
await btn("OK").click();
const readState = await page.evaluate(() => fetch("/api/state").then((row) => row.json()));
const done = readState.accounts.map((account) => account.folders.map((one) => one.name));
ok(
  "all accounts have all groups",
  ["Security", "Work", "Bank", "Health"].every((name) => done.every((one) => one.includes(name))),
  JSON.stringify(done),
);
await page.route("**/api/state*", async (route) => {
  const one = await route.fetch();
  const answer = await one.json();
  if (answer.prefs) answer.prefs["kept:2"] = "Kein Spam";
  await route.fulfill({ response: one, json: answer });
});
await page.reload();
await page.getByRole("button", { name: "Set up", exact: true }).waitFor();
ok("now the switch works", await page.getByLabel("Keep these folders up to date").isEnabled());
const toggle = page.getByLabel("Keep these folders up to date");
await toggle.click();
await page.waitForTimeout(300);
ok("switch on", (await toggle.getAttribute("aria-checked")) === "true");
await toggle.evaluate((node) => node.scrollIntoView({ block: "center" }));
await page.screenshot({ path: folder + "/o/same5.png" });
await page.locator("button.account", { hasText: "Private" }).click();
await page.locator("#boxes details summary").click();
await page.waitForTimeout(300);
ok("no such option in one account", !/Turn groups into folders/.test(await page.locator("#read").innerText()));
text = await page.locator("#boxes").innerText();
await page.locator("#boxes").screenshot({ path: folder + "/o/same4.png" });
ok(
  "the kept folder is there with a note",
  /Kept by your provider, Sheaf ignores them: [^\n]*Kein Spam/.test(text),
  text,
);
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
