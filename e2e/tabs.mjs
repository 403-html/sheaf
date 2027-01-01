import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
for (const w of [1400, 420]) {
  await p.setViewportSize({ width: w, height: 860 });
  for (const h of ["settings/accounts", "rules"]) {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(400);
    const [s, c, sw, cw] = await p
      .locator("#list .tabs")
      .evaluate((e) => [e.scrollHeight, e.clientHeight, e.scrollWidth, e.clientWidth]);
    console.log(s <= c && sw <= cw ? "ok  " : "FAIL", w, h, s, c, sw, cw);
    if (s > c) process.exitCode = 1;
    if (w === 1400) await p.locator("#list").screenshot({ path: S + "/tabs.png", clip: undefined });
  }
}
await b.close();
