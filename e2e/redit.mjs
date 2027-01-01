import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 760 } });
p.setDefaultTimeout(20000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.stack, false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
const st = () => p.evaluate(async () => (await fetch("api/state")).json()),
  post = (path, body) =>
    p.evaluate(
      async ([path, body]) =>
        (
          await fetch("api/" + path, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(body),
          })
        ).status,
      [path, body],
    );
const s = await st(),
  r = s.rows.filter((r) => r.group === 3)[1],
  f = s.accounts[0].folders.filter((f) => !f.role)[0];
console.log(r.sender, r.pattern);
console.log(
  await post("pattern/make", { Sender: r.sender, Pattern: r.pattern, Action: "archive" }),
  await post("sweep/make", { Field: "domain", Sender: "x@prize.example", Name: "", Pattern: "**" }),
);
await p.reload();
await p.waitForTimeout(700);
await p.evaluate(() => {
  location.hash = "rules";
});
const row = (t) => p.locator("#list .row", { hasText: t }),
  edit = async (t) => {
    await row(t).first().getByRole("button", { name: "Edit" }).click();
    await p.locator("#read h1", { hasText: "Edit rule" }).waitFor();
  },
  save = p.locator("#read").getByRole("button", { name: "Save" }),
  pat = p.locator("#read .mono"),
  closed = () => p.locator("#read").waitFor({ state: "hidden" });
await row(r.sender).first().waitFor();
await edit(r.sender);
ok("pattern is filled in", (await pat.inputValue()) === r.pattern);
await p.locator("#read .seen .pattern").waitFor();
await p.screenshot({ path: S + "/redit1.png" });
await pat.fill("? *");
await p.locator("#read .count", { hasText: "Keep at least one word" }).waitFor();
ok("a bad pattern cannot be saved", await save.isDisabled());
await pat.fill("Order 1234 shipped");
await p.locator("#read .puts button").nth(2).click();
await p.locator("#read .seen .hole").nth(1).waitFor();
ok("add", (await pat.inputValue()) === "Order 1234 shipped **" && !(await save.isDisabled()));
await p.locator('#read [data-value="group"]').click();
await p.waitForTimeout(200);
ok("group", (await p.locator("#read .select").count()) === 1);
await save.click();
await closed();
let x = (await st()).rules.find((y) => y.sender === r.sender);
ok("saved", x.pattern === "order * shipped **" && x.action === "group:HR");
console.log(JSON.stringify(x));

await edit("prize.example");
await p.locator("#read input.field").first().fill("other.example");
await pat.fill("win **");
await p.waitForTimeout(300);
await p.screenshot({ path: S + "/redit2.png" });
await save.click();
await closed();
ok(
  "delete rule",
  JSON.stringify((await st()).sweeps.map((w) => [w.value, w.pattern])) === '[["other.example","win **"]]',
);
// change the type: folder -> spam -> back, folder -> group, delete -> folder, pattern -> folder
const act = async (v) => {
    await p.locator(`#read [data-value="${v}"]`).click();
    await p.waitForTimeout(250);
  },
  f0 = (i) => p.locator("#read input.field").nth(i).inputValue();
// a new rule: every action has a sender and a pattern
await p.getByRole("button", { name: "New rule" }).click();
await p.locator("#read input.field").first().fill("nobody@y.example");
for (const v of ["archive", "spam", "delete", "keep"]) {
  await act(v);
  ok("new " + v, (await f0(0)) === "nobody@y.example" && (await pat.inputValue()) === "**");
}
await act("group");
ok("new group", (await f0(0)) === "nobody@y.example");
await p.locator("#read").getByRole("button", { name: "Close" }).click();
await p.setViewportSize({ width: 420, height: 800 });
await edit("other.example");
await p.waitForTimeout(200);
ok(
  "no side scroll",
  await p.evaluate(() => {
    const r = document.querySelector("#read");
    return r.scrollWidth <= r.clientWidth + 1 && document.documentElement.scrollWidth <= innerWidth;
  }),
);
await p.screenshot({ path: S + "/redit3.png" });
await b.close();
