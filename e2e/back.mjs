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
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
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
const hash = () => page.evaluate(() => decodeURIComponent(location.hash.slice(1)));
const back = page.locator("#list").getByRole("button", { name: "Back", exact: true });
for (const from of ["g/2/Bank", "g/2/HR", "g/2", "g/3", "g/6"]) {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, from);
  await page.waitForTimeout(300);
  await page.locator("#list .row.group").first().click();
  await back.waitFor();
  const place = await hash();
  await back.click();
  await page.waitForTimeout(200);
  ok(from, place.startsWith("key/") && (await hash()) === from, place + " -> " + (await hash()));
}
await page.evaluate(() => {
  location.hash = encodeURIComponent("g/2/Bank");
});
await page.waitForTimeout(300);
await page.locator("#list .row.group").first().click();
await back.waitFor();
await page.reload();
await back.click();
await page.waitForTimeout(200);
ok("also after a reload", (await hash()) === "g/2/Bank", await hash());
await browser.close();
