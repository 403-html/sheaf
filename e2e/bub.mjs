import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const hintBox = async (name) => {
  const oneHintBox = await page.evaluate(() => {
    const node = document.querySelector("#hint");
    const oneNode = document.querySelector('#side a[href="#starred"]');
    const sideBox = document.querySelector("#side").getBoundingClientRect();
    if (node.hidden || !oneNode) return { hidden: node.hidden };
    const rect = node.getBoundingClientRect();
    const oneRect = oneNode.getBoundingClientRect();
    return {
      tip: Math.round(rect.top + parseFloat(node.style.getPropertyValue("--tip")) + 6),
      row: Math.round(oneRect.top + oneRect.height / 2),
      side: [Math.round(sideBox.top), Math.round(sideBox.bottom)],
      box: [Math.round(rect.left), Math.round(rect.top), Math.round(rect.bottom)],
      right: Math.round(oneRect.right),
    };
  });
  const good =
    !oneHintBox.hidden &&
    Math.abs(oneHintBox.tip - oneHintBox.row) < 4 &&
    oneHintBox.row > oneHintBox.side[0] &&
    oneHintBox.row < oneHintBox.side[1];
  console.log(good ? "ok  " : "FAIL", name, JSON.stringify(oneHintBox));
  if (!good) process.exitCode = 1;
};
await page.goto(url);
await ready(page);
await page.evaluate(async () => {
  const post = (address, data) =>
    fetch("/api/" + address, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
  for (const name of ["Security", "HR", "Bank", "Health", "Government", "School"])
    console.log((await post("builtin", { Name: name, auto: true })).status);
  await post("pref", { Name: "kinds", Value: "1" });
  await post("pref", { Name: "intro", Value: "1" });
});
for (const [word, hash] of [
  [1400, 900],
  [1920, 1000],
  [1280, 700],
  [1100, 560],
  [800, 700],
]) {
  await page.setViewportSize({ width: word, height: hash });
  await page.reload();
  await page.locator("#side a.nav").first().waitFor();
  await page.waitForTimeout(150);
  await hintBox(`${word}x${hash} early`);
  await page.waitForTimeout(1200);
  await hintBox(`${word}x${hash} later`);
  await page.screenshot({ path: folder + `/bub${word}.png` });
}
await page.setViewportSize({ width: 1400, height: 900 });
await page.waitForTimeout(200);
await hintBox("resized");
await page.locator("#side .foldrow .ib").click();
await page.waitForTimeout(400);
await hintBox("groups closed");
await browser.close();
