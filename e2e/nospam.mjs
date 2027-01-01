import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 760 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(600);
};
const spam = (line) => line.locator('[aria-label*="pam"]').count();
const menu = async () => {
  const oneText = await page.locator("#menu").innerText();
  await page.keyboard.press("Escape");
  return oneText;
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.evaluate(async () => {
  const post = (address, data) =>
    fetch("/api/" + address, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
  for (const name of ["Security", "HR", "Bank"]) await post("builtin", { Name: name, auto: true });
  await post("pref", { Name: "intro", Value: "2" });
});
await page.reload();
await page.locator("#list .row").first().waitFor();
await goTo("g/3");
ok("Patterns keeps it", (await spam(page.locator("#list .row").first())) > 0);
await goTo("g/6");
ok("People keeps it", (await spam(page.locator("#list .row").first())) > 0);
await goTo("g/2");
const row = page.locator("#list .row", { hasText: "mBank" });
ok("no button in the list", (await spam(page.locator("#list"))) === 0);
await row.click({ button: "right" });
let text = await menu();
ok("not in the row menu", /archive/i.test(text) && !/spam/i.test(text), text);
await row.getByRole("button", { name: /group/i }).click();
text = await menu();
ok("not in change group", /Patterns/.test(text) && !/spam/i.test(text), text);
await row.click();
await page.waitForTimeout(700);
ok("not in the open group", (await spam(page.locator("#list"))) === 0);
const part = page.locator("#list .row.mail").first();
await part.click({ button: "right" });
text = await menu();
ok("not in the mail menu", /archive/i.test(text) && !/spam/i.test(text), text);
await part.click();
await page.waitForTimeout(700);
ok(
  "not in the open mail",
  (await page.locator("#read .tools button").count()) > 3 && (await spam(page.locator("#read .tools"))) === 0,
);
const total = await page.locator("#list .row.mail").count();
await page.keyboard.press("!");
await page.waitForTimeout(500);
ok("the key does nothing", (await page.locator("#list .row.mail").count()) === total);
await browser.close();
