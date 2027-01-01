import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 800 } });
p.setDefaultTimeout(9000);
p.on("pageerror", (e) => console.log("PAGE ERROR", e.message));
p.on("response", async (r) => {
  if (r.url().includes("/api/batch")) {
    console.log("req", r.request().postData().slice(0, 700));
    console.log("res", r.status(), (await r.text()).slice(0, 900));
  }
});
const go = async (h) => {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(500);
  },
  rows = p.locator("#list .row"),
  all = p.locator("#list .th .tick");
const say = async (w) => {
  for (let i = 0; i < 12; i++) {
    const t = await p
      .locator("#toast")
      .innerText()
      .catch(() => "");
    if (t && !/waits|wait|Moving/i.test(t)) {
      console.log(w, "toast:", t);
      return;
    }
    await p.waitForTimeout(500);
  }
  console.log(
    w,
    "no toast",
    await p
      .locator("#toast")
      .innerText()
      .catch(() => ""),
  );
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Name: "intro", Value: "2" }),
  }),
);
await p.reload();
await p.waitForTimeout(2000);
await go("g/7");
console.log("spam rows", await rows.count());
await all.click();
await p.locator('#list .bar [aria-label="Delete"]').click();
console.log("after", await rows.count());
await say("spam");
console.log("end", await rows.count());
await go("g/6");
await rows.nth(0).locator(".tick").click();
await rows.nth(1).locator(".tick").click();
await p.locator('#list .bar [aria-label^="Spam always"]').click();
await p.locator("dialog[open]").getByRole("button", { name: "Spam always" }).click();
await say("ban");
await go("g/7");
console.log("spam rows", await rows.count());
if (await rows.count()) {
  await all.click();
  await p.locator('#list .bar [aria-label="Delete"]').click();
  await p.waitForTimeout(500);
  await say("spam2");
  console.log("end", await rows.count());
}
await b.close();
