import { expect, waitFor } from "storybook/test";

import { appIn, fits, opened } from "./app.js";

export default {
  title: "Page/Layout",
  args: { width: 1400, height: 900, address: "g/3" },
  parameters: { layout: "fullscreen" },
  render: appIn,
};
const phone = { width: 420, height: 800 };
const EDGE = 24; // pixels from a corner to its button

// Close is always the last button in the top right corner.
const closes = async (app, pane) => {
  const box = (await app.wait(pane)).getBoundingClientRect();
  const button = await app.wait(`${pane} .bar button`, "Close");
  const own = button.getBoundingClientRect();
  const all = [...button.closest(".bar").querySelectorAll("button")];
  expect(all.at(-1)).toBe(button);
  for (const one of all) expect(one.getBoundingClientRect().right).toBeLessThanOrEqual(box.right);
  expect(box.right - own.right).toBeLessThan(EDGE);
  expect(own.top - box.top).toBeLessThan(EDGE);
  fits(app, pane);
  button.click();
  await app.gone(pane);
};
const openMail = async (app) => {
  await app.click("#list .row.group");
  await app.click("#list .row.mail");
  await app.wait("#read .text, #read iframe");
  await app.settled();
  const middles = app
    .all("#read .tools button")
    .map((button) => button.getBoundingClientRect())
    .filter(({ width }) => width)
    .map(({ top, height }) => top + height / 2);
  expect(Math.max(...middles) - Math.min(...middles)).toBeLessThan(1); // the bar has one line
  for (const name of ["Reply", "Archive", "Delete"]) expect(app.find("#read .tools button", name), name).toBeTruthy();
};

export const Mail = {
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await openMail(app);
    await closes(app, "#read");
  },
};
export const MailOnPhone = { ...Mail, args: phone };
export const PeopleMail = { ...Mail, args: { address: "g/6" } };
export const PeopleMailOnPhone = { ...Mail, args: { ...phone, address: "g/6" } };
export const Draft = {
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await app.click("#new button");
    await app.wait("form.compose");
    await closes(app, "#draft");
  },
};
export const DraftOnPhone = { ...Draft, args: phone };
export const Rule = {
  args: { address: "rules" },
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await app.click("button", "New rule");
    await app.wait("#read .maker");
    await closes(app, "#read");
  },
};
export const RuleOnPhone = { ...Rule, args: { ...phone, address: "rules" } };

const PAGES = [
  "inbox",
  "g/2",
  "g/3",
  "g/7",
  "log",
  "settings/accounts",
  "settings/layout",
  "settings/transfer",
  "rules",
];
export const AllPages = {
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    for (const address of PAGES) {
      await app.goTo(address);
      fits(app, "#list");
      const tabs = app.find("#list .tabs");
      if (tabs) expect(tabs.scrollHeight, address).toBeLessThanOrEqual(tabs.clientHeight); // no own scroll
    }
    await app.goTo("inbox");
    const all = (await app.wait("#list .th .tick")).getBoundingClientRect().left;
    const one = (await app.wait("#list .row .tick")).getBoundingClientRect().left;
    expect(one).toBeCloseTo(all, 0); // the box for all is above the other boxes
  },
};
export const AllPagesOnPhone = { ...AllPages, args: phone };

export const NewMail = {
  args: { address: "g/6", state: { fresh: { "k6-0": { 1: 1 } }, since: { "k6-0": { 1: 0 } } } },
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await app.wait("#list .recent");
    const heights = app.all("#list .row.group").map((row) => row.getBoundingClientRect().height);
    expect(heights.length).toBeGreaterThan(1);
    expect(new Set(heights).size).toBe(1);
  },
};

// The hint points to its line in the menu, also after a change of the size.
const pointsTo = (app, address) =>
  waitFor(() => {
    const line = app.place(`#side a[href="#${address}"]`);
    const side = app.place("#side");
    const hint = app.find("#hint");
    const middle = line.top + line.height / 2;
    const tip = hint.getBoundingClientRect().top + parseFloat(hint.style.getPropertyValue("--tip")) + 6;
    expect(Math.abs(tip - middle)).toBeLessThan(4);
    expect(middle).toBeGreaterThan(side.top);
    expect(middle).toBeLessThan(side.bottom);
  });
export const Hints = {
  args: { state: { prefs: {} } },
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await pointsTo(app, "inbox");
    await app.click("#hint button");
    for (const [width, height] of [
      [1920, 1000],
      [1100, 560],
      [800, 700],
      [1400, 900],
    ]) {
      await app.size(width, height);
      await pointsTo(app, "starred");
    }
  },
};
