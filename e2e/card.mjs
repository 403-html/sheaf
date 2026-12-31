import { chromium } from "playwright";
const [S, url] = process.argv.slice(2); const b = await chromium.launch(); const p = await b.newPage({ viewport: { width: 1300, height: 800 }, deviceScaleFactor: 2 }); p.setDefaultTimeout(8000);
await p.goto(url); await p.locator("#toast", { hasText: "new" }).waitFor(); await p.locator("#hint button").click(); await p.getByRole("button", { name: "Not now" }).click(); await p.waitForTimeout(300);
const clip = { x: 0, y: 560, width: 330, height: 240 }; await p.locator("#me > a").hover(); await p.waitForTimeout(500); await p.screenshot({ path: S + "/card1.png", clip });
await p.locator("#me .who").click(); await p.getByRole("option", { name: /^Work/ }).click(); await p.waitForTimeout(400); await p.locator("#me .who").hover(); await p.waitForTimeout(200); await p.screenshot({ path: S + "/card2.png", clip });
await p.locator(".row .acts .ib").first().hover(); await p.waitForTimeout(200); await p.screenshot({ path: S + "/card3.png", clip: { x: 700, y: 0, width: 600, height: 240 } });
await p.setViewportSize({ width: 390, height: 700 }); await p.waitForTimeout(200); await p.screenshot({ path: S + "/card4.png", clip: { x: 0, y: 460, width: 330, height: 240 } }); await b.close();
