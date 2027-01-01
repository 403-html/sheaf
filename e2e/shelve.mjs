import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(12000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
let posts = 0;
p.on("request", (r) => {
  if (r.method() === "POST" && r.url().endsWith("api/shelve")) posts++;
});
const box = p.locator("dialog.box");
const btn = (n) => box.getByRole("button", { name: n, exact: true });
const open = async () => {
  await p.evaluate(() => {
    location.hash = "settings%2Faccounts";
  });
  await p.getByRole("button", { name: "Set up", exact: true }).click();
  await box.waitFor();
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
console.log(JSON.stringify(await p.evaluate(() => fetch("/api/shelve").then((r) => r.json()))));
await p.evaluate(async () => {
  for (const Name of ["Security", "HR", "Bank"])
    await fetch("api/builtin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Name, auto: true }),
    });
});
await p.reload();
await p.locator("#side .kind").first().waitFor();
await p.waitForTimeout(1000);
console.log(await p.evaluate(() => fetch("/api/shelve").then((r) => r.text())));
await open();
console.log((await box.innerText()).replace(/\n+/g, " | "));
await p.screenshot({ path: S + "/sh1.png" });
ok("Cancel has the focus", await btn("Cancel").evaluate((e) => e === document.activeElement));
await p.keyboard.press("Enter");
await p.waitForTimeout(300);
ok("Enter only cancels", posts === 0 && !(await box.count()));
await open();
ok("off without the check mark", await btn("Do it").isDisabled());
await box.locator(".sure input").last().check();
ok("on with it", await btn("Do it").isEnabled());
const f = box.locator(".shelf .field").first();
await f.fill("");
ok("no name, no start", await btn("Do it").isDisabled());
await f.fill("My folder");
await btn("Do it").click();
await box.locator(".busybox .alarm").waitFor();
const t = await box.innerText();
console.log(t.replace(/\n+/g, " | "));
ok("done", /Done\. Mails moved: [1-9]/.test(t) && !/start it again/.test(t));
await p.screenshot({ path: S + "/sh2.png" });
await btn("OK").click();
ok("one start", posts === 1);
await p.waitForTimeout(800);
ok(
  "the new folder is in the app",
  (await p.evaluate(() => fetch("/api/state").then((r) => r.text()))).includes("My folder"),
);
await p.screenshot({ path: S + "/sh3.png" });
await p.setViewportSize({ width: 420, height: 800 });
await p.screenshot({ path: S + "/sh4.png" });
await p.getByRole("button", { name: "Not now" }).click();
await p.locator("#read .bar button").last().click();
await p.getByRole("button", { name: "Set up", exact: true }).click();
await box.waitFor();
await p.screenshot({ path: S + "/sh4.png" });
ok("no side scroll", await box.evaluate((e) => e.scrollWidth <= e.clientWidth));
await b.close();
