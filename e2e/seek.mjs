import { chromium } from "playwright";
const [, , out, url] = process.argv;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 620 } });
page.setDefaultTimeout(6000);
page.on("pageerror", (error) => console.log("PAGEERROR", error.message));
const nav = (text) => page.locator("#side .nav", { hasText: text }).first().click();
const see = async (word) => {
  await page.waitForTimeout(400);
  console.log(
    word,
    "|",
    (await page.locator("#list .bar").innerText()).replace(/\s+/g, " "),
    "| groups",
    await page.locator(".row.group").count(),
    "mails",
    await page.locator(".row.mail").count(),
  );
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await nav("Patterns");
await page.locator("#q").fill("github");
await page.keyboard.press("Enter");
await see("patterns: github");
await page.screenshot({ path: out + "/seek1.png" });
await page.keyboard.press("Tab");
await page.locator('#list [data-value="mails"]').click();
await see("mails");
await page.screenshot({ path: out + "/seek2.png" });
await page.locator('#list [data-value="groups"]').click();
await see("groups");
await page.keyboard.press("j");
await page.waitForTimeout(150);
console.log("j opens nothing:", await page.locator("#read").isHidden());
await page.locator(".row.group").first().click();
await see("open group");
await page.getByRole("button", { name: "Back" }).click();
await see("back");
await page.locator("#q").fill("zzzz");
await page.keyboard.press("Enter");
await see("nothing");
await page.locator("#q").fill("");
await see("cleared");
await nav("Whole inbox");
await page.locator("#q").fill("jira");
await page.keyboard.press("Enter");
await see("inbox: jira");
await page.locator("#q").fill("");
await nav("Spam");
await page.locator("#q").fill("prize");
await page.keyboard.press("Enter");
await see("spam: prize");
await page.setViewportSize({ width: 390, height: 700 });
await page.waitForTimeout(200);
console.log("phone overflow", await page.evaluate(() => document.documentElement.scrollWidth > innerWidth));
await browser.close();
