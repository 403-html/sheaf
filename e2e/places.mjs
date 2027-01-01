import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(500);
};
const side = (name) => page.locator(`#side a.nav[title="${name}"]`);
const names = () => page.locator("#side a.nav .name").allInnerTexts();
const toast = (wanted) => page.locator("#toast", { hasText: wanted }).waitFor();
await page.goto(url);
await toast("new");
await page.locator("#hint button").click();
await page.waitForTimeout(300);
const first = await names();
console.log(first.join("|"));
ok(
  "Sent and Drafts on; Archive, Trash, Folders off",
  first.includes("Sent") &&
    first.includes("Drafts") &&
    !first.includes("Archive") &&
    !first.includes("Trash") &&
    !(await page.locator(".folders-all").count()),
);
ok(
  "next to Whole inbox, Spam before",
  first.indexOf("Spam") < first.indexOf("Whole inbox") && first.indexOf("Whole inbox") < first.indexOf("Sent"),
);
const from = async (acc, subj) => {
  await page.locator("#new").getByRole("button", { name: "Write" }).click();
  await page.locator("form.compose").waitFor();
  if (acc) {
    await page.locator("#draft .bar .select, #draft .bar [aria-haspopup=listbox]").first().click();
    await page.getByRole("option", { name: new RegExp(acc, "i") }).click();
  }
  await page.fill("[name=to]", "ola@x.example");
  await page.fill("[name=subject]", subj);
  await page.fill("[name=text]", "hi");
};
await from("", "From work");
await page.locator("#desk").getByRole("button", { name: "Send", exact: true }).click();
await page.locator("#toast", { hasText: /^Sent/ }).waitFor();
await from("private", "From private");
await page.locator("#desk").getByRole("button", { name: "Send", exact: true }).click();
await toast("Sending");
await page.locator("#toast", { hasText: /^Sent/ }).waitFor();
await side("Sent").click();
await page.locator("#list .row.mail", { hasText: "From private" }).waitFor();
const text = await page.locator("#list").innerText();
ok("one list for both accounts", /From work/.test(text) && /Work/.test(text) && /Private/.test(text), text);
ok("line is marked", (await side("Sent").getAttribute("aria-current")) === "page");
await page.screenshot({ path: folder + "/pl1.png" });
await page.locator("#list .row.mail", { hasText: "From private" }).click();
await page.locator('#read[data-stamp*=",html,"], #read[data-stamp*=",text,"]').waitFor();
ok("Send similar", (await page.locator("#desk").getByRole("button", { name: "Send similar" }).count()) === 1);
await from("private", "Unfinished");
await page.locator("#desk").getByRole("button", { name: "Close", exact: true }).click();
await page.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
await side("Drafts").click();
await page.locator("#list .row.mail", { hasText: "Unfinished" }).click();
await page.locator("form.compose").waitFor();
ok("a draft opens for writing", (await page.inputValue("[name=subject]")) === "Unfinished");
await page.locator("#desk").getByRole("button", { name: "Close", exact: true }).click();
await goTo("inbox");
await page.locator("#list .row .tick").first().click();
await page.locator("#list > .bar").getByRole("button", { name: "Archive", exact: true }).click();
await page.waitForTimeout(3500);
await page
  .locator("#toast button")
  .last()
  .click()
  .catch(() => {});
await page.locator("#status").click();
await page.waitForTimeout(2500);
await goTo("settings/layout");
const findSwitch = (line) => page.locator(`#list [data-line="${line}"]`);
ok("a switch for each line", (await page.locator("#list [data-line]").count()) === 9);
for (const line of ["archive", "trash", "folders"]) {
  ok(line + " is off", (await findSwitch(line).getAttribute("aria-checked")) === "false");
  await findSwitch(line).click();
  await page.waitForTimeout(150);
}
ok(
  "all three show",
  (await side("Archive").count()) === 1 &&
    (await side("Trash").count()) === 1 &&
    (await page.locator(".folders-all").count()) === 1,
);
ok("focus stays", await findSwitch("folders").evaluate((node) => node === document.activeElement));
await page.screenshot({ path: folder + "/pl2.png" });
await page.locator(".folders-all > summary").click();
for (const data of await page.locator("#side details.tree summary").all()) await data.click();
ok(
  "folders hold only own folders",
  (await page.locator("#side .tree a.nav").count()) === (await page.locator("#side .own").count()),
);
await goTo("archive");
await page.locator("#list .row.mail").first().waitFor();
await page.locator("#list .row.mail").first().click({ button: "right" });
ok("Archive can go back to the inbox", (await page.getByRole("menuitem").allInnerTexts()).includes("Move to inbox"));
await page.keyboard.press("Escape");
await goTo("settings/layout");
for (const line of ["inbox", "unread", "starred", "sent", "drafts", "archive", "trash", "unsub", "folders"])
  if ((await findSwitch(line).getAttribute("aria-checked")) === "true") {
    await findSwitch(line).click();
    await page.waitForTimeout(100);
  }
console.log((await names()).join("|"));
await page.reload();
await side("Patterns").waitFor();
await page.waitForTimeout(400);
const end = await names();
ok("only the groups stay, also after a reload", end.at(-1) === "Spam" && !end.includes("Sent"), end.join("|"));
await page.screenshot({ path: folder + "/pl3.png" });
await browser.close();
