import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(12000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
let posts = 0;
page.on("request", (request) => {
  if (request.method() === "POST" && request.url().endsWith("api/shelve")) posts++;
});
const box = page.locator("dialog.box");
const btn = (name) => box.getByRole("button", { name: name, exact: true });
const open = async () => {
  await page.evaluate(() => {
    location.hash = "settings%2Faccounts";
  });
  await page.getByRole("button", { name: "Set up", exact: true }).click();
  await box.waitFor();
};
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
console.log(JSON.stringify(await page.evaluate(() => fetch("/api/shelve").then((row) => row.json()))));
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
await page.waitForTimeout(1000);
console.log(await page.evaluate(() => fetch("/api/shelve").then((row) => row.text())));
await open();
console.log((await box.innerText()).replace(/\n+/g, " | "));
await page.screenshot({ path: folder + "/sh1.png" });
ok("Cancel has the focus", await btn("Cancel").evaluate((node) => node === document.activeElement));
await page.keyboard.press("Enter");
await page.waitForTimeout(300);
ok("Enter only cancels", posts === 0 && !(await box.count()));
await open();
ok("off without the check mark", await btn("Do it").isDisabled());
await box.locator(".sure input").last().check();
ok("on with it", await btn("Do it").isEnabled());
const part = box.locator(".shelf .field").first();
await part.fill("");
ok("no name, no start", await btn("Do it").isDisabled());
await part.fill("My folder");
await btn("Do it").click();
await box.locator(".busybox .alarm").waitFor();
const text = await box.innerText();
console.log(text.replace(/\n+/g, " | "));
ok("done", /Done\. Mails moved: [1-9]/.test(text) && !/start it again/.test(text));
await page.screenshot({ path: folder + "/sh2.png" });
await btn("OK").click();
ok("one start", posts === 1);
await page.waitForTimeout(800);
ok(
  "the new folder is in the app",
  (await page.evaluate(() => fetch("/api/state").then((row) => row.text()))).includes("My folder"),
);
await page.screenshot({ path: folder + "/sh3.png" });
await page.setViewportSize({ width: 420, height: 800 });
await page.screenshot({ path: folder + "/sh4.png" });
await page.getByRole("button", { name: "Not now" }).click();
await page.locator("#read .bar button").last().click();
await page.getByRole("button", { name: "Set up", exact: true }).click();
await box.waitFor();
await page.screenshot({ path: folder + "/sh4.png" });
ok("no side scroll", await box.evaluate((node) => node.scrollWidth <= node.clientWidth));
await browser.close();
