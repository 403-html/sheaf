import { chromium } from "playwright";
const [, , out, url] = process.argv;
const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1300, height: 760 }, locale: "pl-PL" });
const page = await ctx.newPage();
page.setDefaultTimeout(20000);
page.on("pageerror", (error) => console.log("PAGEERROR", error.message));
page.on("console", (message) => message.type() === "error" && console.log("CONSOLE", message.text()));
const shot = (name) => page.screenshot({ path: `${out}/lang-${name}.png` });
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, hash);
  await page.waitForTimeout(250);
};
await page.goto(url);
await page.locator("#toast", { hasText: /now(e|ych|a)\b/ }).waitFor();
console.log(
  "auto pl:",
  await page.locator("#list h1").innerText(),
  "|",
  (await page.locator("#toast").innerText()).trim(),
  "|",
  (await page.locator("#hint").innerText()).replace(/\n/g, " "),
);
await page.locator("#hint button").click();
await shot("pl");
const seen = new Set();
const eng = async () => {
  for (const text of await page.evaluate(() =>
    [...document.querySelectorAll("#rail,#top,#list,#read")]
      .flatMap((node) => [...node.querySelectorAll("*")])
      .flatMap((node) => [
        node.ariaLabel,
        node.title,
        node.placeholder,
        node.dataset?.tip,
        ...[...node.childNodes].filter((name) => name.nodeType === 3).map((name) => name.data),
      ])
      .filter(Boolean),
  ))
    if (
      /\b(the|this|your|always|remove|mail|mails|from|sender|make|with|no|not|and|of|to|server|address|folder|search|save|name|type|security|user|undo|rule|open|read|sort|mark)\b/i.test(
        text,
      )
    )
      seen.add(text);
};
for (const hash of [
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
  await goTo(hash);
  await eng();
  if (["g/1", "rules", "settings/accounts", "settings/layout"].includes(hash)) await shot(hash.replace("/", ""));
}
await goTo("rules");
for (const one of await page.locator('[aria-label="Edytuj"]').all()) {
  await one.click();
  await eng();
}
await goTo("g/4");
await page.locator('[aria-label="Utwórz wzorzec"]').first().click();
await page.locator(".maker").waitFor();
await eng();
await page.locator('#read [aria-label="Zamknij"]').click();
await goTo("g/1");
await page.locator(`[aria-label^="Bezpieczne"]`).first().click();
console.log("menu:", (await page.locator("#menu").innerText()).replace(/\n/g, ", "));
await page.keyboard.press("Escape");
await goTo("inbox");
await page.locator(".row.mail").first().click();
await page.locator("#read .text, #read iframe").first().waitFor();
await eng();
await shot("mail");
console.log("maybe English:", [...seen].filter((text) => !/@|\[|#\d|CI|acme/i.test(text)).slice(0, 25));
await goTo("settings/layout");
await page.locator('[data-value="light"]').click();
await page.waitForTimeout(150);
await shot("light-layout");
await goTo("g/3");
await shot("light");
await goTo("inbox");
await page.locator(".row.mail").first().click();
await page.waitForTimeout(400);
await shot("light-mail");
await goTo("settings/layout");
await page.locator('[data-value="compact"]').click();
await page.locator('[data-value="large"]').click();
await page.locator('[data-value="full"]').click();
await page.locator(".option .select").click();
await page.getByRole("option", { name: "Nieprzeczytane" }).click();
await goTo("g/3");
await shot("big");
console.log("no labels:", (await page.locator("#side .dot").count()) === 0);
await goTo("inbox");
await page.locator(".row.mail").first().click();
await page.waitForTimeout(300);
console.log("full reader, list hidden:", !(await page.locator("#list").isVisible()));
await page.locator('#read [aria-label="Zamknij"]').click();
await goTo("settings/language");
await page.locator('[data-value="en"]').click();
await page.waitForTimeout(200);
console.log("en:", await page.locator("#list h1").innerText(), "|", await page.locator("html").getAttribute("lang"));
await shot("lang");
const otherPage = await (
  await browser.newContext({ locale: "pl-PL", viewport: { width: 390, height: 760 } })
).newPage();
await otherPage.goto(url);
await otherPage.locator(".row").first().waitFor();
console.log(
  "new browser keeps:",
  await otherPage.locator("#list h1").innerText(),
  JSON.stringify(await otherPage.evaluate(() => ({ ...document.documentElement.dataset }))),
);
await otherPage.evaluate(() => {
  location.hash = "settings%2Flayout";
});
await otherPage.waitForTimeout(250);
await otherPage.screenshot({ path: out + "/lang-phone.png" });
console.log("phone overflow:", await otherPage.evaluate(() => document.documentElement.scrollWidth > innerWidth));
await browser.close();
