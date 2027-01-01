import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 800 } });
page.setDefaultTimeout(9000);
page.on("pageerror", (error) => console.log("PAGE ERROR", error.message));
page.on("response", async (request) => {
  if (request.url().includes("/api/batch")) {
    console.log("req", request.request().postData().slice(0, 700));
    console.log("res", request.status(), (await request.text()).slice(0, 900));
  }
});
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const rows = page.locator("#list .row");
const all = page.locator("#list .th .tick");
const say = async (word) => {
  for (let i = 0; i < 12; i++) {
    const text = await page
      .locator("#toast")
      .innerText()
      .catch(() => "");
    if (text && !/waits|wait|Moving/i.test(text)) {
      console.log(word, "toast:", text);
      return;
    }
    await page.waitForTimeout(500);
  }
  console.log(
    word,
    "no toast",
    await page
      .locator("#toast")
      .innerText()
      .catch(() => ""),
  );
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await page.reload();
await page.waitForTimeout(2000);
await goTo("g/7");
console.log("spam rows", await rows.count());
await all.click();
await page.locator('#list .bar [aria-label="Delete"]').click();
console.log("after", await rows.count());
await say("spam");
console.log("end", await rows.count());
await goTo("g/6");
await rows.nth(0).locator(".tick").click();
await rows.nth(1).locator(".tick").click();
await page.locator('#list .bar [aria-label^="Spam always"]').click();
await page.locator("dialog[open]").getByRole("button", { name: "Spam always" }).click();
await say("ban");
await goTo("g/7");
console.log("spam rows", await rows.count());
if (await rows.count()) {
  await all.click();
  await page.locator('#list .bar [aria-label="Delete"]').click();
  await page.waitForTimeout(500);
  await say("spam2");
  console.log("end", await rows.count());
}
await browser.close();
