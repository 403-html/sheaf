import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
await context.addInitScript(() => {
  window.print = () => {
    document.documentElement.dataset.printed = "yes";
  };
});
const page = await context.newPage();
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const toast = (wanted) => page.locator("#toast", { hasText: wanted }).waitFor();
const btn = (name) => page.locator("#desk").getByRole("button", { name: name, exact: true });
const text = () => page.inputValue("[name=text]");
const shot = (name) => page.screenshot({ path: `${folder}/o/b-${name}.png` });
await page.goto(url);
await ready(page);
await page.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
await page.reload();
await page.locator("#list .row").first().waitFor();
// signature
await goTo("settings/accounts");
await page.locator("#list .row, #list button", { hasText: "Work" }).first().click();
const sig = page.locator("#read textarea");
await sig.waitFor();
await sig.fill("Alex Doe\nAcme");
await sig.scrollIntoViewIfNeeded();
await shot("sign");
await page
  .locator("#read form", { has: page.locator("textarea") })
  .getByRole("button", { name: "Save" })
  .click();
await toast("Saved");
await goTo("g/6");
const write = page.locator("#new").getByRole("button", { name: "Write" });
await write.click();
await page.locator("form.compose").waitFor();
ok("signature in a new mail", (await text()) === "\n\n-- \nAlex Doe\nAcme", JSON.stringify(await text()));
await page.locator("#draft .select, #draft [aria-haspopup=listbox]").first().click();
await page
  .getByRole("option", { name: /private|me@/i })
  .last()
  .click();
await page.waitForTimeout(200);
console.log("other account:", JSON.stringify(await text()));
await btn("Close").click();
await page.waitForTimeout(300);
ok(
  "only a signature closes without a question",
  (await page.locator("#draft").isHidden()) && !(await page.locator("dialog.box").count()),
);
// addresses
await write.click();
await page.locator("[name=to]").pressSequentially("an", { delay: 40 });
await page.locator(".people-list:visible .opt").first().waitFor();
console.log("people:", (await page.locator(".people-list:visible").innerText()).replace(/\n+/g, " | "));
await shot("to");
await page.keyboard.press("Enter");
const to = await page.inputValue("[name=to]");
ok("Enter picks", /@.*, $/.test(to), to);
await page.keyboard.type("zzz");
await page.waitForTimeout(200);
ok("no match, no list", !(await page.locator(".people-list:visible").count()));
await page.fill("[name=to]", "ola@x.example");
await page.fill("[name=subject]", "Trip");
await page.locator("[name=text]").focus();
await page.keyboard.type("Hello");
ok("text goes before the signature", (await text()).startsWith("Hello\n\n-- \n"), await text());
// undo send
await btn("Send").click();
await toast("Sending");
await shot("undo");
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await toast("Not sent");
ok(
  "undo brings the mail back",
  (await text()).startsWith("Hello") && (await page.inputValue("[name=subject]")) === "Trip",
);
await btn("Close").click();
await page.locator("dialog.box").waitFor();
ok("it still asks to save", true);
await page.locator("dialog.box").getByRole("button", { name: "Keep writing" }).last().click();
await page.setInputFiles("#draft input[type=file]", {
  name: "plan.pdf",
  mimeType: "application/pdf",
  buffer: Buffer.alloc(3000, 7),
});
await btn("Send").click();
await toast("Sending");
await page.locator("#toast", { hasText: /^Sent/ }).waitFor();
await write.click();
await page.locator("[name=to]").pressSequentially("ola");
await page.locator(".people-list:visible .opt", { hasText: "ola@x.example" }).waitFor();
ok("knows people that you wrote to", true);
await page.keyboard.press("Escape");
ok("Escape closes only the list", (await page.locator("form.compose").count()) === 1);
await page.fill("[name=to]", "x@bad.example");
await page.fill("[name=text]", "y");
await btn("Send").click();
await toast("Not sent");
ok("a failed mail comes back", (await page.inputValue("[name=to]")) === "x@bad.example");
await btn("Discard").click();
await page.locator("dialog.box").getByRole("button", { name: "Discard", exact: true }).click();
await page.waitForTimeout(300);
// forward and print
await goTo("sent");
await page.locator(".row.mail", { hasText: "Trip" }).first().click();
await btn("Forward").waitFor();
await shot("mail");
await btn("Forward").click();
await page.locator("form.compose").waitFor();
const done = await text();
console.log(done);
ok("forward has head and text", /Forwarded message[\s\S]*Trip[\s\S]*Hello/.test(done));
ok("subject", (await page.inputValue("[name=subject]")) === "Fwd: Trip");
ok("file comes along", /plan\.pdf/.test(await page.locator(".attached").innerText()));
await shot("fwd");
await page.fill("[name=to]", "eva@x.example");
await btn("Send").click();
await page.locator("#toast", { hasText: /^Sent/ }).waitFor();
await goTo("g/6");
await goTo("sent");
await page.locator(".row.mail", { hasText: "Fwd: Trip" }).first().click();
await page.locator("#read .files .file").first().waitFor();
ok("forwarded file arrived", /plan\.pdf/.test(await page.locator("#read .files").innerText()));
const [pop] = await Promise.all([context.waitForEvent("page"), btn("Print").click()]);
await pop.waitForLoadState();
await pop.waitForTimeout(300);
ok("print starts", (await pop.evaluate(() => document.documentElement.dataset.printed)) === "yes");
console.log((await pop.locator(".sheaf-head").innerText()).replace(/\n/g, " | "));
await pop.setViewportSize({ width: 800, height: 700 });
await pop.screenshot({ path: folder + "/o/b-print.png" });
await pop.close();
await goTo("g/1");
await page.locator("#list .row").first().click();
await page.waitForTimeout(500);
if (await page.locator("#list .row.mail").count()) await page.locator("#list .row.mail").first().click();
await page.waitForTimeout(600);
ok("suspicious mail: no forward, no print", !(await btn("Forward").count()) && !(await btn("Print").count()));
await browser.close();
