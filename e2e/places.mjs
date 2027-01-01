import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 900 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, h);
  await p.waitForTimeout(500);
};
const side = (n) => p.locator(`#side a.nav[title="${n}"]`);
const names = () => p.locator("#side a.nav .name").allInnerTexts();
const toast = (s) => p.locator("#toast", { hasText: s }).waitFor();
await p.goto(url);
await toast("new");
await p.locator("#hint button").click();
await p.waitForTimeout(300);
const first = await names();
console.log(first.join("|"));
ok(
  "Sent and Drafts on; Archive, Trash, Folders off",
  first.includes("Sent") &&
    first.includes("Drafts") &&
    !first.includes("Archive") &&
    !first.includes("Trash") &&
    !(await p.locator(".folders-all").count()),
);
ok(
  "next to Whole inbox, Spam before",
  first.indexOf("Spam") < first.indexOf("Whole inbox") && first.indexOf("Whole inbox") < first.indexOf("Sent"),
);
const from = async (acc, subj) => {
  await p.locator("#new").getByRole("button", { name: "Write" }).click();
  await p.locator("form.compose").waitFor();
  if (acc) {
    await p.locator("#draft .bar .select, #draft .bar [aria-haspopup=listbox]").first().click();
    await p.getByRole("option", { name: new RegExp(acc, "i") }).click();
  }
  await p.fill("[name=to]", "ola@x.example");
  await p.fill("[name=subject]", subj);
  await p.fill("[name=text]", "hi");
};
await from("", "From work");
await p.locator("#desk").getByRole("button", { name: "Send", exact: true }).click();
await p.locator("#toast", { hasText: /^Sent/ }).waitFor();
await from("private", "From private");
await p.locator("#desk").getByRole("button", { name: "Send", exact: true }).click();
await toast("Sending");
await p.locator("#toast", { hasText: /^Sent/ }).waitFor();
await side("Sent").click();
await p.locator("#list .row.mail", { hasText: "From private" }).waitFor();
const t = await p.locator("#list").innerText();
ok("one list for both accounts", /From work/.test(t) && /Work/.test(t) && /Private/.test(t), t);
ok("line is marked", (await side("Sent").getAttribute("aria-current")) === "page");
await p.screenshot({ path: S + "/pl1.png" });
await p.locator("#list .row.mail", { hasText: "From private" }).click();
await p.locator('#read[data-stamp*=",html,"], #read[data-stamp*=",text,"]').waitFor();
ok("Send similar", (await p.locator("#desk").getByRole("button", { name: "Send similar" }).count()) === 1);
await from("private", "Unfinished");
await p.locator("#desk").getByRole("button", { name: "Close", exact: true }).click();
await p.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
await side("Drafts").click();
await p.locator("#list .row.mail", { hasText: "Unfinished" }).click();
await p.locator("form.compose").waitFor();
ok("a draft opens for writing", (await p.inputValue("[name=subject]")) === "Unfinished");
await p.locator("#desk").getByRole("button", { name: "Close", exact: true }).click();
await go("inbox");
await p.locator("#list .row .tick").first().click();
await p.locator("#list > .bar").getByRole("button", { name: "Archive", exact: true }).click();
await p.waitForTimeout(3500);
await p
  .locator("#toast button")
  .last()
  .click()
  .catch(() => {});
await p.locator("#status").click();
await p.waitForTimeout(2500);
await go("settings/layout");
const sw = (l) => p.locator(`#list [data-line="${l}"]`);
ok("a switch for each line", (await p.locator("#list [data-line]").count()) === 9);
for (const l of ["archive", "trash", "folders"]) {
  ok(l + " is off", (await sw(l).getAttribute("aria-checked")) === "false");
  await sw(l).click();
  await p.waitForTimeout(150);
}
ok(
  "all three show",
  (await side("Archive").count()) === 1 &&
    (await side("Trash").count()) === 1 &&
    (await p.locator(".folders-all").count()) === 1,
);
ok("focus stays", await sw("folders").evaluate((e) => e === document.activeElement));
await p.screenshot({ path: S + "/pl2.png" });
await p.locator(".folders-all > summary").click();
for (const d of await p.locator("#side details.tree summary").all()) await d.click();
ok(
  "folders hold only own folders",
  (await p.locator("#side .tree a.nav").count()) === (await p.locator("#side .own").count()),
);
await go("archive");
await p.locator("#list .row.mail").first().waitFor();
await p.locator("#list .row.mail").first().click({ button: "right" });
ok("Archive can go back to the inbox", (await p.getByRole("menuitem").allInnerTexts()).includes("Move to inbox"));
await p.keyboard.press("Escape");
await go("settings/layout");
for (const l of ["inbox", "unread", "starred", "sent", "drafts", "archive", "trash", "unsub", "folders"])
  if ((await sw(l).getAttribute("aria-checked")) === "true") {
    await sw(l).click();
    await p.waitForTimeout(100);
  }
console.log((await names()).join("|"));
await p.reload();
await side("Patterns").waitFor();
await p.waitForTimeout(400);
const end = await names();
ok("only the groups stay, also after a reload", end.at(-1) === "Spam" && !end.includes("Sent"), end.join("|"));
await p.screenshot({ path: S + "/pl3.png" });
await b.close();
