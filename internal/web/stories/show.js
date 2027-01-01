import { el } from "../static/base/ui.js";

/** Parts next to each other, with the same space between them. */
export const set = (...kids) => el("div", { class: "parts" }, kids);

/** A box with a fixed width, as a pane of the page has. */
export const pane = (width, ...kids) => {
  const box = el("div", { class: "scroll card storypane" }, kids);
  box.style.width = width + "px";
  return box;
};

export const placeOf = (node) => node.getBoundingClientRect();
export const isInWindow = (node) => {
  const { left, right, top, bottom } = placeOf(node);
  return left >= 0 && top >= 0 && right <= innerWidth && bottom <= innerHeight;
};
