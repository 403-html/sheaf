// Components of the design system. See design.html.
import { tr } from "./l10n.js";

const LONG_TIP = 50; // letters, then the tip gets two lines
const TIP_ROOM = 34; // pixels below a button that a tip needs
const TIP_GAP = 5;
const EDGE = 8; // pixels that stay free at the edge of the window
const MENU_GAP = 6;
const MENU_WIDTH = 180;
const MENU_INDENT = 20; // for a menu that the keyboard opens
const SAME_CLICK = 250; // milliseconds: the click that closed the menu does not open it again
const TYPE_TIME = 700; // milliseconds between two letters of one word
const TOAST_TIME = 3500;
const UNDO_TIME = 9000;
const SKELETON_ROWS = 12;
const POINT_LIFT = 4; // pixels between the mouse and its menu
const HASH_STEP = 31; // a prime number spreads the colors
// Mail text goes in as text nodes only, never as HTML.
export function el(tag, props = {}, ...kids) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else if (value !== false && value != null) node.setAttribute(key, value === true ? "" : value);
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
export const iconBtn = (name, tip, onclick, cls = "", props = {}) => {
  const button = el(
    "button",
    {
      type: "button",
      class: "ib " + cls,
      "aria-label": tip,
      "data-tip": tip,
      onclick: (event) => {
        event.stopPropagation();
        onclick(event);
      },
      ...props,
    },
    icon(name),
  );
  button.item = {
    icon: name,
    text: tip,
    on: cls === "lit",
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
// The one table for all lists. A column is:
//   key + text + by(row): sortable header. Only text: plain header. "up": the first click sorts upwards.
//   w: width, right: align right, cell(row, i): content.
//   above(row): new rows. A line with text divides them from the older rows. "pin" moves them to the top.
//   done(row): a new row that needs no line anymore.
//   at: place in a narrow list: "lead", "main", "sub" (second line), "side" or "acts". Without it, the cell hides.
export function table({ label, cols, rows, sort = {}, onsort, onrow, onmenu, cls = () => "", long, above, done, pin }) {
  const lead = cols.filter((column) => column.at === "lead");
  const kind = (column) => `cell${column.right ? " right" : ""}${column.at ? " at-" + column.at : " wide-only"}`;
  const head = (column) => {
    if (!column.key || !onsort) return el("span", { class: kind(column), role: "columnheader" }, column.text);
    const isOn = sort.key === column.key;
    const asc = isOn ? !sort.asc : !!column.up;
    const order = isOn && (sort.asc ? "ascending" : "descending");
    const arrow = { ascending: "up", descending: "" }[order] ?? "off";
    return el(
      "span",
      {
        class: kind(column),
        role: "columnheader",
        "aria-sort": order || "none",
      },
      el(
        "button",
        {
          type: "button",
          class: isOn ? "on" : "",
          "data-sort": column.key,
          title: tr(asc ? "sort-up" : "sort-down"),
          onclick: () => onsort({ key: column.key, asc }),
        },
        column.text,
        icon("down", arrow),
      ),
    );
  };
  const grid = el(
    "div",
    { class: "table", role: "table", "aria-label": label },
    el("div", { class: "th", role: "row" }, cols.map(head)),
  );
  // The line lies on the border of the last new row, so all rows keep the same height.
  const lastNew = (all) => {
    let last = -1;
    for (let i = 0; above && i < all.length && above(all[i]); i++) if (!done?.(all[i])) last = i;
    return last < all.length - 1 ? last : -1;
  };
  const row = (rowData, i, all) =>
    el(
      "div",
      {
        class: `row ${cls(rowData, i)}${onrow ? " click" : ""}`,
        role: "row",
        ...(long && { "aria-rowindex": i + 2 }),
        ...(onrow && { onclick: () => onrow(rowData, i) }),
        ...(onmenu && { oncontextmenu: (event) => context(event, () => onmenu(rowData, i)) }),
      },
      cols.map((column) => el("div", { class: kind(column), role: "cell" }, column.cell(rowData, i))),
      above &&
        i === lastNew(all) &&
        el("div", { class: "recent", "aria-hidden": "true" }, el("span", {}, tr("recent-above"))),
    );
  grid.style.setProperty("--cols", cols.map((column) => column.w ?? "minmax(0, 1fr)").join(" "));
  grid.style.setProperty("--lead", lead.map((column) => column.w).join(" "));
  grid.style.setProperty("--n", lead.length + 1);
  let all = ordered(rows, cols, sort);
  if (above && pin) all = [...all.filter(above), ...all.filter((old) => !above(old))];
  if (long) windowed(grid, label, cols, all, row);
  else grid.append(...all.map(row));
  return grid;
}
// A long table draws only the rows near the visible part. All its rows have the same height.
const SPARE = 15;
const widest = new Map();
function windowed(grid, label, cols, rows, make) {
  const top = el("div", { class: "gap" });
  const end = el("div", { class: "gap" });
  const drawn = new Map();
  const auto = cols.findIndex((column) => column.w === "auto");
  let rowHeight = 0;
  let box = null;
  const head = () => grid.firstChild.offsetHeight;
  const start = () => grid.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop + head();
  const draw = () => {
    if (!box?.isConnected) return;
    const offset = box.scrollTop - start();
    const to = Math.min(
      rows.length,
      rowHeight ? Math.max(0, Math.ceil((offset + box.clientHeight) / rowHeight)) + SPARE : 2 * SPARE,
    );
    const from = rowHeight ? Math.max(0, Math.min(to, Math.floor(offset / rowHeight) - SPARE)) : 0;
    for (const [i, node] of drawn)
      if (i < from || i >= to) {
        node.remove();
        drawn.delete(i);
      }
    let next = end;
    for (let i = to - 1; i >= from; i--) {
      if (!drawn.has(i)) {
        drawn.set(i, make(rows[i], i, rows));
        grid.insertBefore(drawn.get(i), next);
      }
      next = drawn.get(i);
    }
    top.style.height = from * rowHeight + "px";
    end.style.height = (rows.length - to) * rowHeight + "px";
    hold();
  };
  // The width follows the drawn rows. It only grows, so columns do not jump during a scroll.
  const hold = () => {
    const wide = auto < 0 ? 0 : (drawn.values().next().value?.children[auto].getBoundingClientRect().width ?? 0);
    if (wide > (widest.get(label) ?? 0)) {
      widest.set(label, wide);
      setCols();
    }
  };
  const setCols = () =>
    grid.style.setProperty(
      "--cols",
      cols
        .map((column, i) => (i === auto ? `minmax(${widest.get(label) ?? 0}px, auto)` : (column.w ?? "minmax(0, 1fr)")))
        .join(" "),
    );
  grid.find = (fits) => rows.findIndex(fits);
  grid.place = () => (box && rowHeight ? (box.scrollTop - start()) / rowHeight : 0);
  grid.goto = (index) => {
    box.scrollTop = index > 0 && rowHeight ? start() + index * rowHeight : 0;
    draw();
  };
  grid.show = (i) => {
    const offset = start() + i * rowHeight;
    if (offset - head() < box.scrollTop) box.scrollTop = offset - head();
    else if (offset + rowHeight > box.scrollTop + box.clientHeight)
      box.scrollTop = offset + rowHeight - box.clientHeight;
    draw();
  };
  grid.grow = (all) => {
    rows = all;
    grid.setAttribute("aria-rowcount", rows.length + 1);
    draw();
  };
  grid.fit = () => {
    if (!grid.isConnected) return;
    if (!box) {
      box = grid.parentElement;
      box.addEventListener("scroll", draw, { passive: true });
      draw();
    }
    const now = drawn.values().next().value?.getBoundingClientRect().height;
    const place = grid.place();
    if (now && now !== rowHeight) {
      rowHeight = now;
      if (place) grid.goto(place);
    }
    draw();
  };
  grid.append(top, end);
  grid.setAttribute("aria-rowcount", rows.length + 1);
  setCols();
  new ResizeObserver(grid.fit).observe(grid);
}
function ordered(rows, cols, { key, asc }) {
  const valueOf = cols.find((column) => column.key === key)?.by;
  const direction = asc ? 1 : -1;
  if (!valueOf) return rows; // the server did it, or the list has its own order
  return [...rows].sort((first, second) => {
    const one = valueOf(first);
    const two = valueOf(second);
    return direction * (typeof one === "string" ? one.localeCompare(two) : one - two);
  });
}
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
export function tokens(label, key, values, placeholder, onchange) {
  const box = el("div", { class: "tokens" });
  const begin = () => {
    adding = { key, text: "" };
    draw();
    box.querySelector("input").focus();
  };
  const end = () => {
    adding = { key: "", text: "" };
    draw();
    box.querySelector(".plus").focus();
  };
  const add = () => {
    const added = adding.text.trim();
    if (!added) return end();
    adding.text = "";
    onchange([...values, added]);
  };
  function draw() {
    const open = adding.key === key;
    const input =
      open &&
      el("input", {
        "aria-label": label,
        "data-key": key,
        placeholder,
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
            end();
          }
        },
      });
    if (input) input.value = adding.text;
    box.replaceChildren(
      ...values.map((word) =>
        el(
          "span",
          { class: "token" },
          word,
          el(
            "button",
            {
              type: "button",
              "aria-label": tr("remove-item", { item: word }),
              onclick: () => onchange(values.filter((other) => other !== word)),
            },
            icon("close"),
          ),
        ),
      ),
      open
        ? el(
            "span",
            { class: "adder" },
            input,
            el("button", { type: "button", class: "btn small", onclick: add }, tr("add")),
          )
        : el("button", { type: "button", class: "plus", onclick: begin }, icon("plus"), tr("add")),
    );
  }
  draw();
  return el("div", { class: "lab" }, label, box);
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

// One tooltip for all elements with data-tip.
const tip = el("div", { id: "tip", hidden: true, "aria-hidden": "true" });
document.body.append(tip);
const showTip = (event) => {
  const anchor = event.target.closest?.("[data-tip]");
  tip.hidden = !anchor;
  if (!anchor) return;
  tip.textContent = anchor.dataset.tip;
  tip.classList.toggle("wide", anchor.dataset.tip.length > LONG_TIP);
  const rect = anchor.getBoundingClientRect();
  const width = tip.offsetWidth;
  const below = rect.bottom + TIP_ROOM < innerHeight;
  tip.style.left =
    Math.max(MENU_GAP, Math.min(innerWidth - width - MENU_GAP, rect.left + rect.width / 2 - width / 2)) + "px";
  tip.style.top = (below ? rect.bottom + TIP_GAP : rect.top - tip.offsetHeight - TIP_GAP) + "px";
};
document.addEventListener("pointerover", showTip);
document.addEventListener("focusin", (event) => event.target.matches(":focus-visible") && showTip(event));
document.addEventListener("click", () => {
  tip.hidden = true;
});

// One popup for menus and selects. Items: { text, side, mark, on, line, run }.
const menuBox = el("div", { id: "menu", popover: "auto" });
document.body.append(menuBox);
let menuAnchor = null;
let closedAt = 0;
let held = null;
menuBox.addEventListener("beforetoggle", (event) => {
  if (event.newState !== "closed") return;
  menuAnchor?.setAttribute("aria-expanded", "false");
  held?.classList.remove("held");
  closedAt = performance.now();
});
function popup(anchor, items, role) {
  // A click on the open button closes the popup first. Do not open it again.
  if (menuAnchor === anchor && performance.now() - closedAt < SAME_CLICK) return;
  menuAnchor = anchor;
  // A window blocks clicks on all that is outside of it.
  const home = anchor.closest("dialog") ?? document.body;
  if (menuBox.parentNode !== home) home.append(menuBox);
  const option = role === "listbox" ? "option" : "menuitem";
  menuBox.setAttribute("role", role);
  menuBox.replaceChildren(
    ...items.map((i) =>
      el(
        "button",
        {
          type: "button",
          role: option,
          class: `${i.line ? "line-top" : ""}${i.icon === "remove" ? " danger" : ""}`,
          tabindex: -1,
          "aria-selected": role === "listbox" ? String(!!i.on) : null,
          onclick: () => {
            menuBox.hidePopover();
            anchor.focus();
            i.run(anchor);
          },
        },
        i.mark,
        el("span", { class: "cut name" }, i.text),
        i.side && el("span", { class: "dim num" }, i.side),
        role === "listbox" && icon("check", i.on ? "" : "off"),
      ),
    ),
  );
  menuBox.style.minWidth = Math.max(MENU_WIDTH, anchor.offsetWidth) + "px";
  menuBox.showPopover();
  anchor.setAttribute("aria-expanded", "true");
  const rect = anchor.getBoundingClientRect();
  const left = role === "listbox" || anchor.classList.contains("spot") ? rect.left : rect.right - menuBox.offsetWidth;
  const fits = rect.bottom + MENU_GAP + menuBox.offsetHeight < innerHeight - EDGE;
  menuBox.style.left = Math.max(EDGE, Math.min(innerWidth - menuBox.offsetWidth - EDGE, left)) + "px";
  menuBox.style.top = Math.max(EDGE, fits ? rect.bottom + MENU_GAP : rect.top - MENU_GAP - menuBox.offsetHeight) + "px";
  (menuBox.children[items.findIndex((i) => i.on)] ?? menuBox.firstChild).focus();
}
let typed = "";
let typedAt = 0;
menuBox.addEventListener("keydown", (event) => {
  event.stopPropagation(); // the shortcuts of the app must not run here
  const all = [...menuBox.children];
  const index = all.indexOf(document.activeElement);
  const to = { ArrowDown: index + 1, ArrowUp: index - 1, Home: 0, End: all.length - 1 }[event.key];
  if (to !== undefined) {
    event.preventDefault();
    all[(to + all.length) % all.length].focus();
  } else if (event.key === "Escape" || event.key === "Tab") {
    event.preventDefault();
    menuBox.hidePopover();
    menuAnchor.focus();
  } else if (event.key.length === 1 && event.key !== " ") {
    typed = event.timeStamp - typedAt < TYPE_TIME ? typed + event.key.toLowerCase() : event.key.toLowerCase();
    typedAt = event.timeStamp;
    all.find((button) => button.querySelector(".name").textContent.toLowerCase().startsWith(typed))?.focus();
  }
});
// A menu at the mouse. "items" gives { icon, text, on, line, run }. With Shift, the menu of the browser opens.
export function context(event, items) {
  if (event.shiftKey || event.target.closest("input, textarea")) return;
  const all = items();
  if (!all?.length) return;
  event.preventDefault();
  event.stopPropagation();
  tip.hidden = true;
  const row = event.currentTarget;
  const back = document.activeElement;
  const rect = event.target.getBoundingClientRect();
  const key = !event.clientX && !event.clientY;
  const left = key ? rect.left + MENU_INDENT : event.clientX;
  const top = key ? rect.bottom : event.clientY;
  // Each menu gets a new point, so that a second menu can open from the first.
  const spot = () => {
    document.querySelector(".spot")?.remove();
    const point = el("i", { class: "spot" });
    point.style.left = left + "px";
    point.style.top = top - POINT_LIFT + "px";
    point.focus = () => back?.isConnected && back.focus();
    document.body.append(point);
    return point;
  };
  popup(
    spot(),
    all.map((i) => ({ ...i, mark: icon(i.icon), side: i.on ? "✓" : i.side, on: false, run: () => i.run(spot()) })),
    "menu",
  );
  held = row;
  row.classList.add("held");
}
// The same items as in a right-click menu, below a button.
export const actions = (anchor, items) =>
  popup(
    anchor,
    items.map((i) => ({ ...i, mark: icon(i.icon) })),
    "menu",
  );
export const menu = (anchor, items) =>
  popup(
    anchor,
    items.map(([text, side, run]) => ({ text, side, run })),
    "menu",
  );

// Options: { value, text, side, mark, line }. A name adds a form field.
export function select({ label, name, value, options, onchange, cls = "field", disabled, mark }) {
  let chosen = value;
  const now = () => options.find((option) => String(option.value) === String(chosen)) ?? options[0];
  const text = el("span", { class: "cut name" }, now().text);
  const input = name && el("input", { type: "hidden", name, value: now().value });
  const show = () =>
    popup(
      btn,
      options.map((option) => ({
        ...option,
        on: option === now(),
        run: () => {
          if (option.action) return option.action();
          chosen = option.value;
          text.textContent = option.text;
          if (input) input.value = option.value;
          onchange?.(option.value);
        },
      })),
      "listbox",
    );
  // Code can set the value too, for example after a lookup.
  if (input)
    input.pick = (next) => {
      chosen = next;
      input.value = now().value;
      text.textContent = now().text;
    };
  const btn = el(
    "button",
    {
      type: "button",
      class: "select " + cls,
      role: "combobox",
      "aria-label": `${label}: ${now().text}`,
      "aria-haspopup": "listbox",
      "aria-expanded": "false",
      disabled,
      onclick: show,
      onkeydown: (event) => {
        if (event.key === "ArrowDown" || event.key === "ArrowUp") {
          event.preventDefault();
          event.stopPropagation();
          show();
        }
      },
    },
    mark,
    text,
    icon("down", "turn"),
  );
  return input ? [btn, input] : btn;
}

export const toastBox = el("div", { id: "toast", role: "status", hidden: true });
document.body.append(toastBox);
let toastTimer = 0;
// One message at a time. "act" is another button: [text, run]. "time" shows how long the user can still undo, in milliseconds.
export function toast(text, { bad, undo, stay, time, act } = {}) {
  clearTimeout(toastTimer);
  const hide = () => {
    toastBox.hidden = true;
  };
  const textBtn = ([label, run]) =>
    el(
      "button",
      {
        type: "button",
        class: "textbtn",
        onclick: () => {
          hide();
          run();
        },
      },
      label,
    );
  const offered = undo ? [tr("undo"), undo] : act;
  const kind = (bad && "bad") || (stay && "waits") || "";
  toastBox.className = kind;
  toastBox.hidden = !text;
  toastBox.replaceChildren(
    icon({ bad: "suspicious", waits: "clock" }[kind] ?? "ok"),
    el("span", { class: "said" }, text),
    offered ? textBtn(offered) : "",
    iconBtn("close", tr("close"), hide),
    time ? el("i") : "",
  );
  if (time) toastBox.style.setProperty("--time", time + "ms");
  if (!bad && !stay) toastTimer = setTimeout(hide, undo ? UNDO_TIME : TOAST_TIME);
}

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

// ---- found letters ----

const plain = (letter) =>
  letter
    .normalize("NFD")
    .replace(/\p{Mn}/gu, "")
    .toLowerCase()
    .replaceAll("ł", "l");
export const wordsOf = (query) => plain(query).split(/\s+/).filter(Boolean);
// The text with each found word marked. The search ignores case and accents, so this does too.
export function lit(text, words) {
  if (!text || !words?.length) return text;
  let flat = "";
  const places = [];
  const marked = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++)
    for (const letter of plain(text[i])) {
      flat += letter;
      places.push(i);
    }
  for (const word of words)
    for (let i = flat.indexOf(word); i >= 0; i = flat.indexOf(word, i + word.length))
      for (let index = i; index < i + word.length; index++) marked[places[index]] = 1;
  const out = [];
  for (let i = 0, next; i < text.length; i = next) {
    for (next = i + 1; next < text.length && marked[next] === marked[i]; next++);
    out.push(marked[i] ? el("mark", {}, text.slice(i, next)) : text.slice(i, next));
  }
  return out;
}
