import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 800 } });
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
const search = page.locator("#q");
const found = page.locator("#found");
const txt = async () => (await found.innerText()).replace(/\s+/g, " ");
const type = async (text) => {
  await search.fill(text);
  await page.waitForTimeout(450);
};
await type("GITHUB");
ok("case: " + (await txt()).slice(0, 160), /Groups/.test(await txt()) && (await found.locator("mark").count()) > 0);
await page.screenshot({ path: folder + "/find1.png" });
await type("gthub");
ok("typo: " + (await txt()).slice(0, 120), /Similar/.test(await txt()) && (await found.locator("mark").count()) > 0);
await page.screenshot({ path: folder + "/find2.png" });
await type("prot");
ok("go to a page", /Go to Protected/.test(await txt()));
await page.keyboard.press("ArrowDown");
await page.keyboard.press("Enter");
await page.waitForTimeout(300);
ok("opens it", /g%2F2/.test(page.url()) && (await search.inputValue()) === "");
await page.evaluate(() => {
  location.hash = "inbox";
});
await page.waitForTimeout(200);
await search.fill("gthub");
await page.keyboard.press("Enter");
await page.waitForTimeout(700);
ok(
  "note",
  /These are similar/.test(await page.locator("#list").innerText()) && (await page.locator(".row.mail").count()) > 0,
);
await page.screenshot({ path: folder + "/find3.png" });
await search.fill("");
await page.waitForTimeout(300);
ok("last searches: " + (await txt()), /Last searches/.test(await txt()) && /gthub/.test(await txt()));
await page.screenshot({ path: folder + "/find4.png" });
{
  const oneTotal = await found.locator(".opt").count();
  await found.getByRole("button", { name: 'Remove "gthub"' }).click();
  await page.waitForTimeout(200);
  ok(
    "x removes one search, box stays: " + oneTotal,
    ((await found.isHidden()) || !/gthub/.test(await txt())) &&
      (await search.inputValue()) === "" &&
      (oneTotal === 1 ? await found.isHidden() : (await found.locator(".opt").count()) === oneTotal - 1),
  );
}
const subj = await page.evaluate(async () => (await (await fetch("api/inside?q=hello")).json()).total);
console.log("text hits for hello", subj);
for (const word of ["hello", "content", "text", "please", "demo"])
  console.log(
    word,
    await page.evaluate(async (value) => {
      const row = await (await fetch("api/inside?q=" + value)).json();
      return [row.total, row.items[0]?.hit, row.errors];
    }, word),
  );
// late text results
await page.route("**/api/inside?**", async (route) => {
  const mail = await (await page.request.get(new URL("api/mails?limit=300", page.url()).href)).json();
  await new Promise((resolve) => setTimeout(resolve, 700));
  await route.fulfill({
    json: { total: 2, items: mail.items.slice(-2).map((one, i) => ({ ...one, hit: i ? "head" : "text" })) },
  });
});
await search.fill("anna");
await page.keyboard.press("Enter");
await page.waitForTimeout(350);
const total = await page.locator(".row.mail").count();
ok("looking", /Searching the text/.test(await page.locator("#list .bar").innerText()));
await page.waitForTimeout(900);
ok(
  "text hits come last",
  (await page.locator(".row.mail").count()) === total + 2 &&
    /in the headers/.test(await page.locator(".row.mail").last().innerText()),
);
await page.screenshot({ path: folder + "/find5.png" });
await page.locator(".row.mail").last().hover();
await page.locator(".row.mail").last().getByRole("button", { name: "Archive" }).click();
await page.waitForTimeout(200);
ok("archive a text hit", (await page.locator(".row.mail").count()) === total + 1);
// status
await page.route("**/api/progress", (route) => route.fulfill({ json: "Work: archiving 120 of 300 mails" }));
await page.route("**/api/batch", async (route) => {
  await new Promise((resolve) => setTimeout(resolve, 1500));
  await route.continue();
});
await page.locator("#status.on", { hasText: "archiving 120 of 300" }).waitFor();
ok("status", await page.locator("#toast").isHidden());
await page.screenshot({ path: folder + "/find6.png" });
await page.locator("#toast", { hasText: "archived" }).waitFor();
await page.locator("#toast").getByRole("button", { name: "Close" }).click();
await page.locator("#status:not(.on)").waitFor();
ok("idle: " + (await page.locator("#status").innerText()), /Checked/.test(await page.locator("#status").innerText()));
ok("stays away", (await page.locator(".row.mail").count()) === total + 1);
await page.setViewportSize({ width: 390, height: 700 });
await search.click();
await type("git");
ok("no phone overflow", await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
await page.screenshot({ path: folder + "/find7.png" });
await page.keyboard.press("Escape");
await page.setViewportSize({ width: 1300, height: 800 });
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "lang", Value: "pl" }),
  }),
);
await page.reload();
await page.locator("#side .nav").first().waitFor();
await page.waitForTimeout(500);
ok(
  "tools fit in Polish",
  await page.evaluate(() =>
    [...document.querySelectorAll("#foot span")].every((text) => text.scrollWidth <= text.clientWidth),
  ),
);
await page.locator("#foot a").last().click();
await page.waitForTimeout(300);
await page.screenshot({ path: folder + "/find8.png" });
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
process.exit(bad ? 1 : 0);
