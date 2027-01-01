// Components of the design system. See design.html.
import { tr } from "./l10n.js";
// Mail text goes in as text nodes only, never as HTML.
export function el(tag, props = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...kids.flat(3).filter((x) => x != null && x !== false && x !== ""));
  return e;
}
// Browsers keep an old icon file after an update, so each page load asks for it again.
const ICONS = `icons.svg?${Date.now()}#`;
export function icon(name, cls = "") {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  const u = document.createElementNS(ns, "use");
  u.setAttribute("href", ICONS + name);
  s.setAttribute("class", "icon " + cls);
  s.setAttribute("aria-hidden", "true");
  s.append(u);
  return s;
}
export const iconBtn = (name, tip, onclick, cls = "", props = {}) => {
  const b = el(
    "button",
    {
      type: "button",
      class: "ib " + cls,
      "aria-label": tip,
      "data-tip": tip,
      onclick: (e) => {
        e.stopPropagation();
        onclick(e);
      },
      ...props,
    },
    icon(name),
  );
  b.item = { icon: name, text: tip, on: cls === "lit", run: (at) => onclick({ currentTarget: at, target: at }) }; // for the right-click menu
  return b;
};
const COLORS = ["blue", "green", "amber", "pink", "teal", "violet", "red"];
export function avatar(name, addr) {
  const text = name || addr || "?";
  const words = text.split(/[\s@._-]+/).filter((w) => /[\p{L}\p{N}]/u.test(w));
  const initials =
    words
      .slice(0, 2)
      .map((w) => [...w][0])
      .join("")
      .toUpperCase() || "?";
  let h = 0;
  for (const c of addr || text) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return el("span", { class: "av c-" + COLORS[h % COLORS.length], "aria-hidden": "true" }, initials);
}
export const chip = (text, color) => el("span", { class: "chip c-" + color }, text);
export const tick = (checked, label, onchange) => {
  const t = el("input", {
    type: "checkbox",
    class: "tick",
    "aria-label": label,
    onclick: (e) => e.stopPropagation(),
    onchange,
  });
  t.checked = checked;
  return t;
};
// The one table for all lists. A column is:
//   key + text + by(row): sortable header. Only text: plain header. "up": the first click sorts upwards.
//   w: width, right: align right, cell(row, i): content.
//   above(row): new rows. A line with text divides them from the older rows. "pin" moves them to the top.
//   done(row): a new row that needs no line anymore.
//   at: place in a narrow list: "lead", "main", "sub" (second line), "side" or "acts". Without it, the cell hides.
export function table({ label, cols, rows, sort = {}, onsort, onrow, onmenu, cls = () => "", long, above, done, pin }) {
  const lead = cols.filter((c) => c.at === "lead");
  const kind = (c) => `cell${c.right ? " right" : ""}${c.at ? " at-" + c.at : " wide-only"}`;
  const head = (c) => {
    if (!c.key || !onsort) return el("span", { class: kind(c), role: "columnheader" }, c.text);
    const on = sort.key === c.key;
    const asc = on ? !sort.asc : !!c.up;
    return el(
      "span",
      { class: kind(c), role: "columnheader", "aria-sort": on ? (sort.asc ? "ascending" : "descending") : "none" },
      el(
        "button",
        {
          type: "button",
          class: on ? "on" : "",
          "data-sort": c.key,
          title: tr(asc ? "sort-up" : "sort-down"),
          onclick: () => onsort({ key: c.key, asc }),
        },
        c.text,
        icon("down", on ? (sort.asc ? "up" : "") : "off"),
      ),
    );
  };
  const t = el(
    "div",
    { class: "table", role: "table", "aria-label": label },
    el("div", { class: "th", role: "row" }, cols.map(head)),
  );
  // The line lies on the border of the last new row, so all rows keep the same height.
  const lastNew = (all) => {
    let at = -1;
    for (let i = 0; above && i < all.length && above(all[i]); i++) if (!done?.(all[i])) at = i;
    return at < all.length - 1 ? at : -1;
  };
  const row = (r, i, all) =>
    el(
      "div",
      {
        class: `row ${cls(r, i)}${onrow ? " click" : ""}`,
        role: "row",
        ...(long && { "aria-rowindex": i + 2 }),
        ...(onrow && { onclick: () => onrow(r, i) }),
        ...(onmenu && { oncontextmenu: (e) => context(e, () => onmenu(r, i)) }),
      },
      cols.map((c) => el("div", { class: kind(c), role: "cell" }, c.cell(r, i))),
      above &&
        i === lastNew(all) &&
        el("div", { class: "recent", "aria-hidden": "true" }, el("span", {}, tr("recent-above"))),
    );
  t.style.setProperty("--cols", cols.map((c) => c.w ?? "minmax(0, 1fr)").join(" "));
  t.style.setProperty("--lead", lead.map((c) => c.w).join(" "));
  t.style.setProperty("--n", lead.length + 1);
  let all = ordered(rows, cols, sort);
  if (above && pin) all = [...all.filter(above), ...all.filter((r) => !above(r))];
  if (long) windowed(t, label, cols, all, row);
  else t.append(...all.map(row));
  return t;
}
// A long table draws only the rows near the visible part. All its rows have the same height.
const SPARE = 15;
const widest = new Map();
function windowed(t, label, cols, rows, make) {
  const top = el("div", { class: "gap" });
  const end = el("div", { class: "gap" });
  const drawn = new Map();
  const auto = cols.findIndex((c) => c.w === "auto");
  let h = 0;
  let box = null;
  const head = () => t.firstChild.offsetHeight;
  const start = () => t.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop + head();
  const draw = () => {
    if (!box?.isConnected) return;
    const y = box.scrollTop - start();
    const to = Math.min(rows.length, h ? Math.max(0, Math.ceil((y + box.clientHeight) / h)) + SPARE : 2 * SPARE);
    const from = h ? Math.max(0, Math.min(to, Math.floor(y / h) - SPARE)) : 0;
    for (const [i, n] of drawn)
      if (i < from || i >= to) {
        n.remove();
        drawn.delete(i);
      }
    let next = end;
    for (let i = to - 1; i >= from; i--) {
      if (!drawn.has(i)) {
        drawn.set(i, make(rows[i], i, rows));
        t.insertBefore(drawn.get(i), next);
      }
      next = drawn.get(i);
    }
    top.style.height = from * h + "px";
    end.style.height = (rows.length - to) * h + "px";
    hold();
  };
  // The width follows the drawn rows. It only grows, so columns do not jump during a scroll.
  const hold = () => {
    const w = auto < 0 ? 0 : (drawn.values().next().value?.children[auto].getBoundingClientRect().width ?? 0);
    if (w > (widest.get(label) ?? 0)) {
      widest.set(label, w);
      setCols();
    }
  };
  const setCols = () =>
    t.style.setProperty(
      "--cols",
      cols
        .map((c, i) => (i === auto ? `minmax(${widest.get(label) ?? 0}px, auto)` : (c.w ?? "minmax(0, 1fr)")))
        .join(" "),
    );
  t.find = (is) => rows.findIndex(is);
  t.place = () => (box && h ? (box.scrollTop - start()) / h : 0);
  t.goto = (at) => {
    box.scrollTop = at > 0 && h ? start() + at * h : 0;
    draw();
  };
  t.show = (i) => {
    const y = start() + i * h;
    if (y - head() < box.scrollTop) box.scrollTop = y - head();
    else if (y + h > box.scrollTop + box.clientHeight) box.scrollTop = y + h - box.clientHeight;
    draw();
  };
  t.grow = (all) => {
    rows = all;
    t.setAttribute("aria-rowcount", rows.length + 1);
    draw();
  };
  t.fit = () => {
    if (!t.isConnected) return;
    if (!box) {
      box = t.parentElement;
      box.addEventListener("scroll", draw, { passive: true });
      draw();
    }
    const now = drawn.values().next().value?.getBoundingClientRect().height;
    const at = t.place();
    if (now && now !== h) {
      h = now;
      if (at) t.goto(at);
    }
    draw();
  };
  t.append(top, end);
  t.setAttribute("aria-rowcount", rows.length + 1);
  setCols();
  new ResizeObserver(t.fit).observe(t);
}
function ordered(rows, cols, { key, asc }) {
  const by = cols.find((c) => c.key === key)?.by;
  const d = asc ? 1 : -1;
  if (!by) return rows; // the server did it, or the list has its own order
  return [...rows].sort((a, b) => {
    const x = by(a);
    const y = by(b);
    return d * (typeof x === "string" ? x.localeCompare(y) : x - y);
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
export function pattern(p, holes = []) {
  let n = 0;
  if (p === OTHERS) return el("code", { class: "pattern" }, hole("others", holes?.at(-1)?.examples));
  return el(
    "code",
    { class: "pattern" },
    p.split(" ").flatMap((w, i) => {
      const h = w in HOLES && holes?.[n++];
      return [i > 0 && " ", w in HOLES ? hole(h?.kind ?? HOLES[w], h?.examples) : w];
    }),
  );
}
// Groups of buttons with a thin line between them. Empty groups leave no line.
export const parts = (...groups) =>
  groups
    .map((g) => [g].flat(4).filter(Boolean))
    .filter((g) => g.length)
    .flatMap((g, i) => (i ? [el("span", { class: "split" }), ...g] : g));
// Two lines in one cell. A narrow list shows only the first one.
export const twoLines = (a, b) =>
  el("div", { class: "cut" }, el("div", { class: "cut" }, a), b && el("div", { class: "cut dim second" }, b));
export const toggle = (on, label, onchange, props = {}) =>
  el(
    "button",
    {
      type: "button",
      class: "toggle",
      role: "switch",
      "aria-checked": String(on),
      "aria-label": label,
      onclick: () => onchange(!on),
      ...props,
    },
    el("i"),
  );
// One of a few values, all visible. Options: [value, text].
export const choice = (label, value, options, onchange) =>
  el(
    "div",
    { class: "choice", role: "group", "aria-label": label },
    options.map(([v, text]) =>
      el(
        "button",
        { type: "button", "aria-pressed": String(v === value), "data-value": v, onclick: () => onchange(v) },
        text,
      ),
    ),
  );
// Links that look like tabs. Items: [address, text, current].
export const tabs = (label, items) =>
  el(
    "nav",
    { class: "tabs", "aria-label": label },
    items.map(([to, text, on]) =>
      el("a", { href: "#" + encodeURIComponent(to), "aria-current": on ? "page" : null }, text),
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
    const v = adding.text.trim();
    if (!v) return end();
    adding.text = "";
    onchange([...values, v]);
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
        oninput: (e) => {
          adding.text = e.target.value;
        },
        onkeydown: (e) => {
          if (e.key === "Enter" || e.key === ",") {
            e.preventDefault();
            add();
          } else if (e.key === "Escape") {
            e.stopPropagation();
            end();
          }
        },
      });
    if (input) input.value = adding.text;
    box.replaceChildren(
      ...values.map((v) =>
        el(
          "span",
          { class: "token" },
          v,
          el(
            "button",
            {
              type: "button",
              "aria-label": tr("remove-item", { item: v }),
              onclick: () => onchange(values.filter((x) => x !== v)),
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
export const skeleton = (n = 12) =>
  el(
    "div",
    { class: "skel", role: "status", "aria-label": tr("loading") },
    Array.from({ length: n }, () => el("div", {}, el("i"), el("b"), el("b"), el("b"))),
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
const showTip = (e) => {
  const t = e.target.closest?.("[data-tip]");
  tip.hidden = !t;
  if (!t) return;
  tip.textContent = t.dataset.tip;
  tip.classList.toggle("wide", t.dataset.tip.length > 50);
  const r = t.getBoundingClientRect();
  const w = tip.offsetWidth;
  const below = r.bottom + 34 < innerHeight;
  tip.style.left = Math.max(6, Math.min(innerWidth - w - 6, r.left + r.width / 2 - w / 2)) + "px";
  tip.style.top = (below ? r.bottom + 5 : r.top - tip.offsetHeight - 5) + "px";
};
document.addEventListener("pointerover", showTip);
document.addEventListener("focusin", (e) => e.target.matches(":focus-visible") && showTip(e));
document.addEventListener("click", () => {
  tip.hidden = true;
});

// One popup for menus and selects. Items: { text, side, mark, on, line, run }.
const menuBox = el("div", { id: "menu", popover: "auto" });
document.body.append(menuBox);
let menuAnchor = null;
let closedAt = 0;
let held = null;
menuBox.addEventListener("beforetoggle", (e) => {
  if (e.newState !== "closed") return;
  menuAnchor?.setAttribute("aria-expanded", "false");
  held?.classList.remove("held");
  closedAt = performance.now();
});
function popup(anchor, items, role) {
  // A click on the open button closes the popup first. Do not open it again.
  if (menuAnchor === anchor && performance.now() - closedAt < 250) return;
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
  menuBox.style.minWidth = Math.max(180, anchor.offsetWidth) + "px";
  menuBox.showPopover();
  anchor.setAttribute("aria-expanded", "true");
  const r = anchor.getBoundingClientRect();
  const left = role === "listbox" || anchor.classList.contains("spot") ? r.left : r.right - menuBox.offsetWidth;
  const fits = r.bottom + 6 + menuBox.offsetHeight < innerHeight - 8;
  menuBox.style.left = Math.max(8, Math.min(innerWidth - menuBox.offsetWidth - 8, left)) + "px";
  menuBox.style.top = Math.max(8, fits ? r.bottom + 6 : r.top - 6 - menuBox.offsetHeight) + "px";
  (menuBox.children[items.findIndex((i) => i.on)] ?? menuBox.firstChild).focus();
}
let typed = "";
let typedAt = 0;
menuBox.addEventListener("keydown", (e) => {
  e.stopPropagation(); // the shortcuts of the app must not run here
  const all = [...menuBox.children];
  const at = all.indexOf(document.activeElement);
  const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: all.length - 1 }[e.key];
  if (to !== undefined) {
    e.preventDefault();
    all[(to + all.length) % all.length].focus();
  } else if (e.key === "Escape" || e.key === "Tab") {
    e.preventDefault();
    menuBox.hidePopover();
    menuAnchor.focus();
  } else if (e.key.length === 1 && e.key !== " ") {
    typed = e.timeStamp - typedAt < 700 ? typed + e.key.toLowerCase() : e.key.toLowerCase();
    typedAt = e.timeStamp;
    all.find((b) => b.querySelector(".name").textContent.toLowerCase().startsWith(typed))?.focus();
  }
});
// A menu at the mouse. "items" gives { icon, text, on, line, run }. With Shift, the menu of the browser opens.
export function context(e, items) {
  if (e.shiftKey || e.target.closest("input, textarea")) return;
  const all = items();
  if (!all?.length) return;
  e.preventDefault();
  e.stopPropagation();
  tip.hidden = true;
  const row = e.currentTarget;
  const back = document.activeElement;
  const r = e.target.getBoundingClientRect();
  const key = !e.clientX && !e.clientY;
  const x = key ? r.left + 20 : e.clientX;
  const y = key ? r.bottom : e.clientY;
  // Each menu gets a new point, so that a second menu can open from the first.
  const spot = () => {
    document.querySelector(".spot")?.remove();
    const s = el("i", { class: "spot" });
    s.style.left = x + "px";
    s.style.top = y - 4 + "px";
    s.focus = () => back?.isConnected && back.focus();
    document.body.append(s);
    return s;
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
  const now = () => options.find((o) => String(o.value) === String(value)) ?? options[0];
  const text = el("span", { class: "cut name" }, now().text);
  const input = name && el("input", { type: "hidden", name, value: now().value });
  const show = () =>
    popup(
      btn,
      options.map((o) => ({
        ...o,
        on: o === now(),
        run: () => {
          if (o.action) return o.action();
          value = o.value;
          text.textContent = o.text;
          if (input) input.value = o.value;
          onchange?.(o.value);
        },
      })),
      "listbox",
    );
  // Code can set the value too, for example after a lookup.
  if (input)
    input.pick = (v) => {
      value = v;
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
      onkeydown: (e) => {
        if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          e.stopPropagation();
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
  toastBox.className = bad ? "bad" : stay ? "waits" : "";
  toastBox.hidden = !text;
  toastBox.replaceChildren(
    icon(bad ? "suspicious" : stay ? "clock" : "ok"),
    el("span", { class: "said" }, text),
    undo
      ? el(
          "button",
          {
            type: "button",
            class: "textbtn",
            onclick: () => {
              hide();
              undo();
            },
          },
          tr("undo"),
        )
      : act
        ? el(
            "button",
            {
              type: "button",
              class: "textbtn",
              onclick: () => {
                hide();
                act[1]();
              },
            },
            act[0],
          )
        : "",
    iconBtn("close", tr("close"), hide),
    time ? el("i") : "",
  );
  if (time) toastBox.style.setProperty("--time", time + "ms");
  if (!bad && !stay) toastTimer = setTimeout(hide, undo ? 9000 : 3500);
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
const shape = ([tag, at, kids = []]) => {
  const n = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const k in at) n.setAttribute(k, at[k]);
  n.append(...kids.map(shape));
  return n;
};
export const brand = () =>
  el(
    "div",
    { class: "brand" },
    shape(["svg", { class: "logo", viewBox: "0 0 64 64", "aria-hidden": "true" }, LOGO]),
    el("span", {}, "Sheaf", el("small", {}, tr("mail-client"))),
  );

// ---- found letters ----

const plain = (c) =>
  c
    .normalize("NFD")
    .replace(/\p{Mn}/gu, "")
    .toLowerCase()
    .replaceAll("ł", "l");
export const wordsOf = (q) => plain(q).split(/\s+/).filter(Boolean);
// The text with each found word marked. The search ignores case and accents, so this does too.
export function lit(text, words) {
  if (!text || !words?.length) return text;
  let flat = "";
  const at = [];
  const on = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++)
    for (const c of plain(text[i])) {
      flat += c;
      at.push(i);
    }
  for (const w of words)
    for (let i = flat.indexOf(w); i >= 0; i = flat.indexOf(w, i + w.length))
      for (let k = i; k < i + w.length; k++) on[at[k]] = 1;
  const out = [];
  for (let i = 0, j; i < text.length; i = j) {
    for (j = i + 1; j < text.length && on[j] === on[i]; j++);
    out.push(on[i] ? el("mark", {}, text.slice(i, j)) : text.slice(i, j));
  }
  return out;
}
