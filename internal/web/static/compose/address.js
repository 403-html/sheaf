import { avatar, el, lit, wordsOf } from "../base/ui.js";
import { app } from "../core/state.js";
import { showSave } from "./compose.js";
import { named } from "./contacts.js";

const OFFERS = 6; // suggestions at once

export function addressInput(draft, name, label) {
  let list = [];
  let index = -1;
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
    index = -1;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  };
  const mark = (next) => {
    index = next;
    [...box.children].forEach((option, i) => {
      option.setAttribute("aria-selected", String(i === next));
      if (i === next) {
        input.setAttribute("aria-activedescendant", option.id);
        option.scrollIntoView({ block: "nearest" });
      }
    });
  };
  // A comma in quotes is a part of a name.
  const cut = (text) => {
    let quoted = false;
    let i = 0;
    for (let key = 0; key < text.length; key++) {
      if (text[key] === '"') quoted = !quoted;
      else if (!quoted && (text[key] === "," || text[key] === ";")) i = key + 1;
    }
    return i;
  };
  const pick = (person) => {
    const i = cut(input.value);
    input.value = draft[name] = input.value.slice(0, i).trimEnd() + (i ? " " : "") + named(person) + ", ";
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
    const score = (mail) => {
      const names = wordsOf(mail.name || "");
      const address = mail.addr.toLowerCase();
      if (!words.every((word) => address.includes(word) || names.some((part) => part.includes(word)))) return 0;
      return words.every((word) => address.startsWith(word) || names.some((part) => part.startsWith(word))) ? 2 : 1;
    };
    list = all
      .map((person) => [score(person), person])
      .filter(([points, person]) => points && !used.includes(person.addr.toLowerCase()))
      .sort((first, second) => second[0] - first[0])
      .slice(0, OFFERS)
      .map(([, person]) => person);
    if (!list.length || (list.length === 1 && input.value.slice(i).trim().toLowerCase() === list[0].addr.toLowerCase()))
      return hide();
    box.replaceChildren(
      ...list.map((mail, key) =>
        el(
          "div",
          {
            class: "opt",
            role: "option",
            id: `people-${name}-${key}`,
            "aria-selected": "false",
            onpointerdown: (event) => {
              event.preventDefault();
              pick(mail);
            },
            onpointermove: () => index !== key && mark(key),
          },
          avatar(mail.name || mail.addr, mail.addr),
          el("div", { class: "cut" }, lit(mail.name || mail.addr, words)),
          mail.name && mail.name !== mail.addr && el("div", { class: "cut dim" }, lit(mail.addr, words)),
        ),
      ),
    );
    box.hidden = false;
    input.setAttribute("aria-expanded", "true");
    mark(0);
  };
  const input = el("input", {
    name,
    value: draft[name],
    autocomplete: "off",
    spellcheck: "false",
    role: "combobox",
    "aria-expanded": "false",
    "aria-autocomplete": "list",
    "aria-controls": box.id,
    oninput: (event) => {
      draft[name] = event.target.value;
      show();
    },
    onblur: hide,
    onkeydown: (event) => {
      if (box.hidden || event.isComposing || event.ctrlKey || event.metaKey) return;
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        mark((index + (event.key === "ArrowDown" ? 1 : list.length - 1)) % list.length);
      } else if (event.key === "Enter" || (event.key === "Tab" && !event.shiftKey)) {
        event.preventDefault();
        pick(list[index]);
      } else if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        hide();
      }
    },
  });
  return el("label", { class: "to" }, el("span", {}, label), input, box);
}
