// Makes the pictures of the README from the demo: node pictures/make.mjs <folder> <link of "sheaf -no-open demo">
import { chromium } from "playwright";
const [to, url] = process.argv.slice(2);
const b = await chromium.launch();
const size = { width: 1300, height: 800 };
const p = await b.newPage({ viewport: size, deviceScaleFactor: 2 });
p.setDefaultTimeout(15000);
const post = (u, d) =>
  p.evaluate(
    ([u, d]) =>
      fetch("/api/" + u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(d) }),
    [u, d],
  );
await p.goto(url);
await p.locator("#toast", { hasText: "new" }).waitFor();
for (const Name of ["Security", "HR", "Bank"]) await post("builtin", { Name, auto: true });
for (const Name of ["Health", "Government", "School"]) await post("builtin", { Name, off: true });
await post("pref", { Name: "intro", Value: "2" });
await post("pref", { Name: "look", Value: JSON.stringify({ quick: true }) });
await p.reload();
await p.locator("#list .row.group").first().waitFor();
await p.waitForTimeout(4500);
await p.mouse.move(700, 5);

const parts = {};
const shot = async (name, box) => {
  const png = await p.screenshot(box ? { clip: box } : {});
  parts[name] = { box, src: "data:image/png;base64," + png.toString("base64") };
};
await shot("app");
const row = p.locator(".row.group").first();
const r = await row.boundingBox();
await shot("row", r);
await row.click({ button: "right", position: { x: r.width * 0.47, y: r.height - 4 } });
await p.waitForTimeout(300);
await shot("menu", await p.locator("#menu").boundingBox());
await p.getByRole("menuitem", { name: "Archive once" }).click();
await p.locator("#toast", { hasText: "archived" }).waitFor();
await p.waitForTimeout(400);
await shot("toast", await p.locator("#toast").boundingBox());

// One mail, for the guide.
await p.setViewportSize({ width: 1480, height: 860 });
await p.locator("#toast button").last().click();
await p.waitForTimeout(3500);
await p.locator(".row.group", { hasText: "Tech Digest" }).first().click();
await p.locator(".row.mail").first().click();
await p.locator("#read iframe").waitFor();
await p.waitForTimeout(900);
await p.mouse.move(700, 5);
await p.screenshot({ path: to + "/mail.png" });

// The app lies on a table, and the parts that matter float above it. The background is clear, for light and dark pages.
const part = (name, z, round, right = 0) => {
  const { box: c, src } = parts[name];
  return `<img src="${src}" style="left:${c.x + right}px;top:${c.y}px;width:${c.width}px;--z:${z}px;border-radius:${round}px">`;
};
const c = parts.row.box;
const q = await b.newPage({ viewport: { width: 1600, height: 1010 }, deviceScaleFactor: 1.25 });
await q.setContent(`<style>body{margin:0;perspective:2600px;perspective-origin:50% 0;overflow:hidden;height:1010px;mask-image:linear-gradient(#000 80%,#0000)}
#plane{position:absolute;left:150px;top:95px;width:1300px;height:800px;transform-style:preserve-3d;transform:rotateX(46deg) rotateZ(-28deg)}
#plane>*{position:absolute}#app{left:0;top:0;width:1300px;border-radius:16px;outline:1px solid #3d3b40;box-shadow:-20px 30px 50px #0007}
#hole{left:${c.x}px;top:${c.y}px;width:${c.width}px;height:${c.height}px;background:#1b1c1d;box-shadow:inset 0 4px 10px #0006}
img[style]{transform:translateZ(var(--z));outline:1px solid #6b6470;box-shadow:calc(var(--z)*-.5) calc(var(--z)*.8) calc(var(--z)*.7) #000a}</style>
<div id="plane"><img id="app" src="${parts.app.src}"><div id="hole"></div>${part("row", 40, 10)}${part("menu", 95, 12, 38)}${part("toast", 70, 40)}</div>`);
await q.waitForTimeout(500);
await q.screenshot({ path: to + "/hero.png", omitBackground: true });
await b.close();
