import {
  el,
  icon,
  iconBtn,
  avatar,
  chip,
  tick,
  note,
  select,
  toggle,
  tokens,
  table,
  tabs,
  choice,
  pattern,
  twoLines,
  toast,
} from "./base/ui.js";
const sec = (title, ...kids) => el("section", {}, el("h2", {}, title), el("div", { class: "set" }, kids));
const css = getComputedStyle(document.documentElement);
const swatch = (name) => {
  const i = el("i");
  i.style.background = `var(--${name})`;
  return el("div", { class: "sw" }, i, name, " ", css.getPropertyValue("--" + name));
};
const svg = new DOMParser().parseFromString(await (await fetch("icons.svg")).text(), "image/svg+xml");
const type = (name) => {
  const sample = el("span", {}, `${name} ${css.getPropertyValue("--" + name)}`);
  sample.style.fontSize = `var(--${name})`;
  return sample;
};
// The same columns, wide and narrow.
function tableDemo(narrow) {
  const rows = [
    ["GitHub", "notifications@github.com", "run failed", 480],
    ["Jira", "jira@acme.example", "status changed", 640],
    ["Anna", "anna@acme.example", "lunch", 3],
  ];
  const box = el("div", { class: "scroll card tabledemo" + (narrow ? " narrow" : "") });
  const draw = (sort) =>
    box.replaceChildren(
      table({
        label: "Example",
        rows,
        sort,
        onsort: draw,
        cols: [
          { at: "lead", w: "34px", cell: (row) => avatar(row[0], row[1]) },
          {
            at: "main",
            key: "a",
            text: "Sender",
            up: true,
            by: (row) => row[0],
            cell: (row) => twoLines(row[0], row[1]),
          },
          { at: "sub", key: "b", text: "Pattern", up: true, by: (row) => row[2], cell: (row) => pattern(row[2]) },
          {
            at: "side",
            w: "60px",
            right: true,
            key: "n",
            text: "Mails",
            by: (row) => row[3],
            cell: (row) => el("span", { class: "num big" }, row[3]),
          },
          {
            at: "acts",
            w: "36px",
            cell: () =>
              el(
                "div",
                { class: "acts" },
                iconBtn("archive", "Archive", () => {}),
              ),
          },
        ],
      }),
    );
  draw({ key: "n" });
  return box;
}
document.querySelector("#ds").append(
  sec("Surfaces", ["bg", "panel", "raised", "hover", "line"].map(swatch)),
  sec("Text", ["text", "dim", "faint"].map(swatch)),
  sec("Meaning", ["accent", "accent-soft", "warn", "warn-soft", "good", "good-soft"].map(swatch)),
  sec("Type", ["t1", "t2", "t3", "t4"].map(type)),
  sec(
    "Icon button",
    iconBtn("archive", "Default", () => {}),
    iconBtn("always", "Active", () => {}, "lit"),
    iconBtn("leave", "Risky", () => {}, "risk"),
    iconBtn("star", "Starred", () => {}, "on"),
    iconBtn("undo", "Disabled", () => {}, { disabled: true }),
  ),
  sec(
    "Button and input",
    el("button", { class: "btn" }, "Add"),
    el(
      "div",
      { class: "sw" },
      select({
        label: "Type",
        options: [
          { value: 1, text: "Work" },
          { value: 2, text: "Private" },
        ],
      }),
    ),
    toggle(true, "On", () => {}),
    toggle(false, "Off", () => {}),
    tokens({ label: "List", key: "", values: ["example.com"], hint: "Add", onchange: () => {} }),
    tick(false, "Off"),
    tick(true, "On"),
  ),
  sec(
    "Tabs and choice",
    tabs("Example", [
      ["a", "Accounts", true],
      ["b", "Layout", false],
    ]),
    choice(
      "Theme",
      "dark",
      [
        ["dark", "Dark"],
        ["light", "Light"],
      ],
      () => {},
    ),
  ),
  sec("Pattern", pattern("review requested on pull request *"), pattern("? replied to your comment in **")),
  sec("Table", tableDemo(false), tableDemo(true)),
  sec(
    "Chips",
    ["grey", "red", "green", "amber", "blue"].map((color) => chip(color, color)),
  ),
  sec(
    "Avatar",
    ["Anna Kowalska", "GitHub", "Ola"].map((name) => avatar(name, name)),
  ),
  sec(
    "Note",
    note("protected", "Bank"),
    note("suspicious", "The domain looks like github", "warn"),
    note("ok", "This sender also writes to your inbox", "good"),
  ),
  sec(
    "Toast",
    iconBtn("undo", "Show", () => toast("90 archived", { undo() {} })),
  ),
  sec(
    "Icons",
    [...svg.querySelectorAll("symbol")].map((symbol) => el("div", { class: "ic" }, icon(symbol.id), symbol.id)),
  ),
);
