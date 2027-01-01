import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 800 } });
page.setDefaultTimeout(20000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("dialog", (dialog) => dialog.accept());
const corner = async (oneName, name, pane = "#read") => {
  const part = page
    .locator(pane + " .bar")
    .first()
    .getByRole("button", { name, exact: true });
  const rect = await part.evaluate((node, selector) => {
    const oneRect = node.getBoundingClientRect();
    const otherRect = document.querySelector(selector).getBoundingClientRect();
    const all = [...node.closest(".bar").querySelectorAll("button")];
    window.why = [
      all.at(-1) === node,
      otherRect.right - oneRect.right,
      oneRect.top - otherRect.top,
      all
        .filter((query) => query.getBoundingClientRect().right > otherRect.right)
        .map((query) => query.ariaLabel + query.getBoundingClientRect().right),
      otherRect.right,
      document.querySelector(selector).scrollWidth,
    ];
    return (
      all.at(-1) === node &&
      otherRect.right - oneRect.right < 24 &&
      oneRect.top - otherRect.top < 24 &&
      all.every((query) => query.getBoundingClientRect().right <= otherRect.right)
    );
  }, pane);
  ok(oneName, rect);
  if (!rect) console.log(JSON.stringify(await page.evaluate(() => window.why)));
  await page.screenshot({ path: `${folder}/cl-${oneName}.png` });
  await part.click();
};
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
for (const word of [1400, 420]) {
  await page.setViewportSize({ width: word, height: 800 });
  await page.locator("#new button").first().click();
  await page.locator("form.compose").waitFor();
  await corner("write" + word, "Close", "#draft");
  for (const group of [6, 3]) {
    await page.evaluate((value) => {
      location.hash = "x";
      location.hash = "g%2F" + value;
    }, group);
    await page.locator(".row.group").first().click();
    await page.locator(".row.mail").first().click();
    await page.locator('#read[data-stamp*=",html,"], #read[data-stamp*=",text,"]').waitFor();
    await corner(`mail${group}-${word}`, "Close");
    ok("closed", !(await page.locator("#read").isVisible()));
  }
  await page.evaluate(() => {
    location.hash = "rules";
  });
  await page
    .getByRole("button", { name: /New rule/ })
    .first()
    .click();
  await page.locator("#read .maker").waitFor();
  await corner("rule" + word, "Close");
}
await browser.close();
