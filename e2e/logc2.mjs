import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
const go = (h) =>
  p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
await go("log");
await p.waitForTimeout(300);
ok("no bin in an empty log", !(await p.getByRole("button", { name: "Clean the log" }).count()));
await go("inbox");
await p.locator("#list .row.mail").first().waitFor();
ok(
  "box in the table header only",
  (await p.locator("#list .th .tick").count()) === 1 && !(await p.locator("#list > .bar .tick").count()),
);
const bx = async (s) => (await p.locator(s).first().boundingBox()).x;
ok("above the row boxes", Math.abs((await bx("#list .th .tick")) - (await bx("#list .row .tick"))) < 1);
await p.screenshot({ path: S + "/lg0.png" });
await p.locator("#list .row .tick").first().click();
ok("half state", await p.locator("#list .th .tick").evaluate((e) => e.indeterminate));
await p.locator("#list > .bar").getByRole("button", { name: "Archive", exact: true }).click();
await p.waitForTimeout(300);
await p.locator("#list .th .tick").click();
if (!(await p.locator("#list .th .tick").isChecked())) await p.locator("#list .th .tick").click();
ok("selects all", /selected/.test(await p.locator("#list > .bar h1").innerText()));
await p.screenshot({ path: S + "/lg1.png" });
await p.locator("#list .th .tick").click();
await p.waitForTimeout(9000);
await go("log");
const bin = p.locator("#list").getByRole("button", { name: "Clean the log" });
await bin.waitFor();
{
  const t = await p.locator("#list > .bar").innerText();
  ok("shows the size", /[1-9]\d* KB/.test(t), t);
}
const box = p.locator("dialog.box");
const act = box.getByRole("button", { name: "Clean", exact: true });
await bin.click();
await p.waitForTimeout(400);
ok("nothing is old", await act.isDisabled());
await box.getByRole("button", { name: "Everything" }).click();
await p.waitForTimeout(400);
console.log((await box.innerText()).replace(/\n+/g, " | "));
ok("can clean", await act.isEnabled());
await p.screenshot({ path: S + "/lg2.png" });
await box.getByRole("button", { name: "Cancel" }).click();
ok("cancel keeps it", (await p.locator("#list .row").count()) > 0);
await bin.click();
await box.getByRole("button", { name: "Everything" }).click();
await p.waitForTimeout(400);
await act.click();
await p.locator("#list", { hasText: "Nothing to undo" }).waitFor();
ok("clean", !(await bin.count()));
await p.setViewportSize({ width: 420, height: 800 });
await go("inbox");
await p.waitForTimeout(500);
ok("box on a narrow window", await p.locator("#list .th .tick").isVisible());
await p.screenshot({ path: S + "/lg3.png" });
await b.close();
