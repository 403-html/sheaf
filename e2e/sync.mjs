import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 760 }, locale: "pl-PL" });
page.setDefaultTimeout(6000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok(error.message, false));
const why = "the mail server closed the connection during the login. The app tries again at the next scan";
let bad = true;
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  if (bad) state.accounts[1].lastError = why;
  await route.fulfill({ json: state });
});
await page.route("**/api/scan", async (route) => {
  const state = await (await route.fetch()).json();
  await route.fulfill({ json: { ...state, new: 0, errors: bad ? ["Private: " + why] : [] } });
});
await page.goto(url);
await page.waitForSelector("#status.bad");
await page.waitForTimeout(400);
ok("quiet scan shows no message on the mail", await page.locator("#toast").isHidden());
ok("text", /Nie sprawdzono: Private/.test(await page.textContent("#status.bad")));
await page.hover("#status.bad");
ok("reason in Polish", /Private: serwer poczty przerwał/.test(await page.textContent("#tip")));
await page.screenshot({ path: folder + "/sync.png", clip: { x: 0, y: 0, width: 1300, height: 200 } });
await page.click(".select.who");
await page.getByRole("option", { name: "Work" }).click();
await page.waitForTimeout(200);
ok("other account has no note", (await page.locator("#status.bad").count()) === 0);
await page.click(".select.who");
await page.getByRole("option", { name: "Private" }).click();
await page.click("#status.bad");
await page.locator("#toast", { hasText: "przerwał" }).waitFor();
ok("a click tries again and answers", true);
bad = false;
await page.locator("#toast").getByRole("button", { name: "Spróbuj ponownie" }).click();
await page.waitForFunction(() => !document.querySelector("#status.bad") && !document.querySelector("#scan .spin"));
ok("gone after a good scan", true);
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
