import { expect, fn } from "storybook/test";

import { choice, el, iconBtn, tabs, tick, toggle } from "../static/base/ui.js";
import { placeOf, set } from "./show.js";

export default { title: "Buttons", args: { onclick: fn() } };

export const IconButton = {
  render: ({ onclick }) =>
    set(
      iconBtn("archive", "Default", onclick),
      iconBtn("always", "Active", onclick, "lit"),
      iconBtn("leave", "Risky", onclick, "risk"),
      iconBtn("star", "Starred", onclick, "on"),
      iconBtn("undo", "Disabled", onclick, { disabled: true }),
    ),
  play: async ({ canvas, canvasElement, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Default" }));
    expect(args.onclick).toHaveBeenCalledOnce();
    expect(canvas.getByRole("button", { name: "Disabled" })).toBeDisabled();
    const sizes = [...canvasElement.querySelectorAll("button")].map(placeOf);
    for (const { width, height } of sizes) expect([width, height]).toEqual([sizes[0].width, sizes[0].height]);
  },
};
export const Button = {
  render: ({ onclick }) =>
    set(
      el("button", { class: "btn", onclick }, "Add"),
      el("button", { class: "btn quiet", onclick }, "Not now"),
      el("button", { class: "btn small", onclick }, "Small"),
      el("button", { class: "textbtn", onclick }, "Only text"),
    ),
};
export const Toggle = {
  render: ({ onclick }) => set(toggle(true, "On", onclick), toggle(false, "Off", onclick)),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("switch", { name: "On" }));
    expect(args.onclick).toHaveBeenLastCalledWith(false);
    const knob = (name) => {
      const button = canvas.getByRole("switch", { name });
      return placeOf(button.firstChild).left - placeOf(button).left;
    };
    expect(knob("On")).toBeGreaterThan(knob("Off")); // not only the color tells it
  },
};
export const Tick = {
  render: ({ onclick }) => set(tick(false, "Off", onclick), tick(true, "On", onclick)),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("checkbox", { name: "Off" }));
    expect(canvas.getByRole("checkbox", { name: "Off" })).toBeChecked();
    expect(args.onclick).toHaveBeenCalledOnce();
  },
};
export const Choice = {
  render: ({ onclick }) =>
    set(
      choice(
        "Theme",
        "dark",
        [
          ["dark", "Dark"],
          ["light", "Light"],
        ],
        onclick,
      ),
    ),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Light" }));
    expect(args.onclick).toHaveBeenLastCalledWith("light");
    const [dark, light] = canvas.getAllByRole("button");
    expect(getComputedStyle(dark).backgroundColor).not.toBe(getComputedStyle(light).backgroundColor);
  },
};
export const Tabs = {
  render: () =>
    set(
      tabs("Example", [
        ["a", "Accounts", true],
        ["b", "Layout", false],
      ]),
    ),
  play: ({ canvas }) => {
    const bar = canvas.getByRole("navigation");
    expect(bar.scrollHeight).toBeLessThanOrEqual(bar.clientHeight); // the tabs need no own scroll
  },
};
