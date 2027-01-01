import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
for (const word of [1400, 420]) {
  await page.setViewportSize({ width: word, height: 860 });
  for (const hash of ["settings/accounts", "rules"]) {
    await page.evaluate((target) => {
      location.hash = encodeURIComponent(target);
    }, hash);
    await page.waitForTimeout(400);
    const [find, oneFind, findSwitch, otherFind] = await page
      .locator("#list .tabs")
      .evaluate((node) => [node.scrollHeight, node.clientHeight, node.scrollWidth, node.clientWidth]);
    console.log(
      find <= oneFind && findSwitch <= otherFind ? "ok  " : "FAIL",
      word,
      hash,
      find,
      oneFind,
      findSwitch,
      otherFind,
    );
    if (find > oneFind) process.exitCode = 1;
    if (word === 1400) await page.locator("#list").screenshot({ path: folder + "/tabs.png", clip: undefined });
  }
}
await page.evaluate(() => {
  location.hash = "inbox";
});
const left = async (selector) => (await page.locator(selector).first().boundingBox())?.x;
for (const width of [1400, 420]) {
  await page.setViewportSize({ width, height: 860 });
  await page.locator("#list .row .tick").first().waitFor();
  const [head, row] = [await left("#list .th .tick"), await left("#list .row .tick")];
  const isAbove = Math.abs(head - row) < 1;
  console.log(isAbove ? "ok  " : "FAIL", width, "the box for all mails is above the other boxes", head, row);
}
await browser.close();
