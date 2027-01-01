// Export and import of settings, groups and rules in a .sheaf file.
import { chromium } from "playwright";
import files from "fs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 860 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const post = (address, oneData) =>
  page.evaluate(
    async ([oneAddress, value]) =>
      (
        await fetch("/api/" + oneAddress, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(value),
        })
      ).status,
    [address, oneData],
  );
const state = () => page.evaluate(async () => (await fetch("/api/state")).json());
const box = page.locator("dialog.box");
const tab = async () => {
  await page.evaluate(() => {
    location.hash = encodeURIComponent("settings/transfer");
  });
  await page.getByRole("button", { name: "Export", exact: true }).waitFor();
};
const give = async (option) => {
  await page.locator("#list input[type=file]").setInputFiles({
    name: "x.sheaf",
    mimeType: "",
    buffer: Buffer.from(typeof option === "string" ? option : JSON.stringify(option)),
  });
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await post("pref", { Name: "intro", Value: "2" });
await post("group/save", { Title: "Parcels", Icon: "g-package" });
await page.reload();
await page.locator("#list .row").first().waitFor();
await tab();
await page.screenshot({ path: folder + "/transfer1.png" });
const [file] = await Promise.all([
  page.waitForEvent("download"),
  page.getByRole("button", { name: "Export", exact: true }).click(),
]);
ok("name of the file", /^Sheaf \d{4}-\d\d-\d\d\.sheaf$/.test(file.suggestedFilename()), file.suggestedFilename());
const text = files.readFileSync(await file.path(), "utf8");
const data = JSON.parse(text);
ok(
  "has the group, no accounts",
  data.groups.own1.title === "Parcels" && !/demo|127\.0\.0\.1|private/i.test(text),
  text.slice(0, 500),
);
await give(text);
await box.waitFor();
ok("the same file changes nothing", /Nothing new/.test(await box.innerText()), await box.innerText());
await box.getByRole("button", { name: "Cancel" }).click();
await give("hello");
await page.locator("#toast", { hasText: "not a Sheaf file" }).waitFor();
await give({
  sheaf: 1,
  settings: { look: '{"theme":"light"}' },
  groups: { own1: { title: "Trips", icon: "g-plane" }, Suspicious: { except: ["safe.example"] } },
  rules: [
    { sender: "a@x.example", pattern: "order #", action: "group:own1" },
    { sender: "a@x.example", pattern: "win **", action: "spam" },
    { sender: "a@x.example", pattern: "x", action: "explode" },
  ],
});
await box.waitFor();
let oneText = await box.innerText();
await page.screenshot({ path: folder + "/transfer2.png" });
ok(
  "shows the changes",
  /New groups: Trips/.test(oneText) &&
    /New rules: 2/.test(oneText) &&
    /rules for spam: 1/.test(oneText) &&
    /leaves them out: 1/.test(oneText) &&
    /Settings that change: 1/.test(oneText),
  oneText,
);
ok("warns about safe senders", /never warn you.*safe\.example/.test(oneText), oneText);
await box.locator('[data-part="Settings"]').uncheck();
await page.waitForTimeout(400);
oneText = await box.innerText();
ok("leaves a part out", !/Settings that change/.test(oneText), oneText);
await box.getByRole("button", { name: "Import", exact: true }).click();
await page.locator("#toast", { hasText: "Imported" }).waitFor();
const oneState = await state();
ok(
  "imported",
  oneState.rules.filter((row) => row.sender === "a@x.example").length === 2 &&
    oneState.builtins.some((one) => one.title === "Trips") &&
    !/light/.test(oneState.prefs.look ?? ""),
  JSON.stringify(oneState.rules),
);
await browser.close();
