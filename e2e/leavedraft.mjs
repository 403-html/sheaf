import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("dialog", (error) => {
  ok("no browser box: " + error.message(), false);
  error.accept();
});
const box = page.locator("dialog.box");
const btn = (name) => page.locator("#draft").getByRole("button", { name: name, exact: true });
const pick = (name) => box.locator(".opt").getByRole("button", { name: name, exact: true }).click();
const form = page.locator("form.compose");
let saves = 0;
page.on("request", (request) => {
  if (request.url().endsWith("draft/save")) saves++;
});
const write = async () => {
  await page.locator("#new").getByRole("button", { name: "Write" }).click();
  await form.waitFor();
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
await write();
await btn("Close").click();
await page.waitForTimeout(200);
ok("empty: no question", !(await box.count()) && !(await form.count()));
await write();
await page.fill("[name=text]", "  ");
await btn("Close").click();
await page.waitForTimeout(200);
ok("only spaces: no question", !(await box.count()) && !(await form.count()));
await write();
await page.fill("[name=subject]", "Trip");
await page.fill("[name=text]", "Hello");
await btn("Close").click();
await box.waitFor();
console.log((await box.innerText()).replace(/\n+/g, " | "));
ok("names the account", /drafts of work@/.test(await box.innerText()));
ok(
  "Save has the focus",
  await box.getByRole("button", { name: "Save draft" }).evaluate((node) => node === document.activeElement),
);
await page.screenshot({ path: folder + "/ld1.png" });
await page.keyboard.press("Escape");
await page.waitForTimeout(200);
ok("Escape goes on writing", (await page.inputValue("[name=text]")) === "Hello" && !saves);
await btn("Close").click();
await pick("Keep writing");
ok("the text is there", (await page.inputValue("[name=text]")) === "Hello");
await page.evaluate(() => {
  location.hash = "inbox";
});
await page.locator(".row.mail").first().click();
await page.locator("#read h2").waitFor();
ok("another mail does not ask", !(await box.count()) && (await form.count()) === 1);
await page.route("**/draft/save", (route) =>
  route.fulfill({
    status: 500,
    contentType: "application/json",
    body: '{"error":"This account has no drafts folder"}',
  }),
);
await btn("Close").click();
await pick("Save draft");
await box.locator(".alarm").waitFor();
ok("a failure shows why", /no drafts folder/.test(await box.innerText()));
await page.screenshot({ path: folder + "/ld2.png" });
await page.unroute("**/draft/save");
await pick("Save draft");
await page.locator("#toast", { hasText: "Draft saved" }).waitFor();
await page.waitForTimeout(200);
ok("saved and closed", !(await form.count()));
await page.evaluate(() => {
  location.hash = [...document.querySelectorAll("#side a")]
    .find((first) => first.title === "Drafts")
    .getAttribute("href");
});
await page.locator(".row.mail", { hasText: "Trip" }).first().click();
await form.waitFor();
await page.fill("[name=text]", "Changed");
await btn("Close").click();
await box.waitFor();
ok("changes", /changes/.test(await box.innerText()));
await pick("Do not save");
await page.waitForTimeout(300);
await page.locator(".row.mail", { hasText: "Trip" }).first().click();
await form.waitFor();
ok("the old version stays", (await page.inputValue("[name=text]")).trim() === "Hello");
await btn("Discard").click();
await box.waitFor();
await page.screenshot({ path: folder + "/ld3.png" });
await box.locator(".opt").getByRole("button", { name: "Cancel" }).click();
ok("cancel keeps it", (await form.count()) === 1);
await btn("Discard").click();
await pick("Discard");
await page.waitForTimeout(500);
ok("discarded", !(await page.locator(".row.mail", { hasText: "Trip" }).count()));
await page.setViewportSize({ width: 420, height: 800 });
await write();
await page.fill("[name=text]", "x");
await btn("Close").click();
await box.waitFor();
await page.screenshot({ path: folder + "/ld4.png" });
ok("fits a narrow window", await box.evaluate((node) => node.scrollWidth <= node.clientWidth));
await pick("Do not save");
await Promise.all(
  browser
    .contexts()
    .flatMap((part) => [part, ...part.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
