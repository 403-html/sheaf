import { chromium } from "playwright";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const post = (address, data) =>
  page.evaluate(
    async ([oneAddress, value]) => {
      const row = await fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      });
      return row.status;
    },
    [address, data],
  );
const ids = (line) =>
  page.locator(`#list [data-unit="${line}"]`).evaluateAll((nodes) => nodes.map((node) => node.dataset.id).join());
const find = (line, i) => page.locator(`#list [data-unit="${line}"][data-id="${i}"]`);
const oneFind = (line, i) => find(line, i).locator(".grip").first();
const side = async () => (await page.locator("#side .name").allInnerTexts()).join();
const drag = async (line, first, second, part, isUp = true) => {
  await page.evaluate(() => {
    document.querySelector("#list .scroll").scrollTop = 0;
  });
  const box = await oneFind(line, first).boundingBox();
  const oneBox = await find(line, second).boundingBox();
  await page.mouse.move(box.x + 10, box.y + 15);
  await page.mouse.down();
  await page.mouse.move(box.x + 12, box.y + 30, { steps: 3 });
  await page.mouse.move(box.x + 12, oneBox.y + oneBox.height * part, { steps: 8 });
  if (isUp) {
    await page.mouse.up();
    await page.waitForTimeout(300);
  }
};
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
await post("pref", { Name: "intro", Value: "2" });
await page.reload();
await page.locator("#list .row").first().waitFor();
await page.evaluate(() => {
  location.hash = encodeURIComponent("rules/built");
});
await find("groups", 6).waitFor();
ok(
  "Patterns has no handle",
  (await page.locator("#list .pinned", { hasText: "Patterns" }).count()) === 1 &&
    !(await page.locator("#list .pinned .grip").count()),
);
ok("start order", (await ids("groups")) === "6,2,1,4,5,7", await ids("groups"));
const order = await ids("kinds");
console.log(order);
await page.screenshot({ path: folder + "/order1.png" });
await drag("kinds", "Bank", "Security", 0.2, false);
await page.screenshot({ path: folder + "/order2.png" });
ok("a line shows the place", (await page.locator(".drop-before").count()) === 1);
await page.keyboard.press("Escape");
await page.mouse.up();
await page.waitForTimeout(200);
ok("Escape cancels", (await ids("kinds")) === order && !(await page.locator(".lifted, body.dragging").count()));
await drag("kinds", "Bank", "Security", 0.2);
ok("Bank is first in Protected", (await ids("kinds")).startsWith("Bank,Security"), await ids("kinds"));
ok("also in the menu", (await side()).includes("Protected,Bank,Security"), await side());
await drag("groups", 2, 6, 0.2);
ok("Protected is first", (await ids("groups")) === "2,6,1,4,5,7", await ids("groups"));
ok("with its groups in the menu", (await side()).startsWith("Patterns,Protected,Bank,Security"), await side());
await oneFind("groups", 6).focus();
await page.keyboard.press("ArrowDown");
await page.waitForTimeout(200);
ok("key down", (await ids("groups")) === "2,1,6,4,5,7", await ids("groups"));
await page.keyboard.press("ArrowUp");
await page.keyboard.press("ArrowUp");
await page.waitForTimeout(200);
ok("key up twice, the focus stays", (await ids("groups")) === "6,2,1,4,5,7", await ids("groups"));
await oneFind("groups", 7).focus();
await page.keyboard.press("ArrowDown");
ok("the last one stays", (await ids("groups")).endsWith("5,7"));
await drag("kinds", "Bank", "School", 0.9, false);
await page.locator("#list .tabs a, #list [role=tab]").count();
await page.evaluate(() => {
  window.old = document.querySelector("#list .grip");
});
await page.keyboard.press(".");
await page.waitForFunction(() => !window.old.isConnected, null, { timeout: 15000 });
ok(
  "the line stays after a redraw during the drag",
  (await page.locator(".drop-after").count()) === 1 && (await page.locator(".lifted").count()) === 1,
);
await page.mouse.up();
await page.waitForTimeout(300);
ok("to the end", (await ids("kinds")).endsWith("Bank"), await ids("kinds"));
await drag("kinds", "HR", "HR", 0.5);
const oneOrder = [await ids("groups"), await ids("kinds")].join("/");
await page.reload();
await find("groups", 6).waitFor();
ok("stays after a reload", oneOrder === [await ids("groups"), await ids("kinds")].join("/"), oneOrder);
ok(
  "the groups still open",
  await (async () => {
    await page.locator('[data-rule="Bank"] button.cut').click();
    return page.locator('[data-rule="Bank"] .edit').isVisible();
  })(),
);
await page.screenshot({ path: folder + "/order3.png" });
await browser.close();
