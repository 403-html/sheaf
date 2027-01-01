import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 800 } });
p.setDefaultTimeout(15000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
p.on("dialog", (d) => d.accept());
const toast = (s) => p.locator("#toast", { hasText: s }).waitFor();
const btn = (n) => p.locator("#desk").getByRole("button", { name: n, exact: true });
const t = p.locator("[name=text]");
const val = () => t.inputValue();
const is = async (n, w) => {
  const v = await val();
  ok(n, v === w, JSON.stringify(v));
};
const sel = (a, z) =>
  t.evaluate(
    (e, [a, z]) => {
      e.focus();
      e.setSelectionRange(a, z);
    },
    [a, z],
  );
await p.goto(url);
await toast("new");
await p.locator("#hint button").click();
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await t.waitFor();
await p.fill("[name=to]", "ola@x.example");
await p.fill("[name=subject]", "Rich");
await t.fill("Hi Ola there");
await sel(3, 7);
await p.keyboard.press("Control+b");
await is("bold", "Hi **Ola** there");
await p.keyboard.press("Control+b");
await is("bold off", "Hi Ola there");
await p.keyboard.press("Control+b");
await p.keyboard.press("Control+i");
await is("bold italic", "Hi ***Ola*** there");
await p.keyboard.press("Control+i");
await is("italic off", "Hi **Ola** there");
await p.keyboard.press("Control+z");
await is("undo", "Hi ***Ola*** there");
await p.keyboard.press("Control+y");
await is("redo", "Hi **Ola** there");
await sel(11, 16);
await p.keyboard.press("Control+k");
await is("link", "Hi **Ola** [there](https://)");
await p.keyboard.type("https://x.example");
await is("link typed", "Hi **Ola** [there](https://x.example)");
await p.keyboard.press("Control+End");
await p.keyboard.type("\n\none");
await btn("List").click();
await p.keyboard.type("\ntwo\n\n");
await is("list", "Hi **Ola** [there](https://x.example)\n\n- one\n- two\n");
await sel(39, 50);
await btn("Numbered list").click();
ok("numbers", /\n1\. one\n2\. two\n/.test(await val()), await val());
await btn("List").click();
ok("back to list", /\n- one\n- two\n/.test(await val()), await val());
await p.keyboard.press("Control+End");
await p.keyboard.type("30. grudnia\nok");
ok("a date is no list", (await val()).endsWith("30. grudnia\nok"), await val());
await p.screenshot({ path: S + "/rich1.png" });
await btn("Preview").click();
const pg = p.locator(".preview");
await pg.locator("strong").waitFor();
ok(
  "preview",
  (await pg.locator("li").count()) === 2 &&
    (await pg.locator("a").getAttribute("target")) === "_blank" &&
    (await t.isHidden()),
);
await p.screenshot({ path: S + "/rich2.png" });
await btn("Preview").click();
ok("back", await t.isVisible());
const src = await val();
await btn("Close").click();
await p.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
const href = (n) =>
  p.evaluate((n) => [...document.querySelectorAll("#side a")].find((a) => a.title === n)?.getAttribute("href"), n);
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = h;
  }, h);
};
await go(await href("Drafts"));
await p.locator(".row.mail", { hasText: "Rich" }).first().click();
await t.waitFor();
await is("the draft keeps the text", src);
await btn("Send").click();
await toast("Sent");
await go(await href("Sent"));
await p.locator(".row.mail", { hasText: "Rich" }).first().click();
await p.frameLocator("#read iframe").locator("strong", { hasText: "Ola" }).waitFor();
ok("sent as HTML", (await p.frameLocator("#read iframe").locator("li").count()) === 2);
await p.screenshot({ path: S + "/rich3.png" });
await btn("Send similar").click();
await t.waitFor();
await is("similar keeps the text", src);
ok("nothing lost", !/not copied/.test(await p.locator("#draft .state").innerText()));
await p.setViewportSize({ width: 420, height: 800 });
await p.waitForTimeout(150);
ok(
  "narrow",
  await p.evaluate(() => {
    const r = document.querySelector("#draft");
    return r.scrollWidth <= r.clientWidth + 1;
  }),
);
await p.screenshot({ path: S + "/rich4.png" });
await b.close();
