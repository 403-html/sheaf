import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 1000 } });
p.setDefaultTimeout(20000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const page = async () => {
    await p.evaluate(() => {
      location.hash = "g%2F3";
    });
    await p.waitForTimeout(250);
    await p.evaluate(() => {
      location.hash = "settings%2Faccounts";
    });
    await p.locator("#boxes .select").waitFor();
  },
  R = p.locator("#read"),
  st = () => p.evaluate(async () => (await fetch("api/state")).json());
const toast = (t) => p.locator("#toast", { hasText: t }).waitFor(),
  acc = async (n) => (await st()).accounts.find((a) => a.id === n),
  btn = (n) => R.getByRole("button", { name: n, exact: true });
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await page();
const id = (await st()).accounts[0].id;
ok("the first account is open", (await R.locator("h2").innerText()) === "Work");
ok("one row is marked", (await p.locator("button.account[aria-current]").count()) === 1);
await R.getByLabel("Name", { exact: true }).fill("Office");
await p.keyboard.press("Enter");
await toast("Saved");
ok(
  "renamed",
  (await acc(id)).name === "Office" &&
    (await p.locator("button.account").first().innerText()).includes("Office") &&
    (await R.locator("h2").innerText()) === "Office",
);
await R.getByLabel("Name", { exact: true }).fill("  ");
await p.keyboard.press("Enter");
ok("an empty name goes back", (await R.getByLabel("Name", { exact: true }).inputValue()) === "Office");
ok("save is off", await btn("Save").first().isDisabled());
await R.getByLabel("Your name").fill("New Me");
ok("save is on", await btn("Save").first().isEnabled());
await btn("Save").first().click();
await p.waitForFunction(() => document.querySelector("#read form .btn")?.disabled);
ok("sending saved", (await acc(id)).fromName === "New Me");
const port = (await acc(id)).smtpPort;
ok("port kept", port > 1000, port);
await R.locator("[name=smtpHost]").evaluate((e) => {
  e.value = "";
  e.dispatchEvent(new Event("input", { bubbles: true }));
});
await btn("Save").first().click();
ok("a missing server opens the part", await R.locator("form details").evaluate((e) => e.open));
await page();
await R.getByRole("button", { name: "Remove Spamverdacht" }).click();
await toast("Saved");
await p.waitForTimeout(400);
ok("spam folder removed", !(await acc(id)).spam.includes("Spamverdacht"), (await acc(id)).spam);
await R.locator("#boxes .plus").click();
const menu = p.locator("[role=menu]");
console.log("menu", (await menu.innerText()).replace(/\n/g, ","));
ok("no Sent in the menu", !/Sent|Drafts|Trash|INBOX/.test(await menu.innerText()));
await menu.getByText("Spamverdacht").click();
let t0 = Date.now();
while (!(await acc(id)).spam.includes("Spamverdacht") && Date.now() - t0 < 9000) await p.waitForTimeout(100);
ok("spam folder added", (await acc(id)).spam.includes("Spamverdacht"));
console.log("ms", Date.now() - t0);
await p.waitForTimeout(1500);
await p.route("**/api/account/folders", (r) => r.fulfill({ status: 500, json: { error: "x" } }));
await R.getByRole("button", { name: "Remove Spamverdacht" }).click();
await p.locator("#toast.bad, #toast .bad, #toast", { hasText: "x" }).waitFor();
await p.waitForTimeout(500);
ok("a failed save comes back", (await R.locator(".token", { hasText: "Spamverdacht" }).count()) === 1);
await p.unroute("**/api/account/folders");
await R.locator("#boxes summary").click();
await R.locator("#boxes details .line [role=switch], #boxes details .line input").first().click();
await p.waitForTimeout(900);
ok("rules off", (await acc(id)).rulesOff !== "", (await acc(id)).rulesOff);
ok("the part stays open", await R.locator("#boxes details").evaluate((e) => e.open));
await p.screenshot({ path: S + "/ad1.png" });
await R.getByRole("button", { name: "Remove", exact: true }).click();
const box = p.locator("dialog.box");
await box.waitFor();
ok("Cancel has the focus", await p.evaluate(() => document.activeElement.textContent === "Cancel"));
await p.keyboard.press("Enter");
await box.waitFor({ state: "detached" });
ok("cancel keeps it", (await st()).accounts.length === 2);
await R.getByRole("button", { name: "Remove", exact: true }).click();
await box.getByRole("button", { name: "Remove account" }).click();
await toast("Removed");
ok("removed", (await st()).accounts.length === 1 && (await p.locator("button.account").count()) === 1);
// The real form: the page thinks that this is no demo.
let sent;
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  s.demo = false;
  s.accounts[0].lastError =
    "the mail server closed the connection during the login. The app tries again at the next scan";
  await r.fulfill({ json: s });
});
await p.route("**/api/discover*", (r) =>
  r.fulfill({
    json: {
      username: "me@example.com",
      host: "imap.example.com",
      port: 993,
      security: "tls",
      smtpHost: "smtp.example.com",
      smtpPort: 587,
      smtpSecurity: "starttls",
      source: "provider",
    },
  }),
);
await p.route("**/api/account/add", (r) => {
  sent = r.request().postDataJSON();
  return r.fulfill({ status: 500, json: { error: "no" } });
});
await p.reload();
await page();
await p.waitForTimeout(400);
await p.screenshot({ path: S + "/ad2.png" });
await p.locator("#list").getByRole("button", { name: "Add account" }).click();
await p.waitForTimeout(200);
ok("address has the focus", await p.evaluate(() => document.activeElement.name === "fromAddr"));
await p.screenshot({ path: S + "/ad3.png" });
await p.keyboard.type("me@example.com");
await R.locator("[name=password]").fill("test");
await R.locator("[name=name]").fill("Mine");
await p.waitForTimeout(400);
ok("servers stay closed", !(await R.locator("form details").evaluate((e) => e.open)));
await R.locator("form > .btn, form > button").click();
await p.waitForTimeout(600);
ok(
  "the form sends all fields",
  sent?.host === "imap.example.com" &&
    sent.port === 993 &&
    sent.smtpPort === 587 &&
    sent.smtpSecurity === "starttls" &&
    sent.username === "me@example.com" &&
    sent.name === "Mine",
  JSON.stringify({ ...sent, password: "" }),
);
ok("the button is back", await R.locator("form > button").isEnabled());
await R.locator("form summary").click();
await p.screenshot({ path: S + "/ad4.png" });
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
