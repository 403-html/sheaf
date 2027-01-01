import { expect, fn, screen, waitFor } from "storybook/test";

import { select, tokens } from "../static/base/ui.js";
import { isInWindow, placeOf, set } from "./show.js";

export default { title: "Fields", args: { onchange: fn() } };

const options = [
  { value: 1, text: "Work" },
  { value: 2, text: "Private" },
  { value: 3, text: "Shop" },
];
export const Select = {
  render: ({ onchange }) => set(select({ label: "Type", value: 1, options, onchange })),
  play: async ({ canvas, userEvent, args }) => {
    const field = canvas.getByRole("combobox");
    await userEvent.click(field);
    const list = await screen.findByRole("listbox");
    expect(placeOf(list).top).toBeGreaterThan(placeOf(field).bottom);
    expect(placeOf(list).left).toBeCloseTo(placeOf(field).left, 0);
    expect(placeOf(list).width).toBeGreaterThanOrEqual(placeOf(field).width);
    expect(screen.getByRole("option", { selected: true })).toHaveFocus();
    await userEvent.keyboard("p"); // the first letter of "Private"
    await userEvent.keyboard("{Enter}");
    expect(args.onchange).toHaveBeenLastCalledWith(2);
    expect(field).toHaveTextContent("Private");
    expect(field).toHaveFocus();
  },
};
// The list opens upwards if there is no space below.
export const SelectAtTheEnd = {
  render: ({ onchange }) => {
    const box = set(select({ label: "Type", value: 1, options, onchange }));
    box.classList.add("atend");
    return box;
  },
  play: async ({ canvas, userEvent }) => {
    const field = canvas.getByRole("combobox");
    await userEvent.click(field);
    const list = await screen.findByRole("listbox");
    expect(placeOf(list).bottom).toBeLessThan(placeOf(field).top);
    expect(isInWindow(list)).toBe(true);
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(list).not.toBeVisible());
  },
};
export const Tokens = {
  render: ({ onchange }) =>
    set(tokens({ label: "List", key: "story", values: ["example.com"], hint: "Add", onchange })),
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Add" }));
    const field = canvas.getByRole("textbox", { name: "List" });
    expect(field).toHaveFocus();
    await userEvent.type(field, "shop.example{Enter}");
    expect(args.onchange).toHaveBeenLastCalledWith(["example.com", "shop.example"]);
    await userEvent.click(canvas.getByRole("button", { name: /example\.com/ }));
    expect(args.onchange).toHaveBeenLastCalledWith([]);
    await userEvent.type(field, "{Escape}");
    expect(canvas.queryByRole("textbox")).toBeNull();
  },
};
