import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 800 } });
const reqs = [];
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
for (let i = 0; i < 3; i++) {
  const t = Date.now();
  await p.reload({ waitUntil: "commit" });
  await p.locator(".row").first().waitFor();
  console.log("reload to first row ms", Date.now() - t);
  await p.waitForTimeout(1500);
}
p.on("request", (r) =>
  reqs.push(
    r
      .url()
      .replace(/.*\/api/, "api")
      .slice(0, 60),
  ),
);
await p.evaluate(() => {
  window.long = [];
  new PerformanceObserver((l) => l.getEntries().forEach((e) => long.push(Math.round(e.duration)))).observe({
    entryTypes: ["longtask"],
  });
});
for (const h of ["g/3", "g/6", "inbox", "unread", "rules", "settings/layout", "g/3"]) {
  const ms = await p.evaluate(async (h) => {
    const t = performance.now();
    location.hash = encodeURIComponent(h);
    await new Promise((r) => setTimeout(r, 0));
    const l = document.querySelector("#list");
    await new Promise((r) => {
      const m = new MutationObserver(() => {
        m.disconnect();
        r();
      });
      m.observe(l, { childList: true, subtree: true });
      setTimeout(r, 1000);
    });
    return Math.round(performance.now() - t);
  }, h);
  await p.waitForTimeout(300);
  console.log("page", h, ms, "nodes", await p.evaluate(() => document.querySelectorAll("*").length));
}
await p.evaluate(() => {
  location.hash = "inbox";
});
await p.waitForTimeout(400);
reqs.length = 0;
console.log("long before", await p.evaluate(() => long.splice(0)));
await p.locator(".row.mail").first().hover();
await p.locator(".row.mail").first().getByRole("button", { name: "Archive" }).click();
const t = Date.now();
await p.locator("#toast", { hasText: "archived" }).waitFor();
console.log("archive total ms", Date.now() - t);
await p.waitForTimeout(300);
console.log(reqs.join(" | "));
console.log("long tasks", await p.evaluate(() => long));
reqs.length = 0;
await p.locator("#status").click();
await p.waitForTimeout(2500);
console.log("scan:", reqs.join(" | "));
console.log("long", await p.evaluate(() => long));
await b.close();
