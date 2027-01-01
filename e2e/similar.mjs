import { chromium } from "playwright";
const [S, url] = process.argv.slice(2);
const b = await chromium.launch();
const c = await b.newContext({
  viewport: { width: 1400, height: 800 },
  permissions: ["clipboard-read", "clipboard-write"],
});
const p = await c.newPage();
p.setDefaultTimeout(20000);
const ok = (n, v) => {
  console.log(v ? "ok  " : "FAIL", n);
  if (!v) process.exitCode = 1;
};
p.on("pageerror", (e) => ok("page error " + e.message, false));
p.on("console", (m) => m.type() === "error" && ok("console " + m.text(), false));
p.on("dialog", (d) => {
  console.log("asked", d.message());
  d.accept();
});
const toast = (s) => p.locator("#toast", { hasText: s }).waitFor();
const btn = (n) => p.locator("#desk").getByRole("button", { name: n, exact: true });
const val = (n) => p.locator(`#draft [name=${n}]`).inputValue();
const item = (n) => p.getByRole("menuitem", { name: n });
const go = async (h) => {
  await p.evaluate((h) => {
    location.hash = h;
  }, encodeURIComponent(h));
  await p.waitForTimeout(600);
};
await p.goto(url);
await toast("new");
await p.locator("#hint button").click();
await p.locator("#new").getByRole("button", { name: "Write" }).click();
await p.locator("form.compose").waitFor();
ok(
  "a new mail says Draft",
  /Draft, not sent/.test(await p.locator("#draft .state").innerText()) && !(await p.locator(".state .copied").count()),
);
await p.fill("[name=to]", "Ola <ola@x.example>");
await p.fill("[name=subject]", "Offer");
await p.fill("[name=text]", "Write to help@x.example or see https://x.example/a@b.example now");
await p.setInputFiles("#draft input[type=file]", [
  { name: "plan.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(9000, 7) },
]);
await btn("Send").click();
await toast("Sent");
const sent = await p.evaluate(() =>
  [...document.querySelectorAll("#side a")].find((a) => a.title === "Sent")?.getAttribute("href"),
);
console.log(sent);
await p.evaluate((h) => {
  location.hash = h;
}, sent);
await p.locator(".row.mail", { hasText: "Offer" }).first().click();
await p.locator(".tos").waitFor();
await p.screenshot({ path: S + "/sim1.png" });
ok("the writer is me", /^me/.test(await p.locator(".whom").innerText()));
ok(
  "text address and link",
  (await p.locator(".text .addr").innerText()) === "help@x.example" &&
    (await p.locator(".text a").getAttribute("href")) === "https://x.example/a@b.example",
);
await btn("Send similar").click();
await p.locator(".state .copied").waitFor();
ok(
  "copied",
  /ola@x\.example/.test(await val("to")) &&
    (await val("subject")) === "Offer" &&
    /^Write to/.test(await val("text")) &&
    !(await p.locator(".attached .file").count()) &&
    /Files are not copied/.test(await p.locator(".state").innerText()),
);
console.log(await p.locator(".state .copied").innerText());
await p.screenshot({ path: S + "/sim2.png" });
await btn("Close").click();
await p.waitForTimeout(400);
ok("no change, no draft", !(await p.locator("#toast", { hasText: "Draft saved" }).isVisible()));
await p.locator(".row.mail", { hasText: "Offer" }).first().click({ button: "right" });
await item("Send similar").click();
await p.locator(".state .copied").waitFor();
await p.fill("[name=subject]", "Offer 2");
await btn("Send").click();
await toast("Sent");
await go("g/6");
await p.evaluate((h) => {
  location.hash = h;
}, sent);
await p.locator(".row.mail", { hasText: "Offer 2" }).first().click();
await p.locator(".tos").waitFor();
ok("no old file", !(await p.locator(".files .file").count()));
await p.locator(".tos .addr").first().click();
console.log(await p.getByRole("menuitem").allInnerTexts());
await p.screenshot({ path: S + "/sim3.png" });
await item("Copy address").click();
await toast("Address copied");
ok("copy", (await p.evaluate(() => navigator.clipboard.readText())) === "ola@x.example");
await p.locator(".text .addr").click();
await item("Write new mail").click();
await p.locator("form.compose").waitFor();
ok("write to it", (await val("to")) === "help@x.example" && (await val("text")) === "");
await btn("Close").click();
await go("g/6");
await p.locator(".row.group").first().click();
await p.locator(".row.mail").first().click();
await p.locator(".whom").waitFor();
ok("not my mail: no Send similar", !(await btn("Send similar").count()));
await p.locator(".whom").click();
await item("Find mail from this address").click();
await p.waitForTimeout(600);
ok("find", (await p.locator("#q").inputValue()).includes("@"));
await p.locator("#q").fill("");
await p.keyboard.press("Enter");
await go("g/1");
await p.locator(".row.group").first().click();
await p.locator(".row.mail").first().click();
await p.locator(".whom").click();
ok("suspicious: no Write", !(await item("Write new mail").count()) && (await item("Copy address").count()) === 1);
await p.keyboard.press("Escape");
await p.setViewportSize({ width: 420, height: 800 });
await p.evaluate((h) => {
  location.hash = h;
}, sent);
await p.locator(".row.mail", { hasText: "Offer" }).first().click();
await btn("Send similar").click();
await p.locator(".state .copied").waitFor();
console.log(
  await p.evaluate(() => {
    const r = document.querySelector("#draft");
    const w = r.getBoundingClientRect().right;
    return (
      r.scrollWidth +
      "/" +
      r.clientWidth +
      " " +
      [...r.querySelectorAll("*")]
        .filter((e) => e.getBoundingClientRect().right > w + 1)
        .map((e) => e.tagName + "." + e.className)
        .join(" ")
    );
  }),
);
ok(
  "no side scroll",
  await p.evaluate(() => {
    const r = document.querySelector("#draft");
    return r.scrollWidth <= r.clientWidth + 1;
  }),
);
await p.screenshot({ path: S + "/sim4.png" });
await b.close();
