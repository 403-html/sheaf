// Export and import of settings, groups and rules in a .sheaf file.
import { chromium } from "playwright";
import fs from "fs";
const [S, url] = process.argv.slice(2),
  b = await chromium.launch(),
  p = await b.newPage({ viewport: { width: 1200, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const post = (u, d) =>
    p.evaluate(
      async ([u, d]) =>
        (
          await fetch("/api/" + u, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(d),
          })
        ).status,
      [u, d],
    ),
  state = () => p.evaluate(async () => (await fetch("/api/state")).json());
const box = p.locator("dialog.box"),
  tab = async () => {
    await p.evaluate(() => {
      location.hash = encodeURIComponent("settings/transfer");
    });
    await p.getByRole("button", { name: "Export", exact: true }).waitFor();
  },
  give = async (o) => {
    await p.locator("#list input[type=file]").setInputFiles({
      name: "x.sheaf",
      mimeType: "",
      buffer: Buffer.from(typeof o === "string" ? o : JSON.stringify(o)),
    });
  };
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await post("pref", { Name: "intro", Value: "2" });
await post("group/save", { Title: "Parcels", Icon: "g-package" });
await p.reload();
await p.locator("#list .row").first().waitFor();
await tab();
await p.screenshot({ path: S + "/transfer1.png" });
const [file] = await Promise.all([
  p.waitForEvent("download"),
  p.getByRole("button", { name: "Export", exact: true }).click(),
]);
ok("name of the file", /^Sheaf \d{4}-\d\d-\d\d\.sheaf$/.test(file.suggestedFilename()), file.suggestedFilename());
const text = fs.readFileSync(await file.path(), "utf8"),
  data = JSON.parse(text);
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
await p.locator("#toast", { hasText: "not a Sheaf file" }).waitFor();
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
let t = await box.innerText();
await p.screenshot({ path: S + "/transfer2.png" });
ok(
  "shows the changes",
  /New groups: Trips/.test(t) &&
    /New rules: 2/.test(t) &&
    /rules for spam: 1/.test(t) &&
    /leaves them out: 1/.test(t) &&
    /Settings that change: 1/.test(t),
  t,
);
ok("warns about safe senders", /never warn you.*safe\.example/.test(t), t);
await box.locator('[data-part="Settings"]').uncheck();
await p.waitForTimeout(400);
t = await box.innerText();
ok("leaves a part out", !/Settings that change/.test(t), t);
await box.getByRole("button", { name: "Import", exact: true }).click();
await p.locator("#toast", { hasText: "Imported" }).waitFor();
const st = await state();
ok(
  "imported",
  st.rules.filter((r) => r.sender === "a@x.example").length === 2 &&
    st.builtins.some((x) => x.title === "Trips") &&
    !/light/.test(st.prefs.look ?? ""),
  JSON.stringify(st.rules),
);
await b.close();
