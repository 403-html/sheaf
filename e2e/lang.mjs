import { chromium } from "playwright";
const [, , out, url] = process.argv;
const b = await chromium.launch();
const ctx = await b.newContext({ viewport: { width: 1300, height: 760 }, locale: "pl-PL" });
const pg = await ctx.newPage();
pg.setDefaultTimeout(20000);
pg.on("pageerror", (e) => console.log("PAGEERROR", e.message));
pg.on("console", (m) => m.type() === "error" && console.log("CONSOLE", m.text()));
const shot = (n) => pg.screenshot({ path: `${out}/lang-${n}.png` }),
  go = async (h) => {
    await pg.evaluate((h) => {
      location.hash = encodeURIComponent(h);
    }, h);
    await pg.waitForTimeout(250);
  };
await pg.goto(url);
await pg.locator("#toast", { hasText: /now(e|ych|a)\b/ }).waitFor();
console.log(
  "auto pl:",
  await pg.locator("#list h1").innerText(),
  "|",
  (await pg.locator("#toast").innerText()).trim(),
  "|",
  (await pg.locator("#hint").innerText()).replace(/\n/g, " "),
);
await pg.locator("#hint button").click();
await shot("pl");
const seen = new Set(),
  eng = async () => {
    for (const s of await pg.evaluate(() =>
      [...document.querySelectorAll("#rail,#top,#list,#read")]
        .flatMap((e) => [...e.querySelectorAll("*")])
        .flatMap((e) => [
          e.ariaLabel,
          e.title,
          e.placeholder,
          e.dataset?.tip,
          ...[...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data),
        ])
        .filter(Boolean),
    ))
      if (
        /\b(the|this|your|always|remove|mail|mails|from|sender|make|with|no|not|and|of|to|server|address|folder|search|save|name|type|security|user|undo|rule|open|read|sort|mark)\b/i.test(
          s,
        )
      )
        seen.add(s);
  };
for (const h of [
  "g/3",
  "g/1",
  "g/2",
  "g/4",
  "g/7",
  "inbox",
  "unsub",
  "rules",
  "log",
  "settings/accounts",
  "settings/layout",
  "settings/language",
]) {
  await go(h);
  await eng();
  if (["g/1", "rules", "settings/accounts", "settings/layout"].includes(h)) await shot(h.replace("/", ""));
}
await go("rules");
for (const x of await pg.locator('[aria-label="Edytuj"]').all()) {
  await x.click();
  await eng();
}
await go("g/4");
await pg.locator('[aria-label="Utwórz wzorzec"]').first().click();
await pg.locator(".maker").waitFor();
await eng();
await pg.locator('#read [aria-label="Zamknij"]').click();
await go("g/1");
await pg.locator(`[aria-label^="Bezpieczne"]`).first().click();
console.log("menu:", (await pg.locator("#menu").innerText()).replace(/\n/g, ", "));
await pg.keyboard.press("Escape");
await go("inbox");
await pg.locator(".row.mail").first().click();
await pg.locator("#read .text, #read iframe").first().waitFor();
await eng();
await shot("mail");
console.log("maybe English:", [...seen].filter((s) => !/@|\[|#\d|CI|acme/i.test(s)).slice(0, 25));
await go("settings/layout");
await pg.locator('[data-value="light"]').click();
await pg.waitForTimeout(150);
await shot("light-layout");
await go("g/3");
await shot("light");
await go("inbox");
await pg.locator(".row.mail").first().click();
await pg.waitForTimeout(400);
await shot("light-mail");
await go("settings/layout");
await pg.locator('[data-value="compact"]').click();
await pg.locator('[data-value="large"]').click();
await pg.locator('[data-value="full"]').click();
await pg.locator(".option .select").click();
await pg.getByRole("option", { name: "Nieprzeczytane" }).click();
await go("g/3");
await shot("big");
console.log("no labels:", (await pg.locator("#side .dot").count()) === 0);
await go("inbox");
await pg.locator(".row.mail").first().click();
await pg.waitForTimeout(300);
console.log("full reader, list hidden:", !(await pg.locator("#list").isVisible()));
await pg.locator('#read [aria-label="Zamknij"]').click();
await go("settings/language");
await pg.locator('[data-value="en"]').click();
await pg.waitForTimeout(200);
console.log("en:", await pg.locator("#list h1").innerText(), "|", await pg.locator("html").getAttribute("lang"));
await shot("lang");
const p2 = await (await b.newContext({ locale: "pl-PL", viewport: { width: 390, height: 760 } })).newPage();
await p2.goto(url);
await p2.locator(".row").first().waitFor();
console.log(
  "new browser keeps:",
  await p2.locator("#list h1").innerText(),
  JSON.stringify(await p2.evaluate(() => ({ ...document.documentElement.dataset }))),
);
await p2.evaluate(() => {
  location.hash = "settings%2Flayout";
});
await p2.waitForTimeout(250);
await p2.screenshot({ path: out + "/lang-phone.png" });
console.log("phone overflow:", await p2.evaluate(() => document.documentElement.scrollWidth > innerWidth));
await b.close();
