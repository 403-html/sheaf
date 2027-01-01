// The window gets the number of new mails while the user looks at another window.
import { chromium } from "playwright";
const [, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage();
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
let more = 0;
const focus = true;
const told = [];
page.on("request", (request) => {
  if (request.url().endsWith("/window/news")) told.push(request.postDataJSON().N);
});
await page.addInitScript(() => {
  window.looking = true;
  document.hasFocus = () => window.looking;
});
await page.route("**/api/state", async (route) => {
  const res = await route.fetch();
  const text = await res.json();
  const put = (group, name) => {
    const row = text.rows.find((one) => one.group === group);
    text.fresh[row.key] = { 1: name };
  };
  text.fresh = {};
  if (more) {
    put(3, more);
    put(7, 50);
    put(1, 9);
  }
  await route.fulfill({ json: text });
});
const again = () =>
  page
    .evaluate(() =>
      fetch("/api/pref", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: '{"Name":"details","Value":"1"}',
      }),
    )
    .then(() => page.locator("#status").click())
    .then(() => page.waitForTimeout(2500));
await page.goto(url + "&window");
await page.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await page.waitForTimeout(500);
await page.locator("#hint button").first().click();
await page.evaluate(() => {
  location.hash = "inbox";
});
more = 2;
await again();
ok("nothing while the user looks", !told.length, told.join());
await page.evaluate(() => {
  window.looking = false;
});
more = 5;
await again();
ok("counts new mail, without spam and suspicious", told.join() === "3", told.join());
more = 6;
await again();
ok("adds up", told.join() === "3,4", told.join());
await page.evaluate(() => {
  window.looking = true;
  dispatchEvent(new Event("focus"));
});
await page.waitForTimeout(300);
ok("a look clears it", told.join() === "3,4,0", told.join());
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
