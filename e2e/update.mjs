// The button for a new version, and the switch. The answers are made up, because a demo has no updates.
import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
let u = { now: "0.1.0", version: "", step: "", byHand: false };
let bad = false;
const asked = [];
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  if (s.window) s.window.update = u;
  await r.fulfill({ json: s });
});
await p.route("**/api/window/update", async (r) => {
  const { Do } = r.request().postDataJSON();
  asked.push(Do);
  await new Promise((f) => setTimeout(f, 400));
  if (bad) return r.fulfill({ status: 409, json: { error: "Cannot download the new version. Try again later" } });
  if (Do === "get" && !u.byHand) u = { ...u, step: "ready" };
  await r.fulfill({ json: u });
});
const btn = p.locator("#renewal");
const said = p.locator("#toast");
const again = async () => {
  await p.reload();
  await p.locator("#status:not(.on)").waitFor({ timeout: 25000 });
};
await p.goto(url + "&window");
await said.filter({ hasText: "new" }).waitFor({ timeout: 25000 });
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
ok("no button without a new version", !(await btn.locator("*").count()));
u = { ...u, version: "0.2.0", step: "new" };
await again();
ok(
  "switch off: only the button",
  (await btn.locator("button").getAttribute("aria-label")) === "Download Sheaf 0.2.0" && !asked.length,
  asked.join(),
);
const gap = await p.evaluate(
  () =>
    document.querySelector("#status").getBoundingClientRect().left -
    document.querySelector("#renewal").getBoundingClientRect().right,
);
ok("next to the status", gap >= 0 && gap < 20, gap);
await p.screenshot({ path: S + "/o/update-new.png" });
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
await p.screenshot({ path: S + "/o/update-ready.png" });
await said.locator("button", { hasText: "Restart" }).click();
await p.waitForTimeout(900);
ok("restart after a click", asked.at(-1) === "restart", asked.join());
u = { ...u, step: "new" };
await again();
await p.evaluate(() => {
  location.hash = "settings%2Flayout";
});
const sw = p.locator('#list [data-word="update"]');
await sw.scrollIntoViewIfNeeded();
await p.screenshot({ path: S + "/o/update-set.png" });
const n = asked.length;
await sw.click();
await said.filter({ hasText: "is ready" }).waitFor();
ok(
  "switch on: downloads",
  asked.length === n + 1 && asked.at(-1) === "get" && (await sw.getAttribute("aria-checked")) === "true",
);
await p.reload();
await p.waitForTimeout(1000);
ok("the switch stays on", (await sw.getAttribute("aria-checked")) === "true");
u = { now: "0.1.0", version: "0.2.0", step: "new", byHand: true };
await again();
ok(
  "by hand: opens the page",
  /download page/.test(await btn.locator("button").getAttribute("aria-label")) && (await sw.isDisabled()),
);
await p.unrouteAll({ behavior: "ignoreErrors" });
await b.close();
