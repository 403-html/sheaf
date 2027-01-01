import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 860 } });
page.setDefaultTimeout(15000);
const ok = (oneName, passed) => {
  console.log(passed ? "ok  " : "FAIL", oneName);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await page.evaluate(async () => {
  for (const Name of ["Security", "HR", "Bank"])
    await fetch("api/builtin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Name, auto: true }),
    });
});
await page.reload();
await page.locator("#side .kind").first().waitFor();
await page.waitForTimeout(1500);
console.log(
  (await page.locator("#side .kind").allInnerTexts()).map((oneOne) => oneOne.replace(/\n/g, " ")).join(" | "),
);
const readState = await page.evaluate(async () => (await fetch("api/state")).json());
const kinds = new Set(readState.rows.filter((row) => row.group === 2).flatMap((row) => row.reasons));
ok(
  "all kinds that have mail",
  (await page.locator("#side .kind").filter({ hasNotText: /\D0$/ }).count()) === kinds.size,
);
const one = page.locator("#side .kind a").first();
const name = await one.locator(".name").innerText();
const text = await one.locator(".num").innerText();
await one.click();
await page.waitForTimeout(400);
ok(
  "page of the kind",
  (await page.locator("#list .bar").first().innerText()).includes(name) &&
    (await page.locator("#list .bar").first().innerText()).includes(text),
);
ok(
  "marked in the menu",
  (await one.getAttribute("aria-current")) === "page" &&
    (await page.locator('#side [aria-current="page"]').count()) === 1,
);
await page.screenshot({ path: folder + "/kinds.png" });
await page.reload();
await page
  .locator(".row.group")
  .first()
  .waitFor()
  .catch(() => {});
ok("stays after a reload", (await page.locator(".row.group").count()) > 0);
await page.locator(".row.group").first().click();
await page.locator(".row.mail").first().click();
await page.locator(".facts").waitFor();
ok("mail names the kind", (await page.locator(".facts").innerText()).includes(name));
page.on(
  "response",
  (request) => request.url().includes("api/mails") && console.log(request.status(), request.url().split("/api/")[1]),
);
await page.goBack();
await page.waitForTimeout(400);
console.log("at", await page.evaluate(() => location.hash));
await page.fill("#q", "github");
await page.keyboard.press("Enter");
await page
  .locator(".row.group")
  .nth(1)
  .waitFor()
  .catch(() => {});
console.log((await page.locator("#list").innerText()).slice(0, 300));
ok("search from there", (await page.locator(".row.group").count()) > 1);
await browser.close();
