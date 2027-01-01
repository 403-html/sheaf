import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 700 } });
p.setDefaultTimeout(8000);
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.locator("#toast .ib").click();
let t = "Work: connecting";
await p.route("**/api/progress", (r) => r.fulfill({ json: t }));
await p.route("**/api/scan", async (r) => {
  await new Promise((f) => setTimeout(f, 3500));
  await r.continue();
});
const clip = { x: 250, y: 0, width: 1050, height: 110 };
await p.screenshot({ path: S + "/l0.png", clip });
await p.locator("#status").hover();
await p.waitForTimeout(500);
await p.screenshot({ path: S + "/l3.png", clip });
await p.locator("#status").click();
await p.mouse.move(600, 400);
await p.waitForTimeout(500);
await p.screenshot({ path: S + "/l1.png", clip });
t = "Work: reading 120 of 300 new mails";
await p.waitForTimeout(1000);
await p.screenshot({ path: S + "/l2.png", clip });
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
