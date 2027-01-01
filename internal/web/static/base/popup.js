// The tip, the menus and the list of choices.
import { el, icon } from "./parts.js";

const LONG_TIP = 50; // letters, then the tip gets two lines
const TIP_ROOM = 34; // pixels below a button that a tip needs
const TIP_GAP = 5;
const EDGE = 8; // pixels that stay free at the edge of the window
const MENU_GAP = 6;
const MENU_WIDTH = 180;
const MENU_INDENT = 20; // for a menu that the keyboard opens
const SAME_CLICK = 250; // milliseconds: the click that closed the menu does not open it again
const TYPE_TIME = 700; // milliseconds between two letters of one word
const POINT_LIFT = 4; // pixels between the mouse and its menu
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
  tip.hidden = true;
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
            closedAt = 0; // the choice closed it, so it can open another menu at the same place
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
    items.map((i) => ({ ...i, mark: icon(i.icon), side: i.on ? "✓" : i.side })),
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
