import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";
const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const context = await browser.newContext({
  viewport: { width: 1400, height: 800 },
  permissions: ["clipboard-read", "clipboard-write"],
});
const page = await context.newPage();
page.setDefaultTimeout(20000);
const ok = (name, passed) => {
  console.log(passed ? "ok  " : "FAIL", name);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
page.on("console", (message) => message.type() === "error" && ok("console " + message.text(), false));
page.on("dialog", (error) => {
  console.log("asked", error.message());
  error.accept();
});
const toast = (text) => page.locator("#toast", { hasText: text }).waitFor();
const btn = (name) => page.locator("#desk").getByRole("button", { name: name, exact: true });
const val = (name) => page.locator(`#draft [name=${name}]`).inputValue();
const item = (name) => page.getByRole("menuitem", { name: name });
const goTo = async (hash) => {
  await page.evaluate((target) => {
    location.hash = target;
  }, encodeURIComponent(hash));
  await page.waitForTimeout(600);
};
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.locator("form.compose").waitFor();
ok(
  "a new mail says Draft",
  /Draft, not sent/.test(await page.locator("#draft .state").innerText()) &&
    !(await page.locator(".state .copied").count()),
);
await page.fill("[name=to]", "Ola <ola@x.example>");
await page.fill("[name=subject]", "Offer");
await page.fill("[name=text]", "Write to help@x.example or see https://x.example/a@b.example now");
await page.setInputFiles("#draft input[type=file]", [
  { name: "plan.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(9000, 7) },
]);
await btn("Send").click();
await toast("Sent");
const sent = await page.evaluate(() =>
  [...document.querySelectorAll("#side a")].find((first) => first.title === "Sent")?.getAttribute("href"),
);
console.log(sent);
await page.evaluate((target) => {
  location.hash = target;
}, sent);
await page.locator(".row.mail", { hasText: "Offer" }).first().click();
await page.locator(".tos").waitFor();
await page.screenshot({ path: folder + "/sim1.png" });
ok("the writer is me", /^me/.test(await page.locator(".whom").innerText()));
ok(
  "text address and link",
  (await page.locator(".text .addr").innerText()) === "help@x.example" &&
    (await page.locator(".text a").getAttribute("href")) === "https://x.example/a@b.example",
);
await btn("Send similar").click();
await page.locator(".state .copied").waitFor();
ok(
  "copied",
  /ola@x\.example/.test(await val("to")) &&
    (await val("subject")) === "Offer" &&
    /^Write to/.test(await val("text")) &&
    !(await page.locator(".attached .file").count()) &&
    /Files are not copied/.test(await page.locator(".state").innerText()),
);
console.log(await page.locator(".state .copied").innerText());
await page.screenshot({ path: folder + "/sim2.png" });
await btn("Close").click();
await page.waitForTimeout(400);
ok("no change, no draft", !(await page.locator("#toast", { hasText: "Draft saved" }).isVisible()));
await page.locator(".row.mail", { hasText: "Offer" }).first().click({ button: "right" });
await item("Send similar").click();
await page.locator(".state .copied").waitFor();
await page.fill("[name=subject]", "Offer 2");
await btn("Send").click();
await toast("Sent");
await goTo("g/6");
await page.evaluate((target) => {
  location.hash = target;
}, sent);
await page.locator(".row.mail", { hasText: "Offer 2" }).first().click();
await page.locator(".tos").waitFor();
ok("no old file", !(await page.locator(".files .file").count()));
await page.locator(".tos .addr").first().click();
console.log(await page.getByRole("menuitem").allInnerTexts());
await page.screenshot({ path: folder + "/sim3.png" });
await item("Copy address").click();
await toast("Address copied");
ok("copy", (await page.evaluate(() => navigator.clipboard.readText())) === "ola@x.example");
await page.locator(".text .addr").click();
await item("Write new mail").click();
await page.locator("form.compose").waitFor();
ok("write to it", (await val("to")) === "help@x.example" && (await val("text")) === "");
await btn("Close").click();
await goTo("g/6");
await page.locator(".row.group").first().click();
await page.locator(".row.mail").first().click();
await page.locator(".whom").waitFor();
ok("not my mail: no Send similar", !(await btn("Send similar").count()));
await page.locator(".whom").click();
await item("Find mail from this address").click();
await page.waitForTimeout(600);
ok("find", (await page.locator("#q").inputValue()).includes("@"));
await page.locator("#q").fill("");
await page.keyboard.press("Enter");
await goTo("g/1");
await page.locator(".row.group").first().click();
await page.locator(".row.mail").first().click();
await page.locator(".whom").click();
ok("suspicious: no Write", !(await item("Write new mail").count()) && (await item("Copy address").count()) === 1);
await page.keyboard.press("Escape");
await page.setViewportSize({ width: 420, height: 800 });
await page.evaluate((target) => {
  location.hash = target;
}, sent);
await page.locator(".row.mail", { hasText: "Offer" }).first().click();
await btn("Send similar").click();
await page.locator(".state .copied").waitFor();
console.log(
  await page.evaluate(() => {
    const node = document.querySelector("#draft");
    const rect = node.getBoundingClientRect().right;
    return (
      node.scrollWidth +
      "/" +
      node.clientWidth +
      " " +
      [...node.querySelectorAll("*")]
        .filter((oneNode) => oneNode.getBoundingClientRect().right > rect + 1)
        .map((oneNode) => oneNode.tagName + "." + oneNode.className)
        .join(" ")
    );
  }),
);
ok(
  "no side scroll",
  await page.evaluate(() => {
    const node = document.querySelector("#draft");
    return node.scrollWidth <= node.clientWidth + 1;
  }),
);
await page.screenshot({ path: folder + "/sim4.png" });
await browser.close();
