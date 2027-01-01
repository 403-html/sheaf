import { expect, fn, screen, waitFor } from "storybook/test";

import { actions, context, el, iconBtn, toast } from "../static/base/ui.js";
import { isInWindow, placeOf, set } from "./show.js";

export default { title: "Popups", args: { run: fn() } };

const items = (run) => [
  { icon: "archive", text: "Archive", run },
  { icon: "star", text: "Star", on: true, run },
  { icon: "remove", text: "Delete", line: true, run },
];
export const Tip = {
  render: () => {
    const box = set(iconBtn("archive", "A tip at the edge stays in the window", () => {}));
    box.classList.add("atend");
    return box;
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.hover(canvas.getByRole("button"));
    const tip = document.querySelector("#tip");
    await waitFor(() => expect(tip).toBeVisible());
    expect(isInWindow(tip)).toBe(true);
    expect(placeOf(tip).bottom).toBeLessThanOrEqual(placeOf(canvas.getByRole("button")).top);
  },
};
export const Menu = {
  render: ({ run }) => set(iconBtn("more", "More", (event) => actions(event.currentTarget, items(run)))),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button"));
    const menu = await screen.findByRole("menu");
    expect(isInWindow(menu)).toBe(true);
    await userEvent.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(args.run).toHaveBeenCalledOnce();
    await waitFor(() => expect(menu).not.toBeVisible());
  },
};
export const ContextMenu = {
  render: ({ run }) =>
    el(
      "div",
      { class: "row card", tabindex: 0, oncontextmenu: (event) => context(event, () => items(run)) },
      "Right click",
    ),
  play: async ({ canvas, userEvent }) => {
    const row = canvas.getByText("Right click");
    const corner = { clientX: innerWidth - 4, clientY: innerHeight - 4 };
    await userEvent.pointer({ keys: "[MouseRight]", target: row, coords: corner });
    const menu = await screen.findByRole("menu");
    expect(isInWindow(menu)).toBe(true); // also in the corner of the window
    expect(row).toHaveClass("held");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(row).not.toHaveClass("held"));
  },
};
export const Toast = {
  render: ({ run }) => set(iconBtn("undo", "Show", () => toast("90 archived", { undo: run }))),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Show" }));
    const box = document.querySelector("#toast");
    await waitFor(() => expect(box).toBeVisible());
    expect(isInWindow(box)).toBe(true);
    await userEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(args.run).toHaveBeenCalledOnce();
    expect(box).not.toBeVisible();
  },
};
