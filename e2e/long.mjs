import { chromium } from "playwright";
const [, , out, url] = process.argv;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 700 } });
page.setDefaultTimeout(8000);
page.on("pageerror", (error) => console.log("PAGEERROR", error.message));
const inPage = (folder, first) => page.evaluate(folder, first);
const info = () =>
  inPage(() => {
    const node = document.querySelector("#list .scroll");
    const oneNode = node.querySelector(".table");
    const nodes = [...oneNode.querySelectorAll(".row")];
    const rect = node.getBoundingClientRect();
    const seen = nodes.filter((one) => {
      const oneRect = one.getBoundingClientRect();
      return oneRect.bottom > rect.top + 34 && oneRect.top < rect.bottom;
    });
    return {
      total: oneNode.getAttribute("aria-rowcount") - 1,
      drawn: nodes.length,
      heights: [...new Set(nodes.map((one) => one.getBoundingClientRect().height))].join(),
      first: seen[0]?.getAttribute("aria-rowindex") - 2,
      visible: seen.length,
      order: nodes.every(
        (one, i) => !i || +one.getAttribute("aria-rowindex") === +nodes[i - 1].getAttribute("aria-rowindex") + 1,
      ),
    };
  });
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await page.locator("#toast button").last().click();
await page.locator("#side .nav", { hasText: "Whole inbox" }).click();
await page.locator(".row.mail").first().waitFor();
await page.waitForTimeout(200);
console.log("start", JSON.stringify(await info()));
// a failed load shows the button, and the button continues
await page.route("**/api/mails?*offset=200*", (route) => route.abort());
await inPage(() => {
  document.querySelector("#list .scroll").scrollTop = 1e7;
});
await page.locator("#toast").waitFor();
await page.locator(".more button").waitFor();
await page.waitForTimeout(300);
await page.screenshot({ path: out + "/more1.png" });
console.log("failed:", (await page.locator(".more").innerText()).replace(/\n/g, " "));
await page.unroute("**/api/mails?*offset=200*");
await page.locator(".more button").click();
await page.waitForFunction(() => document.querySelector("#list .table").getAttribute("aria-rowcount") > 300);
const left = () => inPage(() => Math.round(document.querySelector(".row.mail .end").getBoundingClientRect().left));
const oneSeen = new Set();
const start = Date.now();
let i;
do {
  await inPage(() => {
    const node = document.querySelector("#list .scroll");
    node.scrollTop = node.scrollHeight;
  });
  await page.waitForTimeout(30);
  i = await info();
  oneSeen.add(await left());
} while ((i.total < 3700 || (await page.locator(".more").count())) && Date.now() - start < 25000);
console.log("all", JSON.stringify(i), "ms", Date.now() - start, "chip x", [...oneSeen].join());
const tick = () =>
  inPage(() => {
    const nodes = document.querySelectorAll(".row.mail .tick")[5];
    const oneStart = performance.now();
    nodes.click();
    void document.body.offsetHeight; // makes the browser draw now
    return Math.round(performance.now() - oneStart);
  });
await inPage(() => {
  document.querySelector("#list .scroll").scrollTop = 90000;
});
await page.waitForTimeout(100);
const oneInfo = await info();
console.log("tick ms", await tick());
const otherInfo = await info();
console.log("place kept", oneInfo.first === otherInfo.first, oneInfo.first, otherInfo.first, JSON.stringify(otherInfo));
await tick();
await page.screenshot({ path: out + "/more2.png" });
await page.locator(".row.mail").nth(18).click();
await page.locator("#read .text, #read iframe").first().waitFor();
await page.waitForTimeout(200);
const nextInfo = await info();
console.log("reader open", JSON.stringify(nextInfo));
await page.keyboard.press("j");
await page.waitForTimeout(250);
console.log("cursor drawn", await page.locator(".row.at").count());
await page.keyboard.press("Escape");
await page.waitForTimeout(100);
console.log("closed", (await info()).first);
await page.setViewportSize({ width: 390, height: 800 });
await page.waitForTimeout(200);
console.log("phone", JSON.stringify(await info()));
await page.setViewportSize({ width: 1300, height: 700 });
await page.locator('#list [data-sort="from"]').click();
await page.waitForTimeout(300);
const lastInfo = await info();
console.log("sorted", lastInfo.total, lastInfo.first);
await page.locator("#side .nav", { hasText: "Unread" }).click();
await page.waitForTimeout(300);
console.log("unread", JSON.stringify(await info()));
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
