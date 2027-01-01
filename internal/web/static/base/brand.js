import { tr } from "./l10n.js";
import { el } from "./parts.js";

// The logo of Sheaf: a hand holds two envelopes. The colours come from the theme.
const LOGO = [
  ["rect", { x: "13", y: "2", width: "49", height: "34", rx: "7.5", class: "fg" }],
  ["rect", { x: "2", y: "8.5", width: "51", height: "36", rx: "8", "stroke-width": "5", class: "fb sb" }],
  ["rect", { x: "2", y: "8.5", width: "51", height: "35.5", rx: "8", class: "fp" }],
  ["path", { d: "M8.6 14.5 L27.5 25.2 L46.4 14.5", fill: "none", "stroke-width": "4.4", class: "sb" }],
  [
    "svg",
    { x: "0", y: "0", width: "64", height: "44.2", viewBox: "0 0 64 44.2" },
    [["path", { d: "M36.5 52 L27.0 39.5", fill: "none", "stroke-width": "14.6", class: "sb" }]],
  ],
  ["path", { d: "M36.5 52 L27.0 39.5", fill: "none", "stroke-width": "9", class: "sa" }],
  [
    "path",
    {
      d: "M9.5 47 H45.5 C46.0 54 42.5 57.5 38.5 59 V64 H17.5 V59 C12.5 57.5 9.0 54 9.5 47Z",
      "stroke-width": "1.5",
      class: "fa sa",
    },
  ],
];
const shape = ([tag, attributes, kids = []]) => {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const key in attributes) node.setAttribute(key, attributes[key]);
  node.append(...kids.map(shape));
  return node;
};
export const brand = () =>
  el(
    "div",
    { class: "brand" },
    shape(["svg", { class: "logo", viewBox: "0 0 64 64", "aria-hidden": "true" }, LOGO]),
    el("span", {}, "Sheaf", el("small", {}, tr("mail-client"))),
  );
