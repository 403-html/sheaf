import { chromium } from "playwright";
const [, , out, url] = process.argv;
const b = await chromium.launch();
const pg = await b.newPage({ viewport: { width: 1300, height: 700 } });
pg.setDefaultTimeout(8000);
pg.on("pageerror", (e) => console.log("PAGEERROR", e.message));
const ev = (f, a) => pg.evaluate(f, a),
  info = () =>
    ev(() => {
      const s = document.querySelector("#list .scroll"),
        t = s.querySelector(".table"),
        r = [...t.querySelectorAll(".row")],
        v = s.getBoundingClientRect();
      const seen = r.filter((x) => {
        const b = x.getBoundingClientRect();
        return b.bottom > v.top + 34 && b.top < v.bottom;
      });
      return {
        total: t.getAttribute("aria-rowcount") - 1,
        drawn: r.length,
        heights: [...new Set(r.map((x) => x.getBoundingClientRect().height))].join(),
        first: seen[0]?.getAttribute("aria-rowindex") - 2,
        visible: seen.length,
        order: r.every(
          (x, i) => !i || +x.getAttribute("aria-rowindex") === +r[i - 1].getAttribute("aria-rowindex") + 1,
        ),
      };
    });
await pg.goto(url);
await pg.locator("#toast", { hasText: "new" }).waitFor();
await pg.locator("#hint button").click();
await pg.locator("#toast button").last().click();
await pg.locator("#side .nav", { hasText: "Whole inbox" }).click();
await pg.locator(".row.mail").first().waitFor();
await pg.waitForTimeout(200);
console.log("start", JSON.stringify(await info()));
// a failed load shows the button, and the button continues
await pg.route("**/api/mails?*offset=200*", (r) => r.abort());
await ev(() => {
  document.querySelector("#list .scroll").scrollTop = 1e7;
});
await pg.locator("#toast").waitFor();
await pg.locator(".more button").waitFor();
await pg.waitForTimeout(300);
await pg.screenshot({ path: out + "/more1.png" });
console.log("failed:", (await pg.locator(".more").innerText()).replace(/\n/g, " "));
await pg.unroute("**/api/mails?*offset=200*");
await pg.locator(".more button").click();
await pg.waitForFunction(() => document.querySelector("#list .table").getAttribute("aria-rowcount") > 300);
const left = () => ev(() => Math.round(document.querySelector(".row.mail .end").getBoundingClientRect().left));
const xs = new Set();
const t = Date.now();
let i;
do {
  await ev(() => {
    const s = document.querySelector("#list .scroll");
    s.scrollTop = s.scrollHeight;
  });
  await pg.waitForTimeout(30);
  i = await info();
  xs.add(await left());
} while ((i.total < 3700 || (await pg.locator(".more").count())) && Date.now() - t < 25000);
console.log("all", JSON.stringify(i), "ms", Date.now() - t, "chip x", [...xs].join());
const tick = () =>
  ev(() => {
    const k = document.querySelectorAll(".row.mail .tick")[5];
    const a = performance.now();
    k.click();
    document.body.offsetHeight;
    return Math.round(performance.now() - a);
  });
await ev(() => {
  document.querySelector("#list .scroll").scrollTop = 90000;
});
await pg.waitForTimeout(100);
const a = await info();
console.log("tick ms", await tick());
const c = await info();
console.log("place kept", a.first === c.first, a.first, c.first, JSON.stringify(c));
await tick();
await pg.screenshot({ path: out + "/more2.png" });
await pg.locator(".row.mail").nth(18).click();
await pg.locator("#read .text, #read iframe").first().waitFor();
await pg.waitForTimeout(200);
const d = await info();
console.log("reader open", JSON.stringify(d));
await pg.keyboard.press("j");
await pg.waitForTimeout(250);
console.log("cursor drawn", await pg.locator(".row.at").count());
await pg.keyboard.press("Escape");
await pg.waitForTimeout(100);
console.log("closed", (await info()).first);
await pg.setViewportSize({ width: 390, height: 800 });
await pg.waitForTimeout(200);
console.log("phone", JSON.stringify(await info()));
await pg.setViewportSize({ width: 1300, height: 700 });
await pg.locator('#list [data-sort="from"]').click();
await pg.waitForTimeout(300);
const f = await info();
console.log("sorted", f.total, f.first);
await pg.locator("#side .nav", { hasText: "Unread" }).click();
await pg.waitForTimeout(300);
console.log("unread", JSON.stringify(await info()));
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
