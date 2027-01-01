import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 800 } });
page.setDefaultTimeout(15000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
page.on("dialog", (dialog) => dialog.accept());
const toast = (text) => page.locator("#toast", { hasText: text }).waitFor();
const btn = (name) => page.locator("#desk").getByRole("button", { name: name, exact: true });
const part = page.locator("[name=text]");
const val = () => part.inputValue();
const expect = async (name, word) => {
  const value = await val();
  ok(name, value === word, JSON.stringify(value));
};
const sel = (first, width) =>
  part.evaluate(
    (node, [value, oneValue]) => {
      node.focus();
      node.setSelectionRange(value, oneValue);
    },
    [first, width],
  );
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await part.waitFor();
await page.fill("[name=to]", "ola@x.example");
await page.fill("[name=subject]", "Rich");
await part.fill("Hi Ola there");
await sel(3, 7);
await page.keyboard.press("Control+b");
await expect("bold", "Hi **Ola** there");
await page.keyboard.press("Control+b");
await expect("bold off", "Hi Ola there");
await page.keyboard.press("Control+b");
await page.keyboard.press("Control+i");
await expect("bold italic", "Hi ***Ola*** there");
await page.keyboard.press("Control+i");
await expect("italic off", "Hi **Ola** there");
await page.keyboard.press("Control+z");
await expect("undo", "Hi ***Ola*** there");
await page.keyboard.press("Control+y");
await expect("redo", "Hi **Ola** there");
await sel(11, 16);
await page.keyboard.press("Control+k");
await expect("link", "Hi **Ola** [there](https://)");
await page.keyboard.type("https://x.example");
await expect("link typed", "Hi **Ola** [there](https://x.example)");
await page.keyboard.press("Control+End");
await page.keyboard.type("\n\none");
await btn("List").click();
await page.keyboard.type("\ntwo\n\n");
await expect("list", "Hi **Ola** [there](https://x.example)\n\n- one\n- two\n");
await sel(39, 50);
await btn("Numbered list").click();
ok("numbers", /\n1\. one\n2\. two\n/.test(await val()), await val());
await btn("List").click();
ok("back to list", /\n- one\n- two\n/.test(await val()), await val());
await page.keyboard.press("Control+End");
await page.keyboard.type("30. grudnia\nok");
ok("a date is no list", (await val()).endsWith("30. grudnia\nok"), await val());
await page.screenshot({ path: folder + "/rich1.png" });
await btn("Preview").click();
const onePart = page.locator(".preview");
await onePart.locator("strong").waitFor();
ok(
  "preview",
  (await onePart.locator("li").count()) === 2 &&
    (await onePart.locator("a").getAttribute("target")) === "_blank" &&
    (await part.isHidden()),
);
await page.screenshot({ path: folder + "/rich2.png" });
await btn("Preview").click();
ok("back", await part.isVisible());
const src = await val();
await btn("Close").click();
await page.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
const href = (name) =>
  page.evaluate(
    (value) => [...document.querySelectorAll("#side a")].find((first) => first.title === value)?.getAttribute("href"),
    name,
  );
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = target;
  }, hash);
};
await goTo(await href("Drafts"));
await page.locator(".row.mail", { hasText: "Rich" }).first().click();
await part.waitFor();
await expect("the draft keeps the text", src);
await btn("Send").click();
await toast("Sent");
await goTo(await href("Sent"));
await page.locator(".row.mail", { hasText: "Rich" }).first().click();
await page.frameLocator("#read iframe").locator("strong", { hasText: "Ola" }).waitFor();
ok("sent as HTML", (await page.frameLocator("#read iframe").locator("li").count()) === 2);
await page.screenshot({ path: folder + "/rich3.png" });
await btn("Send similar").click();
await part.waitFor();
await expect("similar keeps the text", src);
ok("nothing lost", !/not copied/.test(await page.locator("#draft .state").innerText()));
await page.setViewportSize({ width: 420, height: 800 });
await page.waitForTimeout(150);
ok(
  "narrow",
  await page.evaluate(() => {
    const node = document.querySelector("#draft");
    return node.scrollWidth <= node.clientWidth + 1;
  }),
);
await page.screenshot({ path: folder + "/rich4.png" });
await browser.close();
