import { expect, fn, screen, waitFor } from "storybook/test";

import { iconBtn, toolLine } from "../static/base/ui.js";
import { pane, placeOf } from "./show.js";

export default {
  title: "Tool line",
  args: { width: 600, run: fn() },
  render: ({ width, run }) => {
    const [reply, star, print, bot, archive, remove] = [
      ["reply", "Reply"],
      ["star", "Star"],
      ["print", "Print"],
      ["bot", "Not a person"],
      ["archive", "Archive"],
      ["remove", "Delete"],
    ].map(([name, text]) => iconBtn(name, text, () => run(text)));
    return pane(
      width,
      toolLine([reply, [star, print], bot, [archive, remove]], [bot, print, star, reply, archive, remove]),
    );
  },
};
const shown = (canvas) => canvas.getAllByRole("button").map((button) => button.getAttribute("aria-label"));
const fits = async (canvasElement) => {
  const line = canvasElement.querySelector(".acts-all");
  await waitFor(() => expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth));
  const last = [...line.children].filter((node) => !node.hidden).at(-1);
  expect(placeOf(last).right).toBeLessThanOrEqual(placeOf(line).right);
  return line;
};

export const Wide = {
  play: async ({ canvas, canvasElement }) => {
    const line = await fits(canvasElement);
    expect(shown(canvas)).toEqual(["Reply", "Star", "Print", "Not a person", "Archive", "Delete"]);
    expect(line.querySelectorAll(".split:not([hidden])")).toHaveLength(3);
  },
};
export const Narrow = {
  args: { width: 190 },
  play: async ({ canvas, canvasElement, userEvent, args }) => {
    const line = await fits(canvasElement);
    await waitFor(() => expect(shown(canvas)).toEqual(["Reply", "Archive", "Delete", "More"]));
    expect(line.querySelectorAll(".split:not([hidden])")).toHaveLength(1);
    await userEvent.click(canvas.getByRole("button", { name: "More" }));
    await screen.findByRole("menu");
    expect(screen.getAllByRole("menuitem").map((item) => item.textContent)).toEqual(["Star", "Print", "Not a person"]);
    await userEvent.click(screen.getByRole("menuitem", { name: "Print" }));
    expect(args.run).toHaveBeenLastCalledWith("Print");
    canvasElement.querySelector(".storypane").style.width = "600px"; // all come back with more space
    await waitFor(() => expect(shown(canvas)).toHaveLength(6));
  },
};
