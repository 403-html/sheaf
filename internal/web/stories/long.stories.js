import { expect, waitFor } from "storybook/test";

import { appIn, opened } from "./app.js";

export default {
  title: "Page/Long list",
  args: { width: 1300, height: 700, address: "inbox" },
  parameters: { layout: "fullscreen" },
  render: appIn,
};
const MOST_DRAWN = 80;
const ALL = 1200;
const numberOf = (row) => Number(row.getAttribute("aria-rowindex")) - 2;
// Only some rows are in the page, in one piece and with one height. Gives the numbers of the rows in sight.
const inSight = (app) => {
  const box = app.place("#list .scroll");
  const head = app.place("#list .th");
  const rows = app.all("#list .row.mail");
  expect(rows.length).toBeGreaterThan(0);
  expect(rows.length).toBeLessThanOrEqual(MOST_DRAWN);
  expect(new Set(rows.map((row) => row.getBoundingClientRect().height)).size).toBe(1);
  expect(rows.map(numberOf)).toEqual(rows.map((_, i) => numberOf(rows[0]) + i));
  return rows
    .filter((row) => row.getBoundingClientRect().bottom > head.bottom && row.getBoundingClientRect().top < box.bottom)
    .map(numberOf);
};
const total = (app) => Number(app.find("#list .table").getAttribute("aria-rowcount")) - 1;
const scroll = async (app, top) => {
  app.find("#list .scroll").scrollTop = top;
  await app.settled();
};

export const LoadsDuringTheScroll = {
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await app.wait("#list .row.mail");
    const { server } = app.frame;
    app.frame.server = (name, query, body) => {
      if (name === "mails" && query.get("offset") === "200") throw new Error("no connection");
      return server(name, query, body);
    };
    await scroll(app, 1e7);
    await app.wait("#toast.bad");
    expect(total(app)).toBe(200); // a failed load keeps the mails
    app.frame.server = server;
    await app.click("#list .more button");
    await waitFor(
      async () => {
        await scroll(app, 1e7);
        expect(app.find("#list .more")).toBeUndefined();
      },
      { timeout: 8000 },
    );
    await scroll(app, 1e7);
    expect(total(app)).toBe(ALL);
    await waitFor(() => expect(inSight(app).at(-1)).toBe(ALL - 1));
  },
};
export const KeepsItsPlace = {
  play: async ({ canvasElement }) => {
    const app = await opened(canvasElement);
    await app.wait("#list .row.mail");
    await scroll(app, 5000);
    const [first] = inSight(app);
    expect(first).toBeGreaterThan(50);
    const isSame = () => waitFor(() => expect(Math.abs(inSight(app)[0] - first)).toBeLessThan(3));
    const middle = () => app.all("#list .row.mail").find((row) => numberOf(row) === first + 3);
    middle().querySelector(".tick").click();
    await app.settled();
    expect(inSight(app)[0]).toBe(first);
    middle().querySelector(".tick").click();
    middle().click();
    await app.wait("#read .text, #read iframe");
    app.view.document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
    await waitFor(() => expect(inSight(app)).toContain(numberOf(app.find("#list .row.at")))); // the next mail is in sight
    await app.click("#read .bar button", "Close");
    await isSame();
    await app.size(390, 800);
    await isSame(); // also with the other height of a row
    await app.size(1300, 700);
    await app.click('#list [data-sort="from"]');
    await waitFor(() => expect(app.find("#list .scroll").scrollTop).toBe(0));
    await waitFor(() => expect(inSight(app)[0]).toBe(0));
  },
};
