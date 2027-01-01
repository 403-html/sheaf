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
p.on("dialog", (d) => {
  ok("no browser box: " + d.message(), false);
  d.accept();
});
const box = p.locator("dialog.box");
const btn = (n) => p.locator("#draft").getByRole("button", { name: n, exact: true });
const pick = (n) => box.locator(".opt").getByRole("button", { name: n, exact: true }).click();
const form = p.locator("form.compose");
let saves = 0;
p.on("request", (r) => {
  if (r.url().endsWith("draft/save")) saves++;
});
const write = async () => {
  await p.locator("#new").getByRole("button", { name: "Write" }).click();
  await form.waitFor();
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await write();
await btn("Close").click();
await p.waitForTimeout(200);
ok("empty: no question", !(await box.count()) && !(await form.count()));
await write();
await p.fill("[name=text]", "  ");
await btn("Close").click();
await p.waitForTimeout(200);
ok("only spaces: no question", !(await box.count()) && !(await form.count()));
await write();
await p.fill("[name=subject]", "Trip");
await p.fill("[name=text]", "Hello");
await btn("Close").click();
await box.waitFor();
console.log((await box.innerText()).replace(/\n+/g, " | "));
ok("names the account", /drafts of work@/.test(await box.innerText()));
ok(
  "Save has the focus",
  await box.getByRole("button", { name: "Save draft" }).evaluate((e) => e === document.activeElement),
);
await p.screenshot({ path: S + "/ld1.png" });
await p.keyboard.press("Escape");
await p.waitForTimeout(200);
ok("Escape goes on writing", (await p.inputValue("[name=text]")) === "Hello" && !saves);
await btn("Close").click();
await pick("Keep writing");
ok("the text is there", (await p.inputValue("[name=text]")) === "Hello");
await p.evaluate(() => {
  location.hash = "inbox";
});
await p.locator(".row.mail").first().click();
await p.locator("#read h2").waitFor();
ok("another mail does not ask", !(await box.count()) && (await form.count()) === 1);
await p.route("**/draft/save", (r) =>
  r.fulfill({ status: 500, contentType: "application/json", body: '{"error":"This account has no drafts folder"}' }),
);
await btn("Close").click();
await pick("Save draft");
await box.locator(".alarm").waitFor();
ok("a failure shows why", /no drafts folder/.test(await box.innerText()));
await p.screenshot({ path: S + "/ld2.png" });
await p.unroute("**/draft/save");
await pick("Save draft");
await p.locator("#toast", { hasText: "Draft saved" }).waitFor();
await p.waitForTimeout(200);
ok("saved and closed", !(await form.count()));
await p.evaluate(() => {
  location.hash = [...document.querySelectorAll("#side a")].find((a) => a.title === "Drafts").getAttribute("href");
});
await p.locator(".row.mail", { hasText: "Trip" }).first().click();
await form.waitFor();
await p.fill("[name=text]", "Changed");
await btn("Close").click();
await box.waitFor();
ok("changes", /changes/.test(await box.innerText()));
await pick("Do not save");
await p.waitForTimeout(300);
await p.locator(".row.mail", { hasText: "Trip" }).first().click();
await form.waitFor();
ok("the old version stays", (await p.inputValue("[name=text]")).trim() === "Hello");
await btn("Discard").click();
await box.waitFor();
await p.screenshot({ path: S + "/ld3.png" });
await box.locator(".opt").getByRole("button", { name: "Cancel" }).click();
ok("cancel keeps it", (await form.count()) === 1);
await btn("Discard").click();
await pick("Discard");
await p.waitForTimeout(500);
ok("discarded", !(await p.locator(".row.mail", { hasText: "Trip" }).count()));
await p.setViewportSize({ width: 420, height: 800 });
await write();
await p.fill("[name=text]", "x");
await btn("Close").click();
await box.waitFor();
await p.screenshot({ path: S + "/ld4.png" });
ok("fits a narrow window", await box.evaluate((e) => e.scrollWidth <= e.clientWidth));
await pick("Do not save");
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
