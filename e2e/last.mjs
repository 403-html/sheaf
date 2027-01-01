import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 760 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.evaluate(async () => {
  const post = (address, data) =>
    fetch("/api/" + address, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
  for (const name of ["Security", "HR", "Bank"]) await post("builtin", { Name: name, auto: true });
  await post("pref", { Name: "intro", Value: "2" });
});
await page.reload();
await page.locator("#list .row").first().waitFor();
await goTo("g/2");
const text = async () => (await page.locator("#list .th").innerText()).replace(/\n+/g, "|");
const last = await page.evaluate(async () =>
  (await (await fetch("/api/state")).json()).rows.filter((row) => row.group === 2).map((row) => row.last),
);
console.log(await text());
const oneText = await page.locator("#list").innerText();
ok(
  "has the last mail",
  !/Reason/.test(await text()) && /Last mail/.test(await text()) && last.every((one) => oneText.includes(one)),
  last.join(" / "),
);
await page.screenshot({ path: folder + "/last1.png" });
ok(
  "the reason is a tooltip",
  /login code/.test(await page.locator("#list .row.group .pat").first().getAttribute("title")),
);
ok("newest first", (await page.locator('#list [aria-sort="descending"]').innerText()) === "Latest");
await page.locator("#list .th").getByText("Last mail").click();
await page.waitForTimeout(300);
ok("sorts", (await page.locator("#list .row.group").count()) === last.length);
await goTo("g/2/Bank");
ok("also in one group", /Last mail/.test(await text()));
await goTo("g/6");
ok("People as before", !/Reason/.test(await text()) && /Last mail/.test(await text()));
await goTo("g/3");
ok("Patterns as before", /Pattern/.test(await text()) && !/Last mail/.test(await text()));
await page.setViewportSize({ width: 900, height: 700 });
await goTo("g/2");
const otherText = await page.locator("#list").innerText();
ok("narrow shows it too", otherText.includes(last[0]));
await page.screenshot({ path: folder + "/last2.png" });
await browser.close();
