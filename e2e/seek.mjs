import { chromium } from "playwright";
const [, , out, url] = process.argv;
const b = await chromium.launch();
const pg = await b.newPage({ viewport: { width: 1300, height: 620 } });
pg.setDefaultTimeout(6000);
pg.on("pageerror", (e) => console.log("PAGEERROR", e.message));
const nav = (s) => pg.locator("#side .nav", { hasText: s }).first().click();
const see = async (w) => {
  await pg.waitForTimeout(400);
  console.log(
    w,
    "|",
    (await pg.locator("#list .bar").innerText()).replace(/\s+/g, " "),
    "| groups",
    await pg.locator(".row.group").count(),
    "mails",
    await pg.locator(".row.mail").count(),
  );
};
await pg.goto(url);
await pg.locator("#toast", { hasText: "new" }).waitFor();
await pg.locator("#hint button").click();
await nav("Patterns");
await pg.locator("#q").fill("github");
await pg.keyboard.press("Enter");
await see("patterns: github");
await pg.screenshot({ path: out + "/seek1.png" });
await pg.keyboard.press("Tab");
await pg.locator('#list [data-value="mails"]').click();
await see("mails");
await pg.screenshot({ path: out + "/seek2.png" });
await pg.locator('#list [data-value="groups"]').click();
await see("groups");
await pg.keyboard.press("j");
await pg.waitForTimeout(150);
console.log("j opens nothing:", await pg.locator("#read").isHidden());
await pg.locator(".row.group").first().click();
await see("open group");
await pg.getByRole("button", { name: "Back" }).click();
await see("back");
await pg.locator("#q").fill("zzzz");
await pg.keyboard.press("Enter");
await see("nothing");
await pg.locator("#q").fill("");
await see("cleared");
await nav("Whole inbox");
await pg.locator("#q").fill("jira");
await pg.keyboard.press("Enter");
await see("inbox: jira");
await pg.locator("#q").fill("");
await nav("Spam");
await pg.locator("#q").fill("prize");
await pg.keyboard.press("Enter");
await see("spam: prize");
await pg.setViewportSize({ width: 390, height: 700 });
await pg.waitForTimeout(200);
console.log("phone overflow", await pg.evaluate(() => document.documentElement.scrollWidth > innerWidth));
await b.close();
