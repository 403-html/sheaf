// Only a real browser checks the required fields. The fast tests check the rest of the account settings.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const part = page.locator("#read");
const button = (name) => part.getByRole("button", { name, exact: true });
const goToAccounts = () =>
  page.evaluate(() => {
    location.hash = "settings%2Faccounts";
  });
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await goToAccounts();
await page.locator("#boxes .select").waitFor();
await part.locator("form summary").first().click();
await part.locator("[name=smtpHost]").fill("");
await part.locator("form summary").first().click();
ok("the part is closed", !(await part.locator("[name=smtpHost]").isVisible()));
await button("Save").first().click();
ok("a missing server opens its part", await part.locator("[name=smtpHost]").isVisible());

// The real form: the page thinks that this is no demo.
let sent = null;
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  await route.fulfill({ json: { ...state, demo: false } });
});
const servers = {
  username: "me@example.com",
  host: "imap.example.com",
  port: 993,
  security: "tls",
  smtpHost: "smtp.example.com",
  smtpPort: 587,
  smtpSecurity: "starttls",
};
await page.route("**/api/discover*", (route) => route.fulfill({ json: { ...servers, source: "provider" } }));
await page.route("**/api/account/add", (route) => {
  sent = route.request().postDataJSON();
  return route.fulfill({ status: 500, json: { error: "no" } });
});
await page.reload();
await goToAccounts();
await page.locator("#list").getByRole("button", { name: "Add account" }).click();
await page.keyboard.type("me@example.com");
await button("Add account").click();
ok("nothing goes out without a password", sent === null);
await part.locator("[name=password]").fill("test");
await part.locator("[name=name]").fill("Mine");
await page.screenshot({ path: folder + "/acc.png" });
await button("Add account").click();
await page.locator("#toast", { hasText: "no" }).waitFor();
ok(
  "the form sends all fields",
  Object.entries({ ...servers, name: "Mine" }).every(([key, value]) => sent?.[key] === value),
  Object.keys(sent ?? {}).join(),
);
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
