import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1400, height: 860 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
await p.locator("#hint button").click();
await p.evaluate(async () => {
  for (const Name of ["Security", "HR", "Bank"])
    await fetch("api/builtin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Name, auto: true }),
    });
});
await p.reload();
await p.locator("#side .kind").first().waitFor();
const hash = () => p.evaluate(() => decodeURIComponent(location.hash.slice(1)));
const back = p.locator("#list").getByRole("button", { name: "Back", exact: true });
for (const from of ["g/2/Bank", "g/2/HR", "g/2", "g/3", "g/6"]) {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, from);
  await p.waitForTimeout(300);
  await p.locator("#list .row.group").first().click();
  await back.waitFor();
  const at = await hash();
  await back.click();
  await p.waitForTimeout(200);
  ok(from, at.startsWith("key/") && (await hash()) === from, at + " -> " + (await hash()));
}
await p.evaluate(() => {
  location.hash = encodeURIComponent("g/2/Bank");
});
await p.waitForTimeout(300);
await p.locator("#list .row.group").first().click();
await back.waitFor();
await p.reload();
await back.click();
await p.waitForTimeout(200);
ok("also after a reload", (await hash()) === "g/2/Bank", await hash());
await b.close();
