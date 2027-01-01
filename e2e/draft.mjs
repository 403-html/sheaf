import { chromium } from "playwright";
const [, , out, url] = process.argv;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1300, height: 680 } });
page.setDefaultTimeout(6000);
page.on("pageerror", (error) => console.log("PAGEERROR", error.message));
page.on("dialog", (error) => {
  console.log("asked:", error.message());
  error.accept();
});
const toast = (text) => page.locator("#toast", { hasText: text }).waitFor();
const btn = (name) => page.locator("#draft").getByRole("button", { name: name, exact: true });
const files = async () =>
  (await page.locator(".attached .file").allInnerTexts()).map((one) => one.replace(/\s+/g, " ")).join(" | ");
await page.goto(url);
await toast("new");
await page.locator("#hint button").click();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.locator("form.compose").waitFor();
await btn("Close").click();
await page.waitForTimeout(200);
console.log("empty closes:", await page.locator("#draft").isHidden());
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=to]", "ola@x.example");
await page.fill("[name=subject]", "Trip");
await page.fill("[name=text]", "See the files");
await page.setInputFiles("#draft input[type=file]", [
  { name: "plan.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(70000, 7) },
  { name: "map.png", mimeType: "image/png", buffer: Buffer.alloc(1200, 1) },
]);
console.log("files:", await files());
await page.screenshot({ path: out + "/draft1.png" });
await btn("Close").click();
await page.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
const part = page.locator('#side a.nav[href="#drafts"]');
await part.click();
await page.locator(".row.mail").first().waitFor();
await page.locator(".row.mail").first().click();
await page.locator("form.compose").waitFor();
console.log(
  "reopened:",
  await page.inputValue("[name=to]"),
  "/",
  await page.inputValue("[name=subject]"),
  "/",
  await page.inputValue("[name=text]"),
  "/",
  await files(),
);
await btn("Close").click();
await page.waitForTimeout(250);
console.log("no change, no save:", await page.locator(".row.mail").count());
await page.locator(".row.mail").first().click();
await page.locator("form.compose").waitFor();
await page.locator(".attached button").last().click();
console.log("removed one:", await files());
await page.fill("[name=text]", "Final");
await btn("Send").click();
await toast("Sent");
await page.waitForTimeout(400);
console.log("drafts left:", await page.locator(".row.mail").count());
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=text]", "junk");
await page.setInputFiles("#draft input[type=file]", {
  name: "big.bin",
  mimeType: "",
  buffer: Buffer.alloc(21 * 1024 * 1024),
});
await toast("too big");
await btn("Discard").click();
await page.locator("dialog.box").getByRole("button", { name: "Discard", exact: true }).click();
const start = Date.now();
await page
  .locator("#draft")
  .waitFor({ state: "hidden" })
  .catch(() => {});
console.log("discarded:", await page.locator("#draft").isHidden(), Date.now() - start, "ms");
await browser.close();
