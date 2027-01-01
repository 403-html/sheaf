import { expect, waitFor } from "storybook/test";

import { appIn, opened } from "./app.js";

export default {
  title: "Page/Mail and draft",
  args: { width: 1400, height: 860, address: "inbox" },
  parameters: { layout: "fullscreen" },
  render: appIn,
};
// Writes a mail, and opens another one next to it.
const both = async (canvasElement) => {
  const app = await opened(canvasElement);
  await app.click("#new button");
  (await app.wait("[name=subject]")).value = "Holiday";
  app.find("[name=subject]").dispatchEvent(new Event("input", { bubbles: true }));
  return app;
};
const openMail = async (app) => {
  await app.click("#list .row.mail");
  await app.wait("#read h2");
  await app.settled();
};
const sees = (app, shown, hidden) =>
  waitFor(() => {
    for (const selector of shown) expect(app.find(selector), selector).toBeTruthy();
    for (const selector of hidden) expect(app.find(selector), selector).toBeUndefined();
  });

export const Above = {
  play: async ({ canvasElement }) => {
    const app = await both(canvasElement);
    sees(app, ["#draft"], ["#read"]);
    await openMail(app);
    const [read, draft] = [app.place("#read"), app.place("#draft")];
    expect(read.bottom).toBeLessThanOrEqual(draft.top);
    expect(read.left).toBeCloseTo(draft.left, 0);
  },
};
export const SideBySide = {
  args: { width: 1920, height: 1000 },
  play: async ({ canvasElement }) => {
    const app = await both(canvasElement);
    await openMail(app);
    const [read, draft] = [app.place("#read"), app.place("#draft")];
    expect(read.right).toBeLessThanOrEqual(draft.left);
    expect(read.top).toBeCloseTo(draft.top, 0);
    // The bar has one line. The address is under the name, and leaves space for the date.
    expect(app.place("#read .tools").height).toBeCloseTo(app.place("#draft .bar").height, 0);
    expect(app.find("#read .tools button", "More")).toBeTruthy();
    expect(app.place("#read .date").right).toBeLessThanOrEqual(read.right);
    expect(app.place("#read .whom .dim").top).toBeGreaterThanOrEqual(app.place("#read .whom b").bottom);
    expect(app.place("#read .whom").right).toBeLessThanOrEqual(app.place("#read .date").left);
    // The address stays in its place: the name, the arrow, and then the next button.
    const [writer, name, arrow] = ["", " .name", " .turn"].map((part) => app.place("#draft .writer" + part));
    const next = app.find("#draft .writer").parentElement.querySelector(".ib").getBoundingClientRect();
    expect(writer.right).toBeLessThanOrEqual(next.left);
    expect(name.right).toBeLessThanOrEqual(arrow.left + 1);
    expect(Math.abs(arrow.top + arrow.height / 2 - writer.top - writer.height / 2)).toBeLessThan(4);
  },
};
// In a narrow window, a small draft is a bar at the bottom.
export const Narrow = {
  args: { width: 1000, height: 760 },
  play: async ({ canvasElement }) => {
    const app = await both(canvasElement);
    await sees(app, ["#draft"], ["#list", "#dock", "#read"]);
    await app.click("#draft .shrink");
    await sees(app, ["#list", "#dock"], ["#draft"]);
    expect(app.find("#dock").textContent).toContain("Holiday");
    await openMail(app);
    await sees(app, ["#read", "#dock"], ["#list"]);
    await app.click("#dock");
    await sees(app, ["#read", "#draft"], ["#dock"]);
    await app.goTo("g/3");
    await sees(app, ["#list", "#dock"], ["#draft"]);
    await app.size(420, 700);
    await app.click("#dock");
    await sees(app, ["#draft"], ["#list"]);
    await app.size(1400, 860);
    await sees(app, ["#list", "#draft"], ["#dock"]); // a large window shows all again
  },
};
