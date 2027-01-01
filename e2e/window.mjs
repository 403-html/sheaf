// The page as it runs in the window of the program: links, files and printing go through the program.
import { chromium } from "playwright";
import fs from "fs";
const [S, url] = process.argv.slice(2);
const own = S + "/window.d";
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1200, height: 800 } });
p.setDefaultTimeout(8000);
const ok = (n, v, x = "") => {
  console.log(v ? "ok  " : "FAIL", n, v ? "" : x);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
const opened = () => {
  try {
    return fs
      .readFileSync(own + "/opened", "utf8")
      .trim()
      .split("\n");
  } catch {
    return [];
  }
};
const post = (u, d) =>
  p.evaluate(
    async ([u, d]) =>
      (
        await fetch("/api/" + u, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(d),
        })
      ).status,
    [u, d],
  );
const read = async (q, group) => {
  await p.evaluate((h) => {
    location.hash = encodeURIComponent(h);
  }, "g/" + group);
  await p.locator(".row.group", { hasText: q }).first().click();
  await p.locator(".row.mail").first().click();
  await p.locator("#read iframe, #read .text").first().waitFor();
  await p.waitForTimeout(700);
};
await p.goto(url + "&window");
await p.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await post("pref", { Name: "intro", Value: "2" });
await p.reload();
await p.locator("#list .row").first().waitFor();
ok("name", (await p.title()) === "Sheaf mail client" && /mail client/.test(await p.locator(".brand").innerText()));
await read("Tech Digest", 3);
const link = p.frameLocator("#read iframe").getByRole("link", { name: "Read more" });
ok("the title shows the address", (await link.getAttribute("title")) === "https://example.com/read");
await link.click();
await p.waitForTimeout(500);
ok("a link of a mail opens in the browser", opened().at(-1) === "https://example.com/read", opened().join());
ok("the mail stays", await link.isVisible());
ok("no new tab", b.contexts()[0].pages().length === 1);
await p.locator("#read").getByRole("button", { name: "Print", exact: true }).click();
await p.waitForTimeout(500);
const paper = opened().at(-1);
ok("print opens in the browser", /\/print\?.*k=/.test(paper), paper);
const other = await (await b.newContext()).newPage();
await other.addInitScript(() => {
  window.print = () => {};
});
ok("the print page needs no cookie", (await other.goto(paper)).status() === 200);
ok("only this page", (await other.goto(paper.replace("/print", "/html"))).status() === 403);
await read("Stadtwerke", 3);
await p.locator("#read a.file").first().click();
await p.locator("#toast", { hasText: "Saved in" }).waitFor();
ok("saves a file", fs.readdirSync(own + "/saved").join() === "rechnung.pdf", fs.readdirSync(own + "/saved").join());
const n = opened().length;
ok("refuses other links", (await post("window/open", { URL: "file:///etc/passwd" })) !== 200 && opened().length === n);
await p.evaluate(() => {
  location.hash = encodeURIComponent("settings/layout");
});
const keep = p.locator('#list [data-word="window-keep"]');
await keep.scrollIntoViewIfNeeded();
await keep.click();
await p.waitForTimeout(300);
await p.screenshot({ path: S + "/window.png" });
ok(
  "keep running is saved",
  await p.evaluate(async () => (await (await fetch("/api/state")).json()).prefs.keep === "1"),
);
ok("no start switch without a window", !(await p.locator('#list [data-word="window-start"]').count()));
await b.close();
