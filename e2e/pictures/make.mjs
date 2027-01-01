// Makes the pictures of the README from the demo: node pictures/make.mjs <folder> <link of "sheaf -no-open demo">
import { chromium } from "playwright";
const [to, url] = process.argv.slice(2);
const browser = await chromium.launch();
const size = { width: 1300, height: 800 };
const page = await browser.newPage({ viewport: size, deviceScaleFactor: 2 });
page.setDefaultTimeout(15000);
const post = (address, data) =>
  page.evaluate(
    ([oneAddress, value]) =>
      fetch("/api/" + oneAddress, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(value),
      }),
    [address, data],
  );
await page.goto(url);
await page.locator("#toast", { hasText: "new" }).waitFor();
for (const Name of ["Security", "HR", "Bank"]) await post("builtin", { Name, auto: true });
for (const Name of ["Health", "Government", "School"]) await post("builtin", { Name, off: true });
await post("pref", { Name: "intro", Value: "2" });
await post("pref", { Name: "look", Value: JSON.stringify({ quick: true }) });
await page.reload();
await page.locator("#list .row.group").first().waitFor();
await page.waitForTimeout(4500);
await page.mouse.move(700, 5);

const parts = {};
const shot = async (name, box) => {
  const png = await page.screenshot(box ? { clip: box } : {});
  parts[name] = { box, src: "data:image/png;base64," + png.toString("base64") };
};
await shot("app");
const row = page.locator(".row.group").first();
const oneBox = await row.boundingBox();
await shot("row", oneBox);
await row.click({ button: "right", position: { x: oneBox.width * 0.47, y: oneBox.height - 4 } });
await page.waitForTimeout(300);
await shot("menu", await page.locator("#menu").boundingBox());
await page.getByRole("menuitem", { name: "Archive once" }).click();
await page.locator("#toast", { hasText: "archived" }).waitFor();
await page.waitForTimeout(400);
await shot("toast", await page.locator("#toast").boundingBox());

// One mail, for the guide.
await page.setViewportSize({ width: 1480, height: 860 });
await page.locator("#toast button").last().click();
await page.waitForTimeout(3500);
await page.locator(".row.group", { hasText: "Tech Digest" }).first().click();
await page.locator(".row.mail").first().click();
await page.locator("#read iframe").waitFor();
await page.waitForTimeout(900);
await page.mouse.move(700, 5);
await page.screenshot({ path: to + "/mail.png" });

// The app lies on a table, and the parts that matter float above it. The background is clear, for light and dark pages.
const part = (name, width, round, right = 0) => {
  const { box: otherPart, src } = parts[name];
  return `<img src="${src}" style="left:${otherPart.x + right}px;top:${otherPart.y}px;width:${otherPart.width}px;--z:${width}px;border-radius:${round}px">`;
};
const onePart = parts.row.box;
const otherPage = await browser.newPage({ viewport: { width: 1600, height: 1010 }, deviceScaleFactor: 1.25 });
await otherPage.setContent(`<style>body{margin:0;perspective:2600px;perspective-origin:50% 0;overflow:hidden;height:1010px;mask-image:linear-gradient(#000 80%,#0000)}
#plane{position:absolute;left:150px;top:95px;width:1300px;height:800px;transform-style:preserve-3d;transform:rotateX(46deg) rotateZ(-28deg)}
#plane>*{position:absolute}#app{left:0;top:0;width:1300px;border-radius:16px;outline:1px solid #3d3b40;box-shadow:-20px 30px 50px #0007}
#hole{left:${onePart.x}px;top:${onePart.y}px;width:${onePart.width}px;height:${onePart.height}px;background:#1b1c1d;box-shadow:inset 0 4px 10px #0006}
img[style]{transform:translateZ(var(--z));outline:1px solid #6b6470;box-shadow:calc(var(--z)*-.5) calc(var(--z)*.8) calc(var(--z)*.7) #000a}</style>
<div id="plane"><img id="app" src="${parts.app.src}"><div id="hole"></div>${part("row", 40, 10)}${part("menu", 95, 12, 38)}${part("toast", 70, 40)}</div>`);
await otherPage.waitForTimeout(500);
await otherPage.screenshot({ path: to + "/hero.png", omitBackground: true });
await browser.close();
