import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const onePage = await browser.newPage({ viewport: { width: 1400, height: 1000 } });
onePage.setDefaultTimeout(20000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
onePage.on("pageerror", (error) => ok("page error " + error.message, false));
const page = async () => {
  await onePage.evaluate(() => {
    location.hash = "g%2F3";
  });
  await onePage.waitForTimeout(250);
  await onePage.evaluate(() => {
    location.hash = "settings%2Faccounts";
  });
  await onePage.locator("#boxes .select").waitFor();
};
const part = onePage.locator("#read");
const readState = () => onePage.evaluate(async () => (await fetch("api/state")).json());
const toast = (text) => onePage.locator("#toast", { hasText: text }).waitFor();
const acc = async (name) => (await readState()).accounts.find((first) => first.id === name);
const btn = (name) => part.getByRole("button", { name: name, exact: true });
await onePage.goto(url);
await onePage.locator("#toast", { hasText: "new" }).waitFor();
await onePage.locator("#hint button").click();
await page();
const id = (await readState()).accounts[0].id;
ok("the first account is open", (await part.locator("h2").innerText()) === "Work");
ok("one row is marked", (await onePage.locator("button.account[aria-current]").count()) === 1);
await part.getByLabel("Name", { exact: true }).fill("Office");
await onePage.keyboard.press("Enter");
await toast("Saved");
ok(
  "renamed",
  (await acc(id)).name === "Office" &&
    (await onePage.locator("button.account").first().innerText()).includes("Office") &&
    (await part.locator("h2").innerText()) === "Office",
);
await part.getByLabel("Name", { exact: true }).fill("  ");
await onePage.keyboard.press("Enter");
ok("an empty name goes back", (await part.getByLabel("Name", { exact: true }).inputValue()) === "Office");
ok("save is off", await btn("Save").first().isDisabled());
await part.getByLabel("Your name").fill("New Me");
ok("save is on", await btn("Save").first().isEnabled());
await btn("Save").first().click();
await onePage.waitForFunction(() => document.querySelector("#read form .btn")?.disabled);
ok("sending saved", (await acc(id)).fromName === "New Me");
const port = (await acc(id)).smtpPort;
ok("port kept", port > 1000, port);
await part.locator("[name=smtpHost]").evaluate((node) => {
  node.value = "";
  node.dispatchEvent(new Event("input", { bubbles: true }));
});
await btn("Save").first().click();
ok("a missing server opens the part", await part.locator("form details").evaluate((node) => node.open));
await page();
await part.getByRole("button", { name: "Remove Spamverdacht" }).click();
await toast("Saved");
await onePage.waitForTimeout(400);
ok("spam folder removed", !(await acc(id)).spam.includes("Spamverdacht"), (await acc(id)).spam);
await part.locator("#boxes .plus").click();
const menu = onePage.locator("[role=menu]");
console.log("menu", (await menu.innerText()).replace(/\n/g, ","));
ok("no Sent in the menu", !/Sent|Drafts|Trash|INBOX/.test(await menu.innerText()));
await menu.getByText("Spamverdacht").click();
const start = Date.now();
while (!(await acc(id)).spam.includes("Spamverdacht") && Date.now() - start < 9000) await onePage.waitForTimeout(100);
ok("spam folder added", (await acc(id)).spam.includes("Spamverdacht"));
console.log("ms", Date.now() - start);
await onePage.waitForTimeout(1500);
await onePage.route("**/api/account/folders", (route) => route.fulfill({ status: 500, json: { error: "x" } }));
await part.getByRole("button", { name: "Remove Spamverdacht" }).click();
await onePage.locator("#toast.bad, #toast .bad, #toast", { hasText: "x" }).waitFor();
await onePage.waitForTimeout(500);
ok("a failed save comes back", (await part.locator(".token", { hasText: "Spamverdacht" }).count()) === 1);
await onePage.unroute("**/api/account/folders");
await part.locator("#boxes summary").click();
await part.locator("#boxes details .line [role=switch], #boxes details .line input").first().click();
await onePage.waitForTimeout(900);
ok("rules off", (await acc(id)).rulesOff !== "", (await acc(id)).rulesOff);
ok("the part stays open", await part.locator("#boxes details").evaluate((node) => node.open));
await onePage.screenshot({ path: folder + "/ad1.png" });
await part.getByRole("button", { name: "Remove", exact: true }).click();
const box = onePage.locator("dialog.box");
await box.waitFor();
ok("Cancel has the focus", await onePage.evaluate(() => document.activeElement.textContent === "Cancel"));
await onePage.keyboard.press("Enter");
await box.waitFor({ state: "detached" });
ok("cancel keeps it", (await readState()).accounts.length === 2);
await part.getByRole("button", { name: "Remove", exact: true }).click();
await box.getByRole("button", { name: "Remove account" }).click();
await toast("Removed");
ok("removed", (await readState()).accounts.length === 1 && (await onePage.locator("button.account").count()) === 1);
// The real form: the page thinks that this is no demo.
let sent;
await onePage.route("**/api/state", async (route) => {
  const state = await (await route.fetch()).json();
  state.demo = false;
  state.accounts[0].lastError =
    "the mail server closed the connection during the login. The app tries again at the next scan";
  await route.fulfill({ json: state });
});
await onePage.route("**/api/discover*", (route) =>
  route.fulfill({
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
await onePage.route("**/api/account/add", (route) => {
  sent = route.request().postDataJSON();
  return route.fulfill({ status: 500, json: { error: "no" } });
});
await onePage.reload();
await page();
await onePage.waitForTimeout(400);
await onePage.screenshot({ path: folder + "/ad2.png" });
await onePage.locator("#list").getByRole("button", { name: "Add account" }).click();
await onePage.waitForTimeout(200);
ok("address has the focus", await onePage.evaluate(() => document.activeElement.name === "fromAddr"));
await onePage.screenshot({ path: folder + "/ad3.png" });
await onePage.keyboard.type("me@example.com");
await part.locator("[name=password]").fill("test");
await part.locator("[name=name]").fill("Mine");
await onePage.waitForTimeout(400);
ok("servers stay closed", !(await part.locator("form details").evaluate((node) => node.open)));
await part.locator("form > .btn, form > button").click();
await onePage.waitForTimeout(600);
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
ok("the button is back", await part.locator("form > button").isEnabled());
await part.locator("form summary").click();
await onePage.screenshot({ path: folder + "/ad4.png" });
await Promise.all(
  browser
    .contexts()
    .flatMap((onePart) => [onePart, ...onePart.pages()])
    .map((one) => one.unrouteAll({ behavior: "ignoreErrors" })),
);
await browser.close();
