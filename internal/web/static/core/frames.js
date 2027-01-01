import { el, icon } from "../base/ui.js";

export const iconSpin = () => el("span", { class: "spin" }, icon("scan"));
export const bar = (title, ...rest) =>
  el("div", { class: "bar" }, el("h1", { class: "cut" }, title), el("span", { class: "grow" }), rest);
export const scroll = (...kids) => el("div", { class: "scroll" }, kids);
