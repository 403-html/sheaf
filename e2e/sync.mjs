import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1300, height: 760 }, locale: "pl-PL" });
p.setDefaultTimeout(6000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok(e.message, false));
const why = "the mail server closed the connection during the login. The app tries again at the next scan";
let bad = true;
await p.route("**/api/state", async (r) => {
  const s = await (await r.fetch()).json();
  if (bad) s.accounts[1].lastError = why;
  await r.fulfill({ json: s });
});
await p.route("**/api/scan", async (r) => {
  const s = await (await r.fetch()).json();
  await r.fulfill({ json: { ...s, new: 0, errors: bad ? ["Private: " + why] : [] } });
});
await p.goto(url);
await p.waitForSelector("#status.bad");
await p.waitForTimeout(400);
ok("quiet scan shows no message on the mail", await p.locator("#toast").isHidden());
ok("text", /Nie sprawdzono: Private/.test(await p.textContent("#status.bad")));
await p.hover("#status.bad");
ok("reason in Polish", /Private: serwer poczty przerwał/.test(await p.textContent("#tip")));
await p.screenshot({ path: S + "/sync.png", clip: { x: 0, y: 0, width: 1300, height: 200 } });
await p.click(".select.who");
await p.getByRole("option", { name: "Work" }).click();
await p.waitForTimeout(200);
ok("other account has no note", (await p.locator("#status.bad").count()) === 0);
await p.click(".select.who");
await p.getByRole("option", { name: "Private" }).click();
await p.click("#status.bad");
await p.locator("#toast", { hasText: "przerwał" }).waitFor();
ok("a click tries again and answers", true);
bad = false;
await p.locator("#toast").getByRole("button", { name: "Spróbuj ponownie" }).click();
await p.waitForFunction(() => !document.querySelector("#status.bad") && !document.querySelector("#scan .spin"));
ok("gone after a good scan", true);
await Promise.all(
  b
    .contexts()
    .flatMap((c) => [c, ...c.pages()])
    .map((x) => x.unrouteAll({ behavior: "ignoreErrors" })),
);
await b.close();
