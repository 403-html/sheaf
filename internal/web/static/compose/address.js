import { avatar, el, lit, wordsOf } from "../base/ui.js";
import { app } from "../core/state.js";
import { showSave } from "./compose.js";
import { named } from "./contacts.js";

const OFFERS = 6; // suggestions at once

export const addressInput = (draft, name, label) => new AddressInput(draft, name, label).view;

// A comma in quotes is a part of a name. This gives the place where the last address starts.
function lastStart(text) {
  let isQuoted = false;
  let start = 0;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === '"') isQuoted = !isQuoted;
    else if (!isQuoted && (text[i] === "," || text[i] === ";")) start = i + 1;
  }
  return start;
}
// 2: each word starts a name or the address. 1: each word is somewhere in them.
function score(person, words) {
  const names = wordsOf(person.name || "");
  const address = person.addr.toLowerCase();
  const fits = (test) => words.every((word) => test(address, word) || names.some((part) => test(part, word)));
  if (!fits((text, word) => text.includes(word))) return 0;
  return fits((text, word) => text.startsWith(word)) ? 2 : 1;
}
class AddressInput {
  list = []; // the people in the open list
  index = -1;
  asked = 0;
  constructor(draft, name, label) {
    this.draft = draft;
    this.name = name;
    this.box = el("div", {
      class: "people-list",
      role: "listbox",
      id: "people-" + name,
      "aria-label": label,
      hidden: true,
    });
    this.input = el("input", {
      name,
      value: draft[name],
      autocomplete: "off",
      spellcheck: "false",
      role: "combobox",
      "aria-expanded": "false",
      "aria-autocomplete": "list",
      "aria-controls": this.box.id,
      oninput: () => {
        draft[name] = this.input.value;
        this.show();
      },
      onblur: () => this.hide(),
      onkeydown: (event) => this.key(event),
    });
    this.view = el("label", { class: "to" }, el("span", {}, label), this.input, this.box);
  }
  hide() {
    this.asked++;
    this.box.hidden = true;
    this.list = [];
    this.index = -1;
    this.input.setAttribute("aria-expanded", "false");
    this.input.removeAttribute("aria-activedescendant");
  }
  mark(next) {
    this.index = next;
    [...this.box.children].forEach((option, i) => option.setAttribute("aria-selected", String(i === next)));
    const now = this.box.children[next];
    this.input.setAttribute("aria-activedescendant", now.id);
    now.scrollIntoView({ block: "nearest" });
  }
  pick(person) {
    const { input } = this;
    const start = lastStart(input.value);
    const before = input.value.slice(0, start).trimEnd() + (start ? " " : "");
    input.value = this.draft[this.name] = before + named(person) + ", ";
    this.hide();
    showSave();
    input.focus();
    input.scrollLeft = input.scrollWidth;
  }
  async show() {
    const { input } = this;
    const mine = ++this.asked;
    const start = lastStart(input.value);
    const typed = input.value.slice(start).trim().toLowerCase();
    const words = wordsOf(typed);
    if (!words.length || input.selectionStart < start) return this.hide();
    const all = (await app.contacts) ?? [];
    if (mine !== this.asked || document.activeElement !== input) return;
    const used = input.value.slice(0, start).toLowerCase();
    const list = all
      .map((person) => [score(person, words), person])
      .filter(([points, person]) => points && !used.includes(person.addr.toLowerCase()))
      .sort((first, second) => second[0] - first[0])
      .slice(0, OFFERS)
      .map(([, person]) => person);
    if (!list.length || (list.length === 1 && typed === list[0].addr.toLowerCase())) return this.hide();
    this.list = list;
    this.box.replaceChildren(...list.map((person, i) => this.line(person, i, words)));
    this.box.hidden = false;
    input.setAttribute("aria-expanded", "true");
    this.mark(0);
  }
  line(person, i, words) {
    return el(
      "div",
      {
        class: "opt",
        role: "option",
        id: `people-${this.name}-${i}`,
        "aria-selected": "false",
        onpointerdown: (event) => {
          event.preventDefault(); // the field keeps the focus
          this.pick(person);
        },
        onpointermove: () => this.index !== i && this.mark(i),
      },
      avatar(person.name || person.addr, person.addr),
      el("div", { class: "cut" }, lit(person.name || person.addr, words)),
      person.name && person.name !== person.addr && el("div", { class: "cut dim" }, lit(person.addr, words)),
    );
  }
  key(event) {
    if (this.box.hidden || event.isComposing || event.ctrlKey || event.metaKey) return;
    const step = { ArrowDown: 1, ArrowUp: this.list.length - 1 }[event.key];
    const isPick = event.key === "Enter" || (event.key === "Tab" && !event.shiftKey);
    if (!step && step !== 0 && !isPick && event.key !== "Escape") return;
    event.preventDefault();
    if (isPick) return this.pick(this.list[this.index]);
    if (event.key !== "Escape") return this.mark((this.index + step) % this.list.length);
    event.stopPropagation();
    this.hide();
  }
}
