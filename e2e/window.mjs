// The page as it runs in the window of the program: links, files and printing go through the program.
import { chromium } from "playwright";
import files from "fs";
const [folder, url] = process.argv.slice(2);
const own = folder + "/window.d";
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 800 } });
page.setDefaultTimeout(8000);
const ok = (oneName, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", oneName, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const opened = () => {
  try {
    return files
      .readFileSync(own + "/opened", "utf8")
      .trim()
      .split("\n");
  } catch {
    return [];
  }
};
const post = (address, data) =>
  page.evaluate(
    async ([oneAddress, value]) =>
      (
        await fetch("/api/" + oneAddress, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(value),
        })
      ).status,
    [address, data],
  );
const read = async (query, group) => {
  await page.evaluate((target) => {
    location.hash = encodeURIComponent(target);
  }, "g/" + group);
  await page.locator(".row.group", { hasText: query }).first().click();
  await page.locator(".row.mail").first().click();
  await page.locator("#read iframe, #read .text").first().waitFor();
  await page.waitForTimeout(700);
};
await page.goto(url + "&window");
await page.locator("#toast", { hasText: "new" }).waitFor({ timeout: 25000 });
await post("pref", { Name: "intro", Value: "2" });
await page.reload();
await page.locator("#list .row").first().waitFor();
ok(
  "name",
  (await page.title()) === "Sheaf mail client" && /mail client/.test(await page.locator(".brand").innerText()),
);
await read("Tech Digest", 3);
const link = page.frameLocator("#read iframe").getByRole("link", { name: "Read more" });
ok("the title shows the address", (await link.getAttribute("title")) === "https://example.com/read");
await link.click();
await page.waitForTimeout(500);
ok("a link of a mail opens in the browser", opened().at(-1) === "https://example.com/read", opened().join());
ok("the mail stays", await link.isVisible());
ok("no new tab", browser.contexts()[0].pages().length === 1);
await page.locator("#read").getByRole("button", { name: "Print", exact: true }).click();
await page.waitForTimeout(500);
const paper = opened().at(-1);
ok("print opens in the browser", /\/print\?.*k=/.test(paper), paper);
const other = await (await browser.newContext()).newPage();
await other.addInitScript(() => {
  window.print = () => {};
});
ok("the print page needs no cookie", (await other.goto(paper)).status() === 200);
ok("only this page", (await other.goto(paper.replace("/print", "/html"))).status() === 403);
await read("Stadtwerke", 3);
await page.locator("#read a.file").first().click();
await page.locator("#toast", { hasText: "Saved in" }).waitFor();
ok(
  "saves a file",
  files.readdirSync(own + "/saved").join() === "rechnung.pdf",
  files.readdirSync(own + "/saved").join(),
);
const name = opened().length;
ok(
  "refuses other links",
  (await post("window/open", { URL: "file:///etc/passwd" })) !== 200 && opened().length === name,
);
await page.evaluate(() => {
  location.hash = encodeURIComponent("settings/layout");
});
const keep = page.locator('#list [data-word="window-keep"]');
await keep.scrollIntoViewIfNeeded();
await keep.click();
await page.waitForTimeout(300);
await page.screenshot({ path: folder + "/window.png" });
ok(
  "keep running is saved",
  await page.evaluate(async () => (await (await fetch("/api/state")).json()).prefs.keep === "1"),
);
ok("no start switch without a window", !(await page.locator('#list [data-word="window-start"]').count()));
await browser.close();
