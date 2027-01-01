import { avatar, el, lit, wordsOf } from "../base/ui.js";
import { app } from "../core/state.js";
import { showSave } from "./compose.js";
import { named } from "./contacts.js";

export function addressInput(d, name, label) {
  let list = [];
  let at = -1;
  let asked = 0;
  const box = el("div", {
    class: "people-list",
    role: "listbox",
    id: "people-" + name,
    "aria-label": label,
    hidden: true,
  });
  const hide = () => {
    asked++;
    box.hidden = true;
    list = [];
    at = -1;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  };
  const mark = (n) => {
    at = n;
    [...box.children].forEach((o, i) => {
      o.setAttribute("aria-selected", String(i === n));
      if (i === n) {
        input.setAttribute("aria-activedescendant", o.id);
        o.scrollIntoView({ block: "nearest" });
      }
    });
  };
  // A comma in quotes is a part of a name.
  const cut = (v) => {
    let q = false;
    let i = 0;
    for (let k = 0; k < v.length; k++) {
      if (v[k] === '"') q = !q;
      else if (!q && (v[k] === "," || v[k] === ";")) i = k + 1;
    }
    return i;
  };
  const pick = (c) => {
    const i = cut(input.value);
    input.value = d[name] = input.value.slice(0, i).trimEnd() + (i ? " " : "") + named(c) + ", ";
    hide();
    showSave();
    input.focus();
    input.scrollLeft = input.scrollWidth;
  };
  const show = async () => {
    const mine = ++asked;
    const i = cut(input.value);
    const words = wordsOf(input.value.slice(i));
    if (!words.length || input.selectionStart < i) return hide();
    const all = (await app.contacts) ?? [];
    if (mine !== asked || document.activeElement !== input) return;
    const used = input.value.slice(0, i).toLowerCase();
    const score = (c) => {
      const n = wordsOf(c.name || "");
      const a = c.addr.toLowerCase();
      if (!words.every((w) => a.includes(w) || n.some((x) => x.includes(w)))) return 0;
      return words.every((w) => a.startsWith(w) || n.some((x) => x.startsWith(w))) ? 2 : 1;
    };
    list = all
      .map((c) => [score(c), c])
      .filter(([s, c]) => s && !used.includes(c.addr.toLowerCase()))
      .sort((x, y) => y[0] - x[0])
      .slice(0, 6)
      .map(([, c]) => c);
    if (!list.length || (list.length === 1 && input.value.slice(i).trim().toLowerCase() === list[0].addr.toLowerCase()))
      return hide();
    box.replaceChildren(
      ...list.map((c, k) =>
        el(
          "div",
          {
            class: "opt",
            role: "option",
            id: `people-${name}-${k}`,
            "aria-selected": "false",
            onpointerdown: (e) => {
              e.preventDefault();
              pick(c);
            },
            onpointermove: () => at !== k && mark(k),
          },
          avatar(c.name || c.addr, c.addr),
          el("div", { class: "cut" }, lit(c.name || c.addr, words)),
          c.name && c.name !== c.addr && el("div", { class: "cut dim" }, lit(c.addr, words)),
        ),
      ),
    );
    box.hidden = false;
    input.setAttribute("aria-expanded", "true");
    mark(0);
  };
  const input = el("input", {
    name,
    value: d[name],
    autocomplete: "off",
    spellcheck: "false",
    role: "combobox",
    "aria-expanded": "false",
    "aria-autocomplete": "list",
    "aria-controls": box.id,
    oninput: (e) => {
      d[name] = e.target.value;
      show();
    },
    onblur: hide,
    onkeydown: (e) => {
      if (box.hidden || e.isComposing || e.ctrlKey || e.metaKey) return;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        mark((at + (e.key === "ArrowDown" ? 1 : list.length - 1)) % list.length);
      } else if (e.key === "Enter" || (e.key === "Tab" && !e.shiftKey)) {
        e.preventDefault();
        pick(list[at]);
      } else if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        hide();
      }
    },
  });
  return el("label", { class: "to" }, el("span", {}, label), input, box);
}
