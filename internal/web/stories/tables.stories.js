import { expect, waitFor } from "storybook/test";

import { avatar, el, iconBtn, pattern, table, tick, twoLines } from "../static/base/ui.js";
import { pane, placeOf } from "./show.js";

export default { title: "Table" };

const ROWS = [
  ["GitHub", "notifications@github.com", "run failed", 480],
  ["Jira", "jira@acme.example", "status changed", 640],
  ["Anna", "anna@acme.example", "lunch", 3],
];
const cols = [
  { at: "lead", w: "26px", text: tick(false, "All"), cell: (row) => tick(false, row[0]) },
  { at: "lead", w: "34px", cell: (row) => avatar(row[0], row[1]) },
  { at: "main", key: "a", text: "Sender", up: true, by: (row) => row[0], cell: (row) => twoLines(row[0], row[1]) },
  { at: "sub", key: "b", text: "Pattern", up: true, by: (row) => row[2], cell: (row) => pattern(row[2]) },
  {
    at: "side",
    w: "60px",
    right: true,
    key: "n",
    text: "Mails",
    by: (row) => row[3],
    cell: (row) => el("span", { class: "num big" }, row[3]),
  },
  {
    at: "acts",
    w: "36px",
    cell: () =>
      el(
        "div",
        { class: "acts" },
        iconBtn("archive", "Archive", () => {}),
      ),
  },
];
const shown = (width, more) => {
  const box = pane(width);
  const draw = (sort) =>
    box.replaceChildren(table({ label: "Example", rows: ROWS, cols, sort, onsort: draw, ...more }));
  draw({ key: "n" });
  return box;
};
const rowsIn = (place) => [...place.querySelectorAll(".row")];
const namesIn = (place) => rowsIn(place).map((row) => row.querySelector(".at-main .cut .cut").textContent);

export const Wide = {
  render: () => shown(1000),
  play: async ({ canvas, canvasElement, userEvent }) => {
    expect(namesIn(canvasElement)).toEqual(["Jira", "GitHub", "Anna"]);
    await userEvent.click(canvas.getByRole("button", { name: "Sender" }));
    expect(namesIn(canvasElement)).toEqual(["Anna", "GitHub", "Jira"]);
    await userEvent.click(canvas.getByRole("button", { name: "Sender" }));
    expect(namesIn(canvasElement)).toEqual(["Jira", "GitHub", "Anna"]);
    const [all, ...boxes] = canvas.getAllByRole("checkbox").map((box) => placeOf(box).left);
    for (const box of boxes) expect(box).toBeCloseTo(all, 0); // the box for all is above the other boxes
  },
};
// The pattern goes below the sender, and nothing is too wide.
export const Narrow = {
  render: () => shown(360),
  play: ({ canvasElement }) => {
    const box = canvasElement.querySelector(".storypane");
    expect(box.scrollWidth).toBeLessThanOrEqual(box.clientWidth);
    for (const row of rowsIn(canvasElement))
      expect(placeOf(row.querySelector(".at-sub")).top).toBeGreaterThanOrEqual(
        placeOf(row.querySelector(".at-main")).bottom - 1,
      );
  },
};
// The line under the new mail does not change the height of a row: a long list counts with one height.
export const NewMail = {
  render: () => shown(1000, { above: (row) => row[3] > 100 }),
  play: ({ canvas, canvasElement }) => {
    const [, last, old] = rowsIn(canvasElement);
    expect(last).toContainElement(canvas.getByText("Above are recent mails"));
    expect(old.querySelector(".recent")).toBeNull();
    expect(new Set(rowsIn(canvasElement).map((row) => placeOf(row).height)).size).toBe(1);
  },
};

const MANY = 5000;
const MOST_DRAWN = 80;
const many = Array.from({ length: MANY }, (_, i) => [`Sender ${i}`, `${i}@shop.example`, "order *", i]);
const indexOf = (row) => Number(row.getAttribute("aria-rowindex")) - 2;
// Only the rows near the visible part are in the page, in one piece and with one height.
const visible = (box) => {
  const all = rowsIn(box);
  const head = placeOf(box.querySelector(".th"));
  expect(all.length).toBeLessThanOrEqual(MOST_DRAWN);
  expect(new Set(all.map((row) => placeOf(row).height)).size).toBe(1);
  expect(all.map(indexOf)).toEqual(all.map((_, i) => indexOf(all[0]) + i));
  return all.filter((row) => placeOf(row).bottom > head.bottom && placeOf(row).top < placeOf(box).bottom).map(indexOf);
};
export const Long = {
  render: () => {
    const box = pane(1000, table({ label: "Long", rows: many, cols, long: true }));
    box.classList.add("low");
    return box;
  },
  play: async ({ canvasElement }) => {
    const box = canvasElement.querySelector(".storypane");
    await waitFor(() => expect(visible(box)[0]).toBe(0));
    box.scrollTop = box.scrollHeight;
    await waitFor(() => expect(visible(box).at(-1)).toBe(MANY - 1));
    box.scrollTop = box.scrollHeight / 2;
    await waitFor(() => expect(visible(box)[0]).toBeGreaterThan(MANY / 3));
    const [before] = visible(box);
    box.style.width = "360px"; // a row has another height now, and the place stays
    await waitFor(() => expect(Math.abs(visible(box)[0] - before)).toBeLessThan(3));
    box.querySelector(".table").show(10);
    await waitFor(() => expect(visible(box)).toContain(10));
  },
};
