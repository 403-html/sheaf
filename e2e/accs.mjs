import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 700 } });
page.setDefaultTimeout(8000);
let bad = 0;
const ok = (name, passed) => {
  if (!passed) bad++;
  console.log(passed ? "ok  " : "FAIL", name);
};
page.on("pageerror", (error) => ok("PAGEERROR " + error.message, false));
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await page.getByRole("button", { name: "Not now" }).click();
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  const row = state.rows.find((one) => one.group === 6);
  const [i, answer] = state.accounts.map((first) => first.id);
  Object.assign(row, {
    counts: { [i]: 3, [answer]: 2 },
    latest: 1798000000,
    last: "NEW ONE",
    parts: {
      [i]: { latest: 1798000000, last: "NEW ONE", examples: [], folder: "", locked: 0 },
      [answer]: { latest: 1700000000, last: "OLD ONE", examples: [], folder: "", locked: 0 },
    },
  });
  await route.fulfill({ json: state });
});
await page.reload();
await page.evaluate(() => {
  location.hash = "g%2F6";
});
await page.locator(".row.group", { hasText: "NEW ONE" }).waitFor();
ok("all accounts", true);
for (const [name, text] of [
  ["Private", "OLD ONE"],
  ["Work", "NEW ONE"],
]) {
  await page.locator("#me .who").click();
  await page.getByRole("option", { name: new RegExp("^" + name) }).click();
  await page.waitForTimeout(300);
  const oneText = await page.locator(".row.group", { hasText: / ONE/ }).innerText();
  ok(
    name + ": " + oneText.replace(/\s+/g, " "),
    oneText.includes(text) && (name === "Work" || /Nov 23|Nov/.test(oneText)),
  );
}
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
process.exit(bad ? 1 : 0);
