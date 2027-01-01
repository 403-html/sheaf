import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const post = (u, d) =>
  p.evaluate(
    async ([u, d]) => {
      const r = await fetch("/api/" + u, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(d),
      });
      return r.status;
    },
    [u, d],
  );
const ids = (l) => p.locator(`#list [data-unit="${l}"]`).evaluateAll((x) => x.map((e) => e.dataset.id).join());
const u = (l, i) => p.locator(`#list [data-unit="${l}"][data-id="${i}"]`);
const g = (l, i) => u(l, i).locator(".grip").first();
const side = async () => (await p.locator("#side .name").allInnerTexts()).join();
const drag = async (l, a, b, part, up = true) => {
  await p.evaluate(() => {
    document.querySelector("#list .scroll").scrollTop = 0;
  });
  const x = await g(l, a).boundingBox();
  const y = await u(l, b).boundingBox();
  await p.mouse.move(x.x + 10, x.y + 15);
  await p.mouse.down();
  await p.mouse.move(x.x + 12, x.y + 30, { steps: 3 });
  await p.mouse.move(x.x + 12, y.y + y.height * part, { steps: 8 });
  if (up) {
    await p.mouse.up();
    await p.waitForTimeout(300);
  }
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await post("pref", { Name: "intro", Value: "2" });
await p.reload();
await p.locator("#list .row").first().waitFor();
await p.evaluate(() => {
  location.hash = encodeURIComponent("rules/built");
});
await u("groups", 6).waitFor();
ok(
  "Patterns has no handle",
  (await p.locator("#list .pinned", { hasText: "Patterns" }).count()) === 1 &&
    !(await p.locator("#list .pinned .grip").count()),
);
ok("start order", (await ids("groups")) === "6,2,1,4,5,7", await ids("groups"));
const k0 = await ids("kinds");
console.log(k0);
await p.screenshot({ path: S + "/order1.png" });
await drag("kinds", "Bank", "Security", 0.2, false);
await p.screenshot({ path: S + "/order2.png" });
ok("a line shows the place", (await p.locator(".drop-before").count()) === 1);
await p.keyboard.press("Escape");
await p.mouse.up();
await p.waitForTimeout(200);
ok("Escape cancels", (await ids("kinds")) === k0 && !(await p.locator(".lifted, body.dragging").count()));
await drag("kinds", "Bank", "Security", 0.2);
ok("Bank is first in Protected", (await ids("kinds")).startsWith("Bank,Security"), await ids("kinds"));
ok("also in the menu", (await side()).includes("Protected,Bank,Security"), await side());
await drag("groups", 2, 6, 0.2);
ok("Protected is first", (await ids("groups")) === "2,6,1,4,5,7", await ids("groups"));
ok("with its groups in the menu", (await side()).startsWith("Patterns,Protected,Bank,Security"), await side());
await g("groups", 6).focus();
await p.keyboard.press("ArrowDown");
await p.waitForTimeout(200);
ok("key down", (await ids("groups")) === "2,1,6,4,5,7", await ids("groups"));
await p.keyboard.press("ArrowUp");
await p.keyboard.press("ArrowUp");
await p.waitForTimeout(200);
ok("key up twice, the focus stays", (await ids("groups")) === "6,2,1,4,5,7", await ids("groups"));
await g("groups", 7).focus();
await p.keyboard.press("ArrowDown");
ok("the last one stays", (await ids("groups")).endsWith("5,7"));
await drag("kinds", "Bank", "School", 0.9, false);
await p.locator("#list .tabs a, #list [role=tab]").count();
await p.evaluate(() => {
  window.old = document.querySelector("#list .grip");
});
await p.keyboard.press(".");
await p.waitForFunction(() => !window.old.isConnected, null, { timeout: 15000 });
ok(
  "the line stays after a redraw during the drag",
  (await p.locator(".drop-after").count()) === 1 && (await p.locator(".lifted").count()) === 1,
);
await p.mouse.up();
await p.waitForTimeout(300);
ok("to the end", (await ids("kinds")).endsWith("Bank"), await ids("kinds"));
await drag("kinds", "HR", "HR", 0.5);
const o = [await ids("groups"), await ids("kinds")].join("/");
await p.reload();
await u("groups", 6).waitFor();
ok("stays after a reload", o === [await ids("groups"), await ids("kinds")].join("/"), o);
ok(
  "the groups still open",
  await (async () => {
    await p.locator('[data-rule="Bank"] button.cut').click();
    return p.locator('[data-rule="Bank"] .edit').isVisible();
  })(),
);
await p.screenshot({ path: S + "/order3.png" });
await b.close();
