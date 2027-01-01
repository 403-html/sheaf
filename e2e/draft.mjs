// A mail with a file: save it, open it again, and send it.
import { chromium } from "playwright";

import { ready } from "./lib/ready.mjs";

const [folder, url] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
page.setDefaultTimeout(8000);
const ok = (name, passed, details = "") => {
  console.log(passed ? "ok  " : "FAIL", name, passed ? "" : details);
  if (!passed) process.exitCode = 1;
};
page.on("pageerror", (error) => ok("page error " + error.message, false));
const toast = (text) => page.locator("#toast", { hasText: text }).waitFor();
const button = (name) => page.locator("#draft").getByRole("button", { name, exact: true });
const trips = page.locator(".row.mail", { hasText: "Trip" });
await page.goto(url);
await ready(page);
await page.locator("#hint button").click();
await page.locator("#new").getByRole("button", { name: "Write" }).click();
await page.fill("[name=to]", "ola@x.example");
await page.fill("[name=subject]", "Trip");
await page.fill("[name=text]", "See the file");
await page.setInputFiles("#draft input[type=file]", {
  name: "plan.pdf",
  mimeType: "application/pdf",
  buffer: Buffer.alloc(70000, 7),
});
await button("Close").click();
await page.locator("dialog.box").getByRole("button", { name: "Save draft" }).click();
await toast("Draft saved");
await page.locator('#side a.nav[href="#drafts"]').click();
await trips.click();
await page.locator("form.compose").waitFor();
await page.locator(".attached .file").waitFor();
const values = [];
for (const name of ["to", "subject", "text"]) values.push((await page.inputValue(`[name=${name}]`)).trim());
ok("the draft has all its text", values.join("|") === "ola@x.example|Trip|See the file", values.join("|"));
ok("and its file", /plan\.pdf/.test(await page.locator(".attached").innerText()));
await page.screenshot({ path: folder + "/draft.png" });
await button("Send").click();
await page.locator("#toast", { hasText: /^Sent/ }).waitFor();
await trips.waitFor({ state: "detached" });
ok("no draft is left", (await trips.count()) === 0);
await page.locator('#side a.nav[href="#sent"]').click();
await trips.waitFor();
ok("the mail is in Sent", (await trips.count()) === 1);
await browser.close();
