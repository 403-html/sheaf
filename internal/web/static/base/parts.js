// The small parts of the design system. See internal/web/stories.
import { tr } from "./l10n.js";

const SKELETON_ROWS = 12;
const HASH_STEP = 31; // a prime number spreads the colors
// Mail text goes in as text nodes only, never as HTML.
export function el(tag, props = {}, ...kids) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (value === false || value == null) continue;
    if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
  node.append(...kids.flat(Infinity).filter((kid) => kid != null && kid !== false && kid !== ""));
  return node;
}
// Browsers keep an old icon file after an update, so each page load asks for it again.
const ICONS = `icons.svg?${Date.now()}#`;
export function icon(name, cls = "") {
  const svgSpace = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(svgSpace, "svg");
  const use = document.createElementNS(svgSpace, "use");
  use.setAttribute("href", ICONS + name);
  svg.setAttribute("class", "icon " + cls);
  svg.setAttribute("aria-hidden", "true");
  svg.append(use);
  return svg;
}
// "look" is a class, or all attributes.
export const iconBtn = (name, tip, onclick, look = "") => {
  const props = typeof look === "string" ? { class: look } : look;
  const button = el(
    "button",
    {
      type: "button",
      "aria-label": tip,
      "data-tip": tip,
      onclick: (event) => {
        event.stopPropagation();
        onclick(event);
      },
      ...props,
      class: "ib " + (props.class ?? ""),
    },
    icon(name),
  );
  button.item = {
    icon: name,
    text: tip,
    on: props.class === "lit",
    run: (anchor) => onclick({ currentTarget: anchor, target: anchor }),
  }; // for the right-click menu
  return button;
};
const COLORS = ["blue", "green", "amber", "pink", "teal", "violet", "red"];
export function avatar(name, addr) {
  const text = name || addr || "?";
  const words = text.split(/[\s@._-]+/).filter((word) => /[\p{L}\p{N}]/u.test(word));
  const initials =
    words
      .slice(0, 2)
      .map((word) => [...word][0])
      .join("")
      .toUpperCase() || "?";
  let hash = 0;
  for (const letter of addr || text) hash = (hash * HASH_STEP + letter.codePointAt(0)) >>> 0;
  return el("span", { class: "av c-" + COLORS[hash % COLORS.length], "aria-hidden": "true" }, initials);
}
export const chip = (text, color) => el("span", { class: "chip c-" + color }, text);
export const tick = (checked, label, onchange) => {
  const box = el("input", {
    type: "checkbox",
    class: "tick",
    "aria-label": label,
    onclick: (event) => event.stopPropagation(),
    onchange,
  });
  box.checked = checked;
  return box;
};
// A pattern looks like code, so nobody reads it as a real subject. The parts that change have the accent color.
export const OTHERS = "? **"; // the mails of a sender without a pattern of their own
const HOLES = { "*": "value", "?": "word", "**": "text" };
// A tag for a changing place. It says what stands there, and its tip shows real examples.
export function hole(kind, examples = []) {
  return el(
    "i",
    {
      class: "hole " + (["word", "text", "others"].includes(kind) ? "free" : ""),
      "data-tip": tr("hole-tip-" + kind) + (examples.length ? ": " + examples.join(", ") : ""),
    },
    tr("hole-" + kind),
  );
}
export function pattern(words, holes = []) {
  let holeIndex = 0;
  if (words === OTHERS) return el("code", { class: "pattern" }, hole("others", holes?.at(-1)?.examples));
  return el(
    "code",
    { class: "pattern" },
    words.split(" ").flatMap((word, i) => {
      const isHole = word in HOLES && holes?.[holeIndex++];
      return [i > 0 && " ", word in HOLES ? hole(isHole?.kind ?? HOLES[word], isHole?.examples) : word];
    }),
  );
}
// Groups of buttons with a thin line between them. Empty groups leave no line.
export const parts = (...groups) =>
  groups
    .map((group) => [group].flat(Infinity).filter(Boolean))
    .filter((group) => group.length)
    .flatMap((group, i) => (i ? [el("span", { class: "split" }), ...group] : group));
// Two lines in one cell. A narrow list shows only the first one.
export const twoLines = (main, more) =>
  el("div", { class: "cut" }, el("div", { class: "cut" }, main), more && el("div", { class: "cut dim second" }, more));
export const toggle = (isOn, label, onchange, props = {}) =>
  el(
    "button",
    {
      type: "button",
      class: "toggle",
      role: "switch",
      "aria-checked": String(isOn),
      "aria-label": label,
      onclick: () => onchange(!isOn),
      ...props,
    },
    el("i"),
  );
// One of a few values, all visible. Options: [value, text].
export const choice = (label, value, options, onchange) =>
  el(
    "div",
    { class: "choice", role: "group", "aria-label": label },
    options.map(([choiceValue, text]) =>
      el(
        "button",
        {
          type: "button",
          "aria-pressed": String(choiceValue === value),
          "data-value": choiceValue,
          onclick: () => onchange(choiceValue),
        },
        text,
      ),
    ),
  );
// Links that look like tabs. Items: [address, text, current].
export const tabs = (label, items) =>
  el(
    "nav",
    { class: "tabs", "aria-label": label },
    items.map(([to, text, isOpen]) =>
      el("a", { href: "#" + encodeURIComponent(to), "aria-current": isOpen ? "page" : null }, text),
    ),
  );
// A list of short texts with an add button. Enter or a comma adds one, and the field stays open.
let adding = { key: "", text: "" }; // stays when the page draws again
export function tokens({ label, key, values, hint, onchange }) {
  const box = el("div", { class: "tokens" });
  const open = (isOpen) => {
    adding = { key: isOpen ? key : "", text: "" };
    draw();
    box.querySelector(isOpen ? "input" : ".plus").focus();
  };
  const add = () => {
    const added = adding.text.trim();
    if (!added) return open(false);
    adding.text = "";
    onchange([...values, added]);
  };
  const draw = () =>
    box.replaceChildren(
      ...values.map((word) => token(word, () => onchange(values.filter((other) => other !== word)))),
      adding.key === key
        ? adder({ "aria-label": label, "data-key": key, placeholder: hint }, add, () => open(false))
        : el("button", { type: "button", class: "plus", onclick: () => open(true) }, icon("plus"), tr("add")),
    );
  draw();
  return el("div", { class: "lab" }, label, box);
}
const token = (word, remove) =>
  el(
    "span",
    { class: "token" },
    word,
    el("button", { type: "button", "aria-label": tr("remove-item", { item: word }), onclick: remove }, icon("close")),
  );
function adder(props, add, stop) {
  const input = el("input", {
    ...props,
    autocomplete: "off",
    spellcheck: "false",
    oninput: (event) => {
      adding.text = event.target.value;
    },
    onkeydown: (event) => {
      if (event.key === "Enter" || event.key === ",") {
        event.preventDefault();
        add();
      } else if (event.key === "Escape") {
        event.stopPropagation();
        stop();
      }
    },
  });
  input.value = adding.text;
  return el(
    "span",
    { class: "adder" },
    input,
    el("button", { type: "button", class: "btn small", onclick: add }, tr("add")),
  );
}
// Grey bars that blink while mails load. They need no words.
export const skeleton = (count = SKELETON_ROWS) =>
  el(
    "div",
    { class: "skel", role: "status", "aria-label": tr("loading") },
    Array.from({ length: count }, () => el("div", {}, el("i"), el("b"), el("b"), el("b"))),
  );

// An empty page: what it means, and what the user can do. Actions: [text, run].
export const empty = (name, title, about, ...acts) =>
  el(
    "div",
    { class: "empty" },
    el("span", { class: "badge" }, icon(name)),
    el("h2", {}, title),
    about && el("p", {}, about),
    acts.some(Boolean) &&
      el(
        "div",
        { class: "row-acts" },
        acts
          .filter(Boolean)
          .map(([text, run]) => el("button", { type: "button", class: "btn quiet", onclick: run }, text)),
      ),
  );
export const note = (name, text, cls = "") => el("div", { class: "note " + cls }, icon(name), el("span", {}, text));
