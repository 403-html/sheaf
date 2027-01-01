import { expect } from "storybook/test";

import { el, icon } from "../static/base/ui.js";
import { set } from "./show.js";

export default { title: "Values" };

const READABLE = 4.5; // contrast of small text, from WCAG
const css = (name) => getComputedStyle(document.documentElement).getPropertyValue("--" + name);
const swatch = (name) => {
  const box = el("i");
  box.style.background = `var(--${name})`;
  return el("div", { class: "swatch" }, box, name, " ", css(name));
};
const sample = (name) => {
  const text = el("span", {}, `${name} ${css(name)}`);
  text.style.fontSize = `var(--${name})`;
  return text;
};
// The browser turns each way to write a color into numbers.
const pen = new OffscreenCanvas(1, 1).getContext("2d", { willReadFrequently: true });
const light = (name) => {
  pen.fillStyle = css(name);
  pen.fillRect(0, 0, 1, 1);
  const [red, green, blue] = [...pen.getImageData(0, 0, 1, 1).data]
    .map((part) => part / 255)
    .map((part) => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4));
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
};
const contrast = (one, two) => {
  const [dark, bright] = [light(one), light(two)].sort((first, second) => first - second);
  return (bright + 0.05) / (dark + 0.05);
};
const isReadable = () => {
  for (const text of ["text", "dim"])
    for (const ground of ["bg", "panel", "raised"])
      expect(contrast(text, ground), `${text} on ${ground}`).toBeGreaterThan(READABLE);
};

export const Surfaces = { render: () => set(["bg", "panel", "raised", "hover", "line"].map(swatch)) };
export const Text = { render: () => set(["text", "dim", "faint"].map(swatch)), play: isReadable };
export const TextOnLight = { ...Text, globals: { theme: "light" } };
export const Meaning = {
  render: () => set(["accent", "accent-soft", "warn", "warn-soft", "good", "good-soft"].map(swatch)),
};
export const Type = {
  render: () => set(["t1", "t2", "t3", "t4"].map(sample)),
  play: ({ canvasElement }) => {
    const sizes = [...canvasElement.querySelectorAll(".parts > span")].map((one) =>
      parseFloat(getComputedStyle(one).fontSize),
    );
    expect(sizes).toEqual([...new Set(sizes)].sort((first, second) => first - second));
  },
};
export const Icons = {
  loaders: [
    async () => {
      const text = await (await fetch("icons.svg")).text();
      return { names: [...new DOMParser().parseFromString(text, "image/svg+xml").querySelectorAll("symbol")] };
    },
  ],
  render: (_, { loaded }) =>
    set(loaded.names.map((symbol) => el("div", { class: "named" }, icon(symbol.id), symbol.id))),
  play: async ({ canvasElement, loaded }) => {
    expect(loaded.names.length).toBeGreaterThan(20);
    const sizes = [...canvasElement.querySelectorAll("svg")].map((one) => one.getBoundingClientRect());
    expect(new Set(sizes.map(({ width, height }) => `${width} ${height}`)).size).toBe(1);
  },
};
