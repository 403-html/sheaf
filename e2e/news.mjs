import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage();
p.setDefaultTimeout(8000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
let scans = 0;
let asks = 0;
let n = 4;
let hold = null;
p.on("request", (r) => {
  if (r.url().endsWith("/api/scan")) scans++;
});
await p.route("**/api/news*", async (r) => {
  asks++;
  const since = +new URL(r.request().url()).searchParams.get("since");
  if (since === n)
    await new Promise((f) => {
      hold = f;
    });
  await r.fulfill({ json: n });
});
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.waitForTimeout(2500);
ok("one scan at the start", scans === 1 && asks === 2);
n = 5;
hold();
await p.waitForTimeout(3000);
ok("news starts a scan", scans === 2);
ok("waits again", asks === 3);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
