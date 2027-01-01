import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 760 } });
page.setDefaultTimeout(20000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (event) => ok("page error " + event.stack, false));
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await page.locator("#hint button").click();
const readState = () => page.evaluate(async () => (await fetch("api/state")).json());
const post = (path, body) =>
  page.evaluate(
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
const state = await readState();
const oneRow = state.rows.filter((otherRow) => otherRow.group === 3)[1];
const done = state.accounts[0].folders.filter((oneFolder) => !oneFolder.role)[0];
console.log(oneRow.sender, oneRow.pattern);
console.log(
  await post("pattern/make", { Sender: oneRow.sender, Pattern: oneRow.pattern, Action: "archive" }),
  await post("sweep/make", { Field: "domain", Sender: "x@prize.example", Name: "", Pattern: "**" }),
);
await page.reload();
await page.waitForTimeout(700);
await page.evaluate(() => {
  location.hash = "rules";
});
const row = (text) => page.locator("#list .row", { hasText: text });
const edit = async (text) => {
  await row(text).first().getByRole("button", { name: "Edit" }).click();
  await page.locator("#read h1", { hasText: "Edit rule" }).waitFor();
};
const save = page.locator("#read").getByRole("button", { name: "Save" });
const pat = page.locator("#read .mono");
const closed = () => page.locator("#read").waitFor({ state: "hidden" });
await row(oneRow.sender).first().waitFor();
await edit(oneRow.sender);
ok("pattern is filled in", (await pat.inputValue()) === oneRow.pattern);
await page.locator("#read .seen .pattern").waitFor();
await page.screenshot({ path: folder + "/redit1.png" });
await pat.fill("? *");
await page.locator("#read .count", { hasText: "Keep at least one word" }).waitFor();
ok("a bad pattern cannot be saved", await save.isDisabled());
await pat.fill("Order 1234 shipped");
await page.locator("#read .puts button").nth(2).click();
await page.locator("#read .seen .hole").nth(1).waitFor();
ok("add", (await pat.inputValue()) === "Order 1234 shipped **" && !(await save.isDisabled()));
await page.locator('#read [data-value="group"]').click();
await page.waitForTimeout(200);
ok("group", (await page.locator("#read .select").count()) === 1);
await save.click();
await closed();
const one = (await readState()).rules.find((otherRow) => otherRow.sender === oneRow.sender);
ok("saved", one.pattern === "order * shipped **" && one.action === "group:HR");
console.log(JSON.stringify(one));

await edit("prize.example");
await page.locator("#read input.field").first().fill("other.example");
await pat.fill("win **");
await page.waitForTimeout(300);
await page.screenshot({ path: folder + "/redit2.png" });
await save.click();
await closed();
ok(
  "delete rule",
  JSON.stringify((await readState()).sweeps.map((word) => [word.value, word.pattern])) ===
    '[["other.example","win **"]]',
);
// change the type: folder -> spam -> back, folder -> group, delete -> folder, pattern -> folder
const act = async (value) => {
  await page.locator(`#read [data-value="${value}"]`).click();
  await page.waitForTimeout(250);
};
const find = (i) => page.locator("#read input.field").nth(i).inputValue();
// a new rule: every action has a sender and a pattern
await page.getByRole("button", { name: "New rule" }).click();
await page.locator("#read input.field").first().fill("nobody@y.example");
for (const value of ["archive", "spam", "delete", "keep"]) {
  await act(value);
  ok("new " + value, (await find(0)) === "nobody@y.example" && (await pat.inputValue()) === "**");
}
await act("group");
ok("new group", (await find(0)) === "nobody@y.example");
await page.locator("#read").getByRole("button", { name: "Close" }).click();
await page.setViewportSize({ width: 420, height: 800 });
await edit("other.example");
await page.waitForTimeout(200);
ok(
  "no side scroll",
  await page.evaluate(() => {
    const node = document.querySelector("#read");
    return node.scrollWidth <= node.clientWidth + 1 && document.documentElement.scrollWidth <= innerWidth;
  }),
);
await page.screenshot({ path: folder + "/redit3.png" });
await browser.close();
