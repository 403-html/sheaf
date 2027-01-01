import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
const post = (address, data) =>
  page.evaluate(
    async ([oneAddress, value]) => {
      const row = await fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      });
      return [row.status, await row.text()];
    },
    [address, data],
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
for (const name of ["Security", "HR", "Bank"]) await post("builtin", { Name: name, auto: true });
await post("pref", { Name: "intro", Value: "2" });
await page.reload();
await page.locator("#side a.nav").first().waitFor();
await page.evaluate(() => {
  location.hash = encodeURIComponent("rules/built");
});
await page
  .getByRole("button", { name: /new group|add/i })
  .first()
  .click();
const dialog = page.locator("dialog.box");
const part = dialog.locator("#group-name");
const warning = dialog.locator(".slash");
ok("no warning at the start", await warning.isHidden());
await part.pressSequentially("Work");
ok("still none", await warning.isHidden());
await part.pressSequentially("/Taxes");
ok("warns while you type", /subfolder/.test(await warning.innerText()));
await page.screenshot({ path: folder + "/sl1.png" });
await part.fill("Work Taxes");
ok("goes away", await warning.isHidden());
await part.fill("Work/Taxes");
await dialog.locator("button.btn, .textbtn").last().click();
await page.waitForTimeout(700);
ok("the group is still made", !(await dialog.count()), await dialog.innerText().catch(() => ""));
const id = await page.evaluate(async () => (await (await fetch("/api/state")).json()).accounts[1].id);
await page.evaluate((i) => {
  location.hash = encodeURIComponent("settings/accounts");
}, id);
await page.waitForTimeout(400);
await page.getByRole("button", { name: "Set up", exact: true }).click();
await dialog.waitFor();
await page.waitForTimeout(300);
const onePart = dialog.locator("input.field");
const otherPart = dialog.locator(".textbtn").first();
const nextPart = dialog.locator("label.sure input").last();
await nextPart.check();
ok("a group with / waits", await otherPart.isDisabled());
await dialog.getByLabel("Folder for Work/Taxes").fill("Taxes");
ok("button works", await otherPart.isEnabled());
await onePart.first().fill("Bank/2026");
ok(
  "warns and waits",
  /already have/.test(await warning.innerText()) && (await otherPart.isDisabled()),
  await warning.innerText(),
);
await page.screenshot({ path: folder + "/sl2.png" });
await onePart.first().fill("Money");
ok("a name without / is fine", (await warning.isHidden()) && (await otherPart.isEnabled()));
await browser.close();
