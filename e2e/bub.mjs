import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 900 } });
p.setDefaultTimeout(8000);
const m = async (n) => {
  const r = await p.evaluate(() => {
    const h = document.querySelector("#hint");
    const a = document.querySelector('#side a[href="#starred"]');
    const s = document.querySelector("#side").getBoundingClientRect();
    if (h.hidden || !a) return { hidden: h.hidden };
    const x = h.getBoundingClientRect();
    const y = a.getBoundingClientRect();
    return {
      tip: Math.round(x.top + parseFloat(h.style.getPropertyValue("--tip")) + 6),
      row: Math.round(y.top + y.height / 2),
      side: [Math.round(s.top), Math.round(s.bottom)],
      box: [Math.round(x.left), Math.round(x.top), Math.round(x.bottom)],
      right: Math.round(y.right),
    };
  });
  const good = !r.hidden && Math.abs(r.tip - r.row) < 4 && r.row > r.side[0] && r.row < r.side[1];
  console.log(good ? "ok  " : "FAIL", n, JSON.stringify(r));
  if (!good) process.exitCode = 1;
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.evaluate(async () => {
  const post = (u, d) =>
    fetch("/api/" + u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(d) });
  for (const n of ["Security", "HR", "Bank", "Health", "Government", "School"])
    console.log((await post("builtin", { Name: n, auto: true })).status);
  await post("pref", { Name: "kinds", Value: "1" });
  await post("pref", { Name: "intro", Value: "1" });
});
for (const [w, h] of [
  [1400, 900],
  [1920, 1000],
  [1280, 700],
  [1100, 560],
  [800, 700],
]) {
  await p.setViewportSize({ width: w, height: h });
  await p.reload();
  await p.locator("#side a.nav").first().waitFor();
  await p.waitForTimeout(150);
  await m(`${w}x${h} early`);
  await p.waitForTimeout(1200);
  await m(`${w}x${h} later`);
  await p.screenshot({ path: S + `/bub${w}.png` });
}
await p.setViewportSize({ width: 1400, height: 900 });
await p.waitForTimeout(200);
await m("resized");
await p.locator("#side .foldrow .ib").click();
await p.waitForTimeout(400);
await m("groups closed");
await b.close();
