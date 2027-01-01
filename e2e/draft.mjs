import { chromium } from "playwright";
const [, , out, url] = process.argv;
const b = await chromium.launch();
const pg = await b.newPage({ viewport: { width: 1300, height: 680 } });
pg.setDefaultTimeout(6000);
pg.on("pageerror", (e) => console.log("PAGEERROR", e.message));
pg.on("dialog", (d) => {
  console.log("asked:", d.message());
  d.accept();
});
const t = (s) => pg.locator("#toast", { hasText: s }).waitFor();
const btn = (n) => pg.locator("#draft").getByRole("button", { name: n, exact: true });
const files = async () =>
  (await pg.locator(".attached .file").allInnerTexts()).map((x) => x.replace(/\s+/g, " ")).join(" | ");
await pg.goto(url);
await t("new");
await pg.locator("#hint button").click();
await pg.locator("#new").getByRole("button", { name: "Write" }).click();
await pg.locator("form.compose").waitFor();
await btn("Close").click();
await pg.waitForTimeout(200);
console.log("empty closes:", await pg.locator("#draft").isHidden());
await pg.locator("#new").getByRole("button", { name: "Write" }).click();
await pg.fill("[name=to]", "ola@x.example");
await pg.fill("[name=subject]", "Trip");
await pg.fill("[name=text]", "See the files");
await pg.setInputFiles("#draft input[type=file]", [
  { name: "plan.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(70000, 7) },
  { name: "map.png", mimeType: "image/png", buffer: Buffer.alloc(1200, 1) },
]);
console.log("files:", await files());
await pg.screenshot({ path: out + "/draft1.png" });
await btn("Close").click();
await pg.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await t("Draft saved");
const dr = pg.locator('#side a.nav[href="#drafts"]');
await dr.click();
await pg.locator(".row.mail").first().waitFor();
await pg.locator(".row.mail").first().click();
await pg.locator("form.compose").waitFor();
console.log(
  "reopened:",
  await pg.inputValue("[name=to]"),
  "/",
  await pg.inputValue("[name=subject]"),
  "/",
  await pg.inputValue("[name=text]"),
  "/",
  await files(),
);
await btn("Close").click();
await pg.waitForTimeout(250);
console.log("no change, no save:", await pg.locator(".row.mail").count());
await pg.locator(".row.mail").first().click();
await pg.locator("form.compose").waitFor();
await pg.locator(".attached button").last().click();
console.log("removed one:", await files());
await pg.fill("[name=text]", "Final");
await btn("Send").click();
await t("Sent");
await pg.waitForTimeout(400);
console.log("drafts left:", await pg.locator(".row.mail").count());
await pg.locator("#new").getByRole("button", { name: "Write" }).click();
await pg.fill("[name=text]", "junk");
await pg.setInputFiles("#draft input[type=file]", {
  name: "big.bin",
  mimeType: "",
  buffer: Buffer.alloc(21 * 1024 * 1024),
});
await t("too big");
await btn("Discard").click();
await pg.locator("dialog.box").getByRole("button", { name: "Discard", exact: true }).click();
const t0 = Date.now();
await pg
  .locator("#draft")
  .waitFor({ state: "hidden" })
  .catch(() => {});
console.log("discarded:", await pg.locator("#draft").isHidden(), Date.now() - t0, "ms");
await b.close();
