// A search from the keyboard: typing, a choice, the list, and results from the text of the mails.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 800 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const found = page.locator("#found");
const mails = page.locator(".row.mail");
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.keyboard.press("/");
await page.keyboard.type("GITHUB");
await found.locator("mark").first().waitFor();
ok("big letters do not matter", /Groups/.test(await found.innerText()));
await page.screenshot({ path: folder + "/find.png" });
await found.locator(".opt").first().click();
await mails.first().waitFor();
ok("a click opens the group", /key%2F/.test(page.url()), page.url());
await page.evaluate(() => {
  location.hash = "inbox";
});
await page.keyboard.press("/");
await page.keyboard.type("gthub");
await found.locator("mark").first().waitFor();
await page.keyboard.press("Enter");
await page.locator("#list", { hasText: "These are similar" }).waitFor();
ok("a typing mistake finds similar mail", (await mails.count()) > 0);

// The mail server finds more in the text, but later.
await page.route("**/api/inside?**", async (route) => {
  const all = await (await page.request.get(new URL("api/mails?limit=300", page.url()).href)).json();
  const items = all.items.slice(-2).map((mail) => ({ ...mail, hit: "text" }));
  await new Promise((resolve) => setTimeout(resolve, 700));
  await route.fulfill({ json: { total: 2, items } });
});
await page.locator("#q").fill("anna");
await page.keyboard.press("Enter");
await page.locator("#list .looking").waitFor();
await page.locator("#list .looking").waitFor({ state: "detached" });
ok(
  "the last result is from the text",
  /in the text/.test(await mails.last().innerText()),
  await mails.last().innerText(),
);

await page.setViewportSize({ width: 390, height: 700 });
await page.locator("#q").fill("git");
await found.locator(".opt").first().waitFor();
ok("no overflow when narrow", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
