// What only a real browser can measure: nothing leaves its place, in a wide and in a narrow window.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const EDGE = 24; // pixels from a corner to its button
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = (address) =>
  page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, address);
const fits = (selector) =>
  page
    .locator(selector)
    .evaluate((node) => node.scrollWidth <= node.clientWidth + 1 && document.body.scrollWidth <= innerWidth);

// The first hint points to the stars, also while the page loads and after a change of the size.
const hint = async (name) => {
  const place = await page.evaluate(() => {
    const box = document.querySelector("#hint");
    const line = document.querySelector('#side a[href="#starred"]').getBoundingClientRect();
    const side = document.querySelector("#side").getBoundingClientRect();
    const tip = box.getBoundingClientRect().top + parseFloat(box.style.getPropertyValue("--tip")) + 6;
    const middle = line.top + line.height / 2;
    return { off: Math.round(tip - middle), seen: !box.hidden && middle > side.top && middle < side.bottom };
  });
  ok("the hint points to the stars, " + name, place.seen && Math.abs(place.off) < 4, JSON.stringify(place));
};
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
for (const [width, height] of [
  [1920, 1000],
  [1100, 560],
  [800, 700],
  [1400, 900],
]) {
  await page.setViewportSize({ width, height });
  await page.waitForTimeout(300); // the page follows the new size
  await hint(`${width} x ${height}`);
}
await page.locator("#hint button.quiet").click();

// Close is always the last button in the top right corner.
const close = async (name, pane) => {
  const button = page
    .locator(pane + " .bar")
    .first()
    .getByRole("button", { name: "Close", exact: true });
  const place = await button.evaluate((node, selector) => {
    const box = document.querySelector(selector).getBoundingClientRect();
    const own = node.getBoundingClientRect();
    const all = [...node.closest(".bar").querySelectorAll("button")];
    const isInside = all.every((one) => one.getBoundingClientRect().right <= box.right);
    return { isLast: all.at(-1) === node, isInside, right: box.right - own.right, top: own.top - box.top };
  }, pane);
  ok(
    "Close is in the corner, " + name,
    place.isLast && place.isInside && place.right < EDGE && place.top < EDGE,
    JSON.stringify(place),
  );
  ok("nothing is too wide, " + name, await fits(pane));
  await button.click();
  await page.locator(pane).waitFor({ state: "hidden" });
};
for (const width of [1400, 420]) {
  await page.setViewportSize({ width, height: 800 });
  await page.locator("#new button").first().click();
  await page.locator("form.compose").waitFor();
  await close(`draft ${width}`, "#draft");
  for (const group of [6, 3]) {
    await goTo("g/" + group);
    await page.locator(".row.group").first().click();
    await page.locator(".row.mail").first().click();
    await page.locator("#read .text, #read iframe").first().waitFor();
    await close(`mail of group ${group} ${width}`, "#read");
  }
  await goTo("rules");
  await page.getByRole("button", { name: "New rule" }).first().click();
  await page.locator("#read .maker").waitFor();
  await close(`rule ${width}`, "#read");
}
await page.screenshot({ path: folder + "/layout.png" });
for (const address of [
  "inbox",
  "g/2",
  "g/3",
  "g/7",
  "log",
  "settings/accounts",
  "settings/layout",
  "settings/transfer",
]) {
  await goTo(address);
  await page.locator("#list .bar, #list .sheet").first().waitFor();
  ok("nothing is too wide, " + address, await fits("#list"));
}

// The tabs need no own scroll, and the box for all mails is above the other boxes.
for (const width of [1400, 420]) {
  await page.setViewportSize({ width, height: 860 });
  for (const address of ["settings/accounts", "rules"]) {
    await goTo(address);
    const tabs = page.locator("#list .tabs");
    await tabs.waitFor();
    ok(`the tabs fit, ${address} ${width}`, await tabs.evaluate((node) => node.scrollHeight <= node.clientHeight));
  }
  await goTo("inbox");
  await page.locator("#list .row .tick").first().waitFor();
  const left = async (selector) => (await page.locator(selector).first().boundingBox()).x;
  const gap = (await left("#list .th .tick")) - (await left("#list .row .tick"));
  ok("the box for all is above the other boxes " + width, Math.abs(gap) < 1, gap);
}

// The mark of new mail and the line under it do not change the height of a row: a long list counts with one height.
await page.setViewportSize({ width: 1400, height: 800 });
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  const row = state.rows.find((one) => one.group === 6 && Object.values(one.unread).some(Boolean));
  const [account] = Object.keys(row.unread);
  Object.assign(state, { fresh: { [row.key]: { [account]: 1 } }, since: { [row.key]: { [account]: 0 } } });
  await route.fulfill({ json: state });
});
await page.reload();
await ready(page);
await goTo("g/6");
await page.locator("#list .recent").waitFor();
const heights = await page
  .locator("#list .row.group")
  .evaluateAll((rows) => rows.map((row) => row.getBoundingClientRect().height));
ok("all rows have the same height", new Set(heights).size === 1, heights.join());
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
