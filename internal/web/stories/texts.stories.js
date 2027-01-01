import { expect, fn } from "storybook/test";

import { avatar, chip, empty, note, pattern, skeleton } from "../static/base/ui.js";
import { pane, placeOf, set } from "./show.js";

export default { title: "Texts" };

const isInside = (box) => expect(box.scrollWidth).toBeLessThanOrEqual(box.clientWidth);

export const Pattern = {
  render: () =>
    set(pattern("review requested on pull request *"), pattern("? replied to your comment in **"), pattern("? **")),
  play: ({ canvasElement }) => {
    const [word, hole] = canvasElement.querySelectorAll(".pattern, .hole");
    expect(getComputedStyle(hole).color).not.toBe(getComputedStyle(word).color);
  },
};
export const Chips = {
  render: () => set(["grey", "red", "green", "amber", "blue"].map((color) => chip(color, color))),
};
export const Avatar = {
  render: () => set(["Anna Kowalska", "GitHub", "Żółw", ""].map((name) => avatar(name, name))),
  play: ({ canvasElement }) => {
    const all = [...canvasElement.querySelectorAll(".av")];
    expect(all.map((one) => one.textContent)).toEqual(["AK", "G", "Ż", "?"]);
    for (const one of all) {
      isInside(one);
      expect(placeOf(one).width).toBe(placeOf(one).height);
    }
  },
};
export const Note = {
  render: () =>
    set(
      note("protected", "Bank"),
      note("suspicious", "The domain looks like github", "warn"),
      note("ok", "This sender also writes to your inbox", "good"),
    ),
};
export const NoteInNarrowPane = {
  render: () => pane(240, note("suspicious", "The domain looks like github, but it is another one", "warn")),
  play: ({ canvasElement }) => isInside(canvasElement.querySelector(".storypane")),
};
export const Empty = {
  args: { onclick: fn() },
  render: ({ onclick }) => pane(420, empty("ok", "All done", "New mail comes here.", ["Show the inbox", onclick])),
  play: async ({ canvas, canvasElement, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button"));
    expect(args.onclick).toHaveBeenCalledOnce();
    const box = placeOf(canvasElement.querySelector(".storypane"));
    const title = placeOf(canvas.getByRole("heading"));
    expect(title.left - box.left).toBeCloseTo(box.right - title.right, 0); // in the middle
  },
};
export const Skeleton = {
  render: () => pane(420, skeleton(4)),
  play: ({ canvas, canvasElement }) => {
    expect(canvas.getByRole("status").children).toHaveLength(4);
    isInside(canvasElement.querySelector(".storypane"));
  },
};
