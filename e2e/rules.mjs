import { chromium } from "playwright";
const [, , out, url] = process.argv;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 800 } });
page.setDefaultTimeout(20000);
page.on("pageerror", (error) => console.log("PAGEERROR", error.message));
page.on("dialog", (dialog) => dialog.accept());
const toast = (wanted) => page.locator("#toast", { hasText: wanted }).waitFor();
const shoot = (name) => page.screenshot({ path: `${out}/rules${name}.png` });
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = target;
  }, encodeURIComponent(hash));
  await page.waitForTimeout(200);
};
const find = async (line) =>
  (await page.locator(line).allInnerTexts()).map((one) => one.replace(/\s+/g, " ")).join(" | ");
await page.goto(url);
await toast("new");
await page.locator("#hint button").click();
await goTo("rules");
console.log("empty:", await find("#list .empty"));
await page.getByRole("button", { name: "New rule" }).click();
const from = await page.evaluate(
  async () => (await (await fetch("api/state")).json()).rows.find((row) => row.group === 3).sender,
);
console.log("no label choice:", (await page.locator('#read [data-value="label"]').count()) === 0);
await page.fill("#read input", from);
await page.locator("#read .pick").first().click();
await page.locator("#read .count", { hasText: "match" }).waitFor();
console.log("count:", await find("#read .count"));
await shoot(1);
await page.locator("#read").getByRole("button", { name: "Save" }).click();
await toast(/archived|Saved/);
console.log("toast:", await find("#toast"));
console.log("rows:", await find("#list .row"));
await page.getByRole("button", { name: "New rule" }).click();
console.log("save off:", await page.locator("#read .btn").last().isDisabled());
await page.fill("#read input", from);
await page.locator("#read .pick").first().click();
await page.locator("#read .count", { hasText: "match" }).waitFor();
console.log("one sender:", from, await find("#read .count"));
await shoot(2);
await page.locator("#read").getByRole("button", { name: "Save" }).click();
await page.locator("#read").waitFor({ state: "hidden" });
await page.getByRole("button", { name: "New rule" }).click();
await page.locator('#read [data-value="group"]').click();
await page.fill("#read input", "mybank.example");
await page.locator("#read").getByRole("button", { name: "Save" }).click();
await page.locator("#read").waitFor({ state: "hidden" });
await page.getByRole("button", { name: "New rule" }).click();
await page.locator('#read [data-value="delete"]').click();
await page.locator('#read [data-value="domain"]').click();
await page.fill("#read input", "prize.example");
await page.waitForTimeout(200);
await page.locator("#read").getByRole("button", { name: "Save" }).click();
await page.locator("#read").waitFor({ state: "hidden" });
console.log("filters:", await find("#list .filters button"));
console.log("rows:", await find("#list .row"));
await shoot(3);
await page.locator('#list .filters [data-value="group"]').click();
console.log("groups:", await find("#list .row"));
await page.locator("#list .row").getByRole("button", { name: "Remove" }).click();
await toast("Removed");
console.log("after:", await find("#list .filters button"));
await goTo("rules/built");
await page.locator('[data-rule="Bank"] button.cut').first().click();
await shoot(4);
await page.locator('[data-rule="Bank"] .tokens .plus').first().click();
await page.keyboard.type("credit union");
await page.keyboard.press("Enter");
await page.locator(".token", { hasText: "credit union" }).waitFor();
await page.waitForTimeout(200);
console.log("field stays:", await page.evaluate(() => document.activeElement.dataset.key));
await page.keyboard.type("abc.example");
await page.locator(".adder .btn").click();
await page.locator(".token", { hasText: "abc.example" }).waitFor();
await page.keyboard.press("Escape");
console.log("tokens:", await find('[data-rule="Bank"] .token'));
await page.locator('[data-rule="Security"] button.cut').first().click();
await page.locator('[data-rule="Security"] .terms .plus').first().click();
console.log("terms:", await page.locator('[data-rule="Security"] .term').count());
await page.locator('[data-rule="Suspicious"] button.cut').first().click();
await page.locator('[data-rule="Suspicious"] ul').scrollIntoViewIfNeeded();
await shoot(5);
await goTo("g/3");
const text = () => page.locator('#side a[href="#unread"] .num').innerText();
const unreadBefore = await text();
await page.locator("#list .row").first().click();
await page.locator(".row.mail").first().waitFor();
await page.locator("#list .bar").getByRole("button", { name: "Mark all as read" }).click();
await toast("marked as read");
console.log("unread:", unreadBefore, "->", await text(), await find("#toast"));
await page.locator("#toast").getByRole("button", { name: "Undo" }).click();
await page.waitForTimeout(700);
console.log("undone:", await text());
await goTo("g/3");
await page.locator("#list .bar").getByRole("button", { name: "Mark all as read" }).click();
await page.waitForFunction(
  (option) => document.querySelector('#side a[href="#unread"] .num')?.innerText !== option,
  unreadBefore,
  {
    timeout: 9000,
  },
);
console.log("whole group:", await text());
await page.locator("#list .row").first().click();
await page.locator(".row.mail").first().waitFor();
await page.locator("#list .bar").getByRole("button", { name: /days/ }).click();
console.log("menu:", await find("[role=menuitem]"));
await page.locator("[role=menuitem]").nth(1).click();
await toast(/archived|Saved/);
await shoot(6);
await page.setViewportSize({ width: 420, height: 800 });
await goTo("rules");
await shoot(7);
console.log("overflow:", await page.evaluate(() => document.documentElement.scrollWidth > innerWidth));
await browser.close();
