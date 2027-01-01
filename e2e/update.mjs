// The button for a new version, and the switch. The answers are made up, because a demo has no updates.
import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (oneName, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", oneName, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
let address = { now: "0.1.0", version: "", step: "", byHand: false };
let bad = false;
let hold = null; // the answer with the state waits for this
const asked = [];
await page.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  if (state.window) state.window.update = address;
  await hold;
  await route.fulfill({ json: state });
});
await page.route("**/api/window/update", async (route) => {
  const { Do: body } = route.request().postDataJSON();
  asked.push(body);
  await new Promise((resolve) => setTimeout(resolve, 400));
  if (bad) return route.fulfill({ status: 409, json: { error: "Cannot download the new version. Try again later" } });
  if (body === "get" && !address.byHand) address = { ...address, step: "ready" };
  await route.fulfill({ json: address });
});
const btn = page.locator("#renewal");
const said = page.locator("#toast");
const again = async () => {
  await page.reload();
  if (address.step !== "ready") return page.locator("#status:not(.on)").waitFor({ timeout: 25000 });
  // A new version that waits: the window asks, and the question covers the status.
  await said.filter({ hasText: "0.2.0 is ready" }).waitFor({ timeout: 25000 });
  await said.locator('[aria-label="Close"]').click();
  await page.locator("#status:not(.on)").waitFor({ timeout: 25000 });
};
await page.goto(url + "&window");
await said.filter({ hasText: "new" }).waitFor({ timeout: 25000 });
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
ok("no button without a new version", !(await btn.locator("*").count()));
address = { ...address, version: "0.2.0", step: "new" };
await again();
ok(
  "switch off: only the button",
  (await btn.locator("button").getAttribute("aria-label")) === "Download Sheaf 0.2.0" && !asked.length,
  asked.join(),
);
const gap = await page.evaluate(
  () =>
    document.querySelector("#status").getBoundingClientRect().left -
    document.querySelector("#renewal").getBoundingClientRect().right,
);
ok("next to the status", gap >= 0 && gap < 20, gap);
await page.screenshot({ path: folder + "/o/update-new.png" });
bad = true;
await btn.locator("button").click();
await said.filter({ hasText: "Cannot download" }).waitFor();
ok("a failed download can run again", (await btn.locator("button").count()) === 1);
bad = false;
await said.locator('[aria-label="Close"]').click();
await btn.locator("button").click();
await btn.locator(".spin").waitFor();
await said.filter({ hasText: "0.2.0 is ready" }).waitFor();
ok("download after a click", asked.at(-1) === "get", asked.join());
await page.screenshot({ path: folder + "/o/update-ready.png" });
await said.locator("button", { hasText: "Restart" }).click();
await page.waitForTimeout(900);
ok("restart after a click", asked.at(-1) === "restart", asked.join());

// An open mail: the restart waits.
await again();
await page.locator("#new button").first().click();
const text = page.locator("#draft form.compose [name=text]");
await text.fill("Not ready yet");
const restarts = () => asked.filter((action) => action === "restart").length;
const before = restarts();
await btn.locator("button").click();
await said.filter({ hasText: "when you close the mail" }).waitFor();
await page.waitForTimeout(900);
ok("no restart while I write", restarts() === before && (await text.inputValue()) === "Not ready yet");
ok("the button says so", /close the mail/.test(await btn.locator("button").getAttribute("aria-label")));
await btn.locator("button").click();
await said.filter({ hasText: "No restart now" }).waitFor();
await btn.locator("button").click();
await said.filter({ hasText: "when you close the mail" }).waitFor();
await text.fill("");
await page.keyboard.press("Escape");
await page.keyboard.press("Escape");
await page.locator("#draft form.compose").waitFor({ state: "detached" });
await page.waitForTimeout(1200);
ok("one restart after the mail is closed", restarts() === before + 1, asked.join());

address = { ...address, step: "new" };
await again();
await page.evaluate(() => {
  location.hash = "settings%2Flayout";
});
const toggle = page.locator('#list [data-word="update"]');
await toggle.scrollIntoViewIfNeeded();
await page.screenshot({ path: folder + "/o/update-set.png" });
const name = asked.length;
await toggle.click();
await said.filter({ hasText: "is ready" }).waitFor();
ok(
  "switch on: downloads",
  asked.length === name + 1 && asked.at(-1) === "get" && (await toggle.getAttribute("aria-checked")) === "true",
  `${name} ${asked.join()} ${await toggle.getAttribute("aria-checked")}`,
);
await page.reload();
await page.waitForTimeout(1000);
ok("the switch stays on", (await toggle.getAttribute("aria-checked")) === "true");

// The state is on its way while the user clicks. The old answer must not win.
let letGo;
hold = new Promise((resolve) => (letGo = resolve));
const load = page.evaluate(async () => {
  const { loadState } = await import("./core/queue.js");
  await loadState();
  const { app } = await import("./core/state.js");
  return app.state.prefs.update;
});
await page.waitForTimeout(300);
await toggle.click();
await page.waitForTimeout(300);
letGo();
hold = null;
ok("a click wins over an older answer", (await load) === "", await load);
address = { now: "0.1.0", version: "0.2.0", step: "new", byHand: true };
await again();
ok(
  "by hand: opens the page",
  /download page/.test(await btn.locator("button").getAttribute("aria-label")) && (await toggle.isDisabled()),
);
await page.unrouteAll({ behavior: "ignoreErrors" });
await browser.close();
