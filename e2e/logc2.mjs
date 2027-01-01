import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
const goTo = (hash) =>
  page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
await goTo("log");
await page.waitForTimeout(300);
ok("no bin in an empty log", !(await page.getByRole("button", { name: "Clean the log" }).count()));
await goTo("inbox");
await page.locator("#list .row.mail").first().waitFor();
ok(
  "box in the table header only",
  (await page.locator("#list .th .tick").count()) === 1 && !(await page.locator("#list > .bar .tick").count()),
);
const oneBox = async (text) => (await page.locator(text).first().boundingBox()).x;
ok("above the row boxes", Math.abs((await oneBox("#list .th .tick")) - (await oneBox("#list .row .tick"))) < 1);
await page.screenshot({ path: folder + "/lg0.png" });
await page.locator("#list .row .tick").first().click();
ok("half state", await page.locator("#list .th .tick").evaluate((node) => node.indeterminate));
await page.locator("#list > .bar").getByRole("button", { name: "Archive", exact: true }).click();
await page.waitForTimeout(300);
await page.locator("#list .th .tick").click();
if (!(await page.locator("#list .th .tick").isChecked())) await page.locator("#list .th .tick").click();
ok("selects all", /selected/.test(await page.locator("#list > .bar h1").innerText()));
await page.screenshot({ path: folder + "/lg1.png" });
await page.locator("#list .th .tick").click();
await page.waitForTimeout(9000);
await goTo("log");
const bin = page.locator("#list").getByRole("button", { name: "Clean the log" });
await bin.waitFor();
{
  const text = await page.locator("#list > .bar").innerText();
  ok("shows the size", /[1-9]\d* KB/.test(text), text);
}
const box = page.locator("dialog.box");
const act = box.getByRole("button", { name: "Clean", exact: true });
await bin.click();
await page.waitForTimeout(400);
ok("nothing is old", await act.isDisabled());
await box.getByRole("button", { name: "Everything" }).click();
await page.waitForTimeout(400);
console.log((await box.innerText()).replace(/\n+/g, " | "));
ok("can clean", await act.isEnabled());
await page.screenshot({ path: folder + "/lg2.png" });
await box.getByRole("button", { name: "Cancel" }).click();
ok("cancel keeps it", (await page.locator("#list .row").count()) > 0);
await bin.click();
await box.getByRole("button", { name: "Everything" }).click();
await page.waitForTimeout(400);
await act.click();
await page.locator("#list", { hasText: "Nothing to undo" }).waitFor();
ok("clean", !(await bin.count()));
await page.setViewportSize({ width: 420, height: 800 });
await goTo("inbox");
await page.waitForTimeout(500);
ok("box on a narrow window", await page.locator("#list .th .tick").isVisible());
await page.screenshot({ path: folder + "/lg3.png" });
await browser.close();
