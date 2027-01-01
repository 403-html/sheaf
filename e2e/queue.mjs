// The user sorts mail fast: archive, trash, undo. Clicks are safe also if the page closes.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(15000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const said = (text) => page.locator("#toast", { hasText: text }).waitFor();
const first = page.locator(".row.mail").first();
const size = async () => Number((await page.locator("#list .bar .num").first().innerText()).replace(/\D/g, ""));
const click = async (name) => {
  await first.hover();
  await first.getByRole("button", { name }).click();
};
const batches = () => page.evaluate(async () => (await (await fetch("/api/state")).json()).batches.length);
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.evaluate(() => {
  location.hash = "inbox";
});
await first.waitFor();
const total = await size();
for (const name of ["Archive", "Archive", "Delete"]) await click(name);
ok("three gone at once", (await size()) === total - 3, await size());
await page.screenshot({ path: folder + "/queue.png" });
await said(/archived.*in trash/);
ok("they stay away", (await size()) === total - 3, await size());
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await said("put back");
ok("undo brings all back", (await size()) === total, await size());
const before = await batches();
await click("Archive");
await page.goto("about:blank");
await page.goto(url);
await ready(page);
ok("a closed page still sends the click", (await batches()) === before + 1);
await browser.close();
