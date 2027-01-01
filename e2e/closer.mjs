import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 800 } });
p.setDefaultTimeout(20000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("dialog", (d) => d.accept());
const corner = async (n, name, pane = "#read") => {
  const x = p
      .locator(pane + " .bar")
      .first()
      .getByRole("button", { name, exact: true }),
    v = await x.evaluate((e, pane) => {
      const a = e.getBoundingClientRect(),
        r = document.querySelector(pane).getBoundingClientRect(),
        all = [...e.closest(".bar").querySelectorAll("button")];
      window.why = [
        all.at(-1) === e,
        r.right - a.right,
        a.top - r.top,
        all
          .filter((q) => q.getBoundingClientRect().right > r.right)
          .map((q) => q.ariaLabel + q.getBoundingClientRect().right),
        r.right,
        document.querySelector(pane).scrollWidth,
      ];
      return (
        all.at(-1) === e &&
        r.right - a.right < 24 &&
        a.top - r.top < 24 &&
        all.every((q) => q.getBoundingClientRect().right <= r.right)
      );
    }, pane);
  ok(n, v);
  if (!v) console.log(JSON.stringify(await p.evaluate(() => window.why)));
  await p.screenshot({ path: `${S}/cl-${n}.png` });
  await x.click();
};
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
for (const w of [1400, 420]) {
  await p.setViewportSize({ width: w, height: 800 });
  await p.locator("#new button").first().click();
  await p.locator("form.compose").waitFor();
  await corner("write" + w, "Close", "#draft");
  for (const g of [6, 3]) {
    await p.evaluate((g) => {
      location.hash = "x";
      location.hash = "g%2F" + g;
    }, g);
    await p.locator(".row.group").first().click();
    await p.locator(".row.mail").first().click();
    await p.locator('#read[data-stamp*=",html,"], #read[data-stamp*=",text,"]').waitFor();
    await corner(`mail${g}-${w}`, "Close");
    ok("closed", !(await p.locator("#read").isVisible()));
  }
  await p.evaluate(() => {
    location.hash = "rules";
  });
  await p
    .getByRole("button", { name: /New rule/ })
    .first()
    .click();
  await p.locator("#read .maker").waitFor();
  await corner("rule" + w, "Close");
}
await b.close();
