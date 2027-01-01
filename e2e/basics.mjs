import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const c = await b.newContext({ viewport: { width: 1440, height: 900 } });
await c.addInitScript(() => {
  window.print = () => {
    document.documentElement.dataset.printed = "yes";
  };
});
const p = await c.newPage();
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const toast = (s) => p.locator("#toast", { hasText: s }).waitFor();
const btn = (n) => p.locator("#desk").getByRole("button", { name: n, exact: true });
const text = () => p.inputValue("[name=text]");
const shot = (n) => p.screenshot({ path: `${S}/o/b-${n}.png` });
await p.goto(url);
await toast("new");
await p.evaluate(() =>
  fetch("/api/pref", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"Name":"intro","Value":"2"}',
  }),
);
await p.reload();
await p.locator("#list .row").first().waitFor();
// signature
await go("settings/accounts");
await p.locator("#list .row, #list button", { hasText: "Work" }).first().click();
const sig = p.locator("#read textarea");
await sig.waitFor();
await sig.fill("Alex Doe\nAcme");
await sig.scrollIntoViewIfNeeded();
await shot("sign");
await p
  .locator("#read form", { has: p.locator("textarea") })
  .getByRole("button", { name: "Save" })
  .click();
await toast("Saved");
await go("g/6");
const write = p.locator("#new").getByRole("button", { name: "Write" });
await write.click();
await p.locator("form.compose").waitFor();
ok("signature in a new mail", (await text()) === "\n\n-- \nAlex Doe\nAcme", JSON.stringify(await text()));
await p.locator("#draft .select, #draft [aria-haspopup=listbox]").first().click();
await p
  .getByRole("option", { name: /private|me@/i })
  .last()
  .click();
await p.waitForTimeout(200);
console.log("other account:", JSON.stringify(await text()));
await btn("Close").click();
await p.waitForTimeout(300);
ok(
  "only a signature closes without a question",
  (await p.locator("#draft").isHidden()) && !(await p.locator("dialog.box").count()),
);
// addresses
await write.click();
await p.locator("[name=to]").pressSequentially("an", { delay: 40 });
await p.locator(".people-list:visible .opt").first().waitFor();
console.log("people:", (await p.locator(".people-list:visible").innerText()).replace(/\n+/g, " | "));
await shot("to");
await p.keyboard.press("Enter");
const to = await p.inputValue("[name=to]");
ok("Enter picks", /@.*, $/.test(to), to);
await p.keyboard.type("zzz");
await p.waitForTimeout(200);
ok("no match, no list", !(await p.locator(".people-list:visible").count()));
await p.fill("[name=to]", "ola@x.example");
await p.fill("[name=subject]", "Trip");
await p.locator("[name=text]").focus();
await p.keyboard.type("Hello");
ok("text goes before the signature", (await text()).startsWith("Hello\n\n-- \n"), await text());
// undo send
await btn("Send").click();
await toast("Sending");
await shot("undo");
await p.locator("#toast").getByRole("button", { name: "Undo" }).click();
await toast("Not sent");
ok(
  "undo brings the mail back",
  (await text()).startsWith("Hello") && (await p.inputValue("[name=subject]")) === "Trip",
);
await btn("Close").click();
await p.locator("dialog.box").waitFor();
ok("it still asks to save", true);
await p.locator("dialog.box").getByRole("button", { name: "Keep writing" }).last().click();
await p.setInputFiles("#draft input[type=file]", {
  name: "plan.pdf",
  mimeType: "application/pdf",
  buffer: Buffer.alloc(3000, 7),
});
await btn("Send").click();
await toast("Sending");
await p.locator("#toast", { hasText: /^Sent/ }).waitFor();
await write.click();
await p.locator("[name=to]").pressSequentially("ola");
await p.locator(".people-list:visible .opt", { hasText: "ola@x.example" }).waitFor();
ok("knows people that you wrote to", true);
await p.keyboard.press("Escape");
ok("Escape closes only the list", (await p.locator("form.compose").count()) === 1);
await p.fill("[name=to]", "x@bad.example");
await p.fill("[name=text]", "y");
await btn("Send").click();
await toast("Not sent");
ok("a failed mail comes back", (await p.inputValue("[name=to]")) === "x@bad.example");
await btn("Discard").click();
await p.locator("dialog.box").getByRole("button", { name: "Discard", exact: true }).click();
await p.waitForTimeout(300);
// forward and print
await go("sent");
await p.locator(".row.mail", { hasText: "Trip" }).first().click();
await btn("Forward").waitFor();
await shot("mail");
await btn("Forward").click();
await p.locator("form.compose").waitFor();
const f = await text();
console.log(f);
ok("forward has head and text", /Forwarded message[\s\S]*Trip[\s\S]*Hello/.test(f));
ok("subject", (await p.inputValue("[name=subject]")) === "Fwd: Trip");
ok("file comes along", /plan\.pdf/.test(await p.locator(".attached").innerText()));
await shot("fwd");
await p.fill("[name=to]", "eva@x.example");
await btn("Send").click();
await p.locator("#toast", { hasText: /^Sent/ }).waitFor();
await go("g/6");
await go("sent");
await p.locator(".row.mail", { hasText: "Fwd: Trip" }).first().click();
await p.locator("#read .files .file").first().waitFor();
ok("forwarded file arrived", /plan\.pdf/.test(await p.locator("#read .files").innerText()));
const [pop] = await Promise.all([c.waitForEvent("page"), btn("Print").click()]);
await pop.waitForLoadState();
await pop.waitForTimeout(300);
ok("print starts", (await pop.evaluate(() => document.documentElement.dataset.printed)) === "yes");
console.log((await pop.locator(".sheaf-head").innerText()).replace(/\n/g, " | "));
await pop.setViewportSize({ width: 800, height: 700 });
await pop.screenshot({ path: S + "/o/b-print.png" });
await pop.close();
await go("g/1");
await p.locator("#list .row").first().click();
await p.waitForTimeout(500);
if (await p.locator("#list .row.mail").count()) await p.locator("#list .row.mail").first().click();
await p.waitForTimeout(600);
ok("suspicious mail: no forward, no print", !(await btn("Forward").count()) && !(await btn("Print").count()));
await b.close();
