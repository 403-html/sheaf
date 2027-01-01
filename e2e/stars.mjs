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
const until = async (v) => {
  for (let i = 0; i < 40 && (await num()) !== v; i++) await p.waitForTimeout(100);
  return (await num()) === v;
};
const go = async (h) => {
    await p.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await p.waitForTimeout(500);
  },
  hint = p.locator("#hint"),
  row = (i) => p.locator("#list .row.mail").nth(i),
  num = async () =>
    Number(
      await p
        .locator('#side a[href="#starred"] .num')
        .innerText()
        .catch(() => "0"),
    );
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
ok("first bubble", /Whole inbox/.test(await hint.innerText()));
await hint.getByRole("button", { name: "OK" }).click();
await p.waitForTimeout(200);
const n = await num();
ok("second bubble with the number", (await hint.innerText()).startsWith(`${n} starred mails`), await hint.innerText());
await p.screenshot({ path: S + "/st1.png" });
await hint.getByRole("button", { name: "Review" }).click();
await row(0).waitFor();
ok("opens the starred mail", (await p.url()).endsWith("#starred") && (await hint.isHidden()));
await p.reload();
await row(0).waitFor();
ok("bubble does not come back", await hint.isHidden());
await row(0).hover();
await row(0).getByRole("button", { name: "Remove star" }).click();
ok("the number goes down", await until(n - 1), `${n} ${await num()}`);
await go("inbox");
await p.waitForTimeout(300);
const subj = await p.locator("#list .row.mail:not(:has(.starred))").nth(3).innerText();
console.log(subj.replace(/\n/g, "|"));
const all = p.locator("#list .row.mail:not(:has(.starred))"),
  plain = { last: () => all.nth(3) };
await plain.last().hover();
ok("no way to add on a row", !(await plain.last().getByRole("button", { name: "Star", exact: true }).count()));
await plain.last().click({ button: "right" });
ok(
  "not in the menu",
  !(await p.getByRole("menuitem").allInnerTexts()).includes("Star") && (await p.getByRole("menuitem").count()) > 2,
);
await p.keyboard.press("Escape");
await plain.last().click();
await p.locator("#read .whom").waitFor();
ok("not in the open mail", !(await p.locator("#read").getByRole("button", { name: "Star", exact: true }).count()));
await p.keyboard.press("s");
await p.waitForTimeout(400);
ok("key s adds nothing", (await num()) === n - 1);
await go("settings/layout");
const sw = p.locator('#list [data-word="stars-new"]');
ok("switch is off", (await sw.getAttribute("aria-checked")) === "false");
await sw.click();
ok(
  "switch on, focus stays",
  (await sw.getAttribute("aria-checked")) === "true" && (await sw.evaluate((e) => e === document.activeElement)),
);
await sw.scrollIntoViewIfNeeded();
await p.screenshot({ path: S + "/st2.png" });
const keep = p.locator('#list [data-word="stars-keep"]'),
  off = async () =>
    p.evaluate(async () => (await (await fetch("/api/state")).json()).builtins.find((b) => b.name === "Starred").off);
ok("keep is on", (await keep.getAttribute("aria-checked")) === "true");
await keep.click();
await p.waitForTimeout(2500);
ok(
  "keep goes off, focus stays",
  (await off()) &&
    (await keep.getAttribute("aria-checked")) === "false" &&
    (await keep.evaluate((e) => e === document.activeElement)),
);
await keep.click();
await p.waitForTimeout(2500);
ok("and on", !(await off()));
await go("rules/built");
ok(
  "not between the groups",
  !(await p.locator('#list [data-rule="Starred"]').count()) &&
    (await p.locator('#list [data-rule="Bank"]').count()) === 1,
);
await go("inbox");
await plain.last().hover();
await plain.last().getByRole("button", { name: "Star", exact: true }).click();
ok("now a star can be added", await until(n), `${n} ${await num()}`);
await b.close();
