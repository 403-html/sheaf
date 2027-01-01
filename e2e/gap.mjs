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
const post = (address, data) =>
  page.evaluate(
    async ([oneAddress, value]) => {
      const oneRow = await fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      });
      return [oneRow.status, await oneRow.text()];
    },
    [address, data],
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await post("pref", { Name: "intro", Value: "2" });
const readState = await page.evaluate(async () => {
  const state = await (await fetch("/api/state")).json();
  return state.rows.find(
    (oneRow) => oneRow.sender === "powiadomienia@allegro.pl" || (/allegro/.test(oneRow.sender) && oneRow.group === 3),
  );
});
console.log(readState.sender, "|", readState.pattern, Object.values(readState.counts));
const word = readState.pattern.split(" ");
const pat = [word[0], "**", ...word.slice(2, -1), "**"].join(" ");
const preview = JSON.parse((await post("pattern/preview", { Sender: readState.sender, Pattern: pat, Account: 0 }))[1]);
ok(
  "finds the same mails",
  preview.count === Object.values(readState.counts).reduce((sum, one) => sum + one),
  JSON.stringify(preview).slice(0, 200),
);
const mail = await post("pattern/make", { Sender: readState.sender, Pattern: pat, Action: "keep", Account: 0 });
ok("rule saved", mail[0] === 200, mail[1]);
const bad = await post("pattern/make", {
  Sender: readState.sender,
  Pattern: "a1b ** ** word",
  Action: "keep",
  Account: 0,
});
console.log("two in a row:", bad.join(" "));
await page.reload();
const row = page.locator("#list .row.group", { hasText: "Allegro" }).first();
await row.waitFor();
console.log("row:", (await row.innerText()).replace(/\n/g, " "));
ok("two text parts", (await row.getByText("text", { exact: true }).count()) === 2);
await page.locator("#me .who, #me button").first().click();
await page.waitForTimeout(300);
const menu = await page.locator("[role=option]").allInnerTexts();
const whole = await page.locator('#side a[href="#inbox"] .num').innerText();
console.log(menu.map((one) => one.replace(/\n/g, " ")).join(" / "), "| Whole inbox", whole);
ok("same number", menu[0].replace(/\D/g, "") === whole.replace(/\D/g, ""));
await page.screenshot({ path: folder + "/gap.png" });
await page.getByRole("option", { name: /Private/ }).click();
await page.waitForTimeout(400);
ok(
  "same for one account",
  menu.find((one) => /Private/.test(one)).replace(/\D/g, "") ===
    (await page.locator('#side a[href="#inbox"] .num').innerText()).replace(/\D/g, ""),
);
await browser.close();
