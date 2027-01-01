import { GROUPS } from "../base/format.js";
import { tr } from "../base/l10n.js";
import { el, icon, iconBtn, toggle, tokens } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { groupName, groupOrder, guarded, isOwn, kindIcon, kindName, ruleOf } from "../core/groups.js";
import { pref } from "../core/look.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { CHECKS, terms } from "../core/why.js";
import { editGroup, removeGroup } from "./groupedit.js";

const SCROLL_ZONE = 40; // pixels at the edge of the list
const SCROLL_STEP = 12;

const unitsOf = (list) => [...document.querySelectorAll(`#list [data-unit="${list}"]`)];
function setOrder(list, id, before) {
  const now = list === "kinds" ? guarded() : groupOrder().slice(1);
  const next = now.filter((other) => String(other) !== id);
  next.splice(
    before === null ? next.length : next.findIndex((other) => String(other) === before),
    0,
    now.find((other) => String(other) === id),
  );
  if (next.join() === now.join()) return;
  let all = {};
  try {
    all = JSON.parse(app.state.prefs.order ?? "{}");
  } catch {
    /* starts new */
  }
  pref("order", JSON.stringify({ ...all, [list]: next }));
  page.render();
}
const unlift = (list) => unitsOf(list).forEach((one) => one.classList.remove("lifted", "drop-before", "drop-after"));
// Shows where the moved line lands. After a redraw the list calls it again.
function markDrop(list, id) {
  unlift(list);
  if (app.dragged.at === undefined) return;
  const all = unitsOf(list);
  const rest = all.filter((one) => one.dataset.id !== id);
  const next = rest.find((one) => one.dataset.id === app.dragged.at);
  all.find((one) => one.dataset.id === id)?.classList.add("lifted");
  if (next) next.classList.add("drop-before");
  else rest.at(-1)?.classList.add("drop-after");
}
function follow(event, list, id) {
  const view = $("#list .scroll");
  const box = view.getBoundingClientRect();
  document.body.classList.add("dragging");
  if (event.clientY < box.top + SCROLL_ZONE) view.scrollTop -= SCROLL_STEP;
  else if (event.clientY > box.bottom - SCROLL_ZONE) view.scrollTop += SCROLL_STEP;
  const next = unitsOf(list)
    .filter((one) => one.dataset.id !== id)
    .find((one) => {
      const rect = one.getBoundingClientRect();
      return event.clientY < rect.top + rect.height / 2;
    });
  app.dragged.at = next ? next.dataset.id : null;
  markDrop(list, id);
}
function drag(event, list, id) {
  if (event.button) return;
  event.preventDefault();
  event.currentTarget.focus();
  app.dragged = { list, id, at: undefined, mark: () => markDrop(list, id) };
  const stop = new AbortController();
  const listen = (type, listener) => window.addEventListener(type, listener, { signal: stop.signal, capture: true });
  const end = (isSaved) => {
    const { at } = app.dragged;
    app.dragged = null;
    stop.abort();
    unlift(list);
    document.body.classList.remove("dragging");
    if (!isSaved || at === undefined) return;
    setOrder(list, id, at);
    focusGrip(list, id);
  };
  listen("pointermove", (move) => ($("#list .scroll") ? follow(move, list, id) : end(false)));
  listen("pointerup", () => end(true));
  listen("pointercancel", () => end(false));
  listen("blur", (blur) => blur.target === window && end(false)); // a redraw also blurs the handle
  listen("keydown", (press) => {
    if (press.key !== "Escape") return;
    press.preventDefault();
    press.stopPropagation();
    end(false);
  });
}
function moveByKey(event, list, id) {
  if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
  event.preventDefault();
  event.stopPropagation();
  const ids = unitsOf(list).map((one) => one.dataset.id);
  const i = ids.indexOf(id);
  const isUp = event.key === "ArrowUp";
  if (isUp ? i === 0 : i === ids.length - 1) return;
  setOrder(list, id, isUp ? ids[i - 1] : (ids[i + 2] ?? null));
  focusGrip(list, id);
}
const grip = (list, id, name) =>
  el(
    "button",
    {
      type: "button",
      class: "grip",
      "aria-label": tr("order-move", { name }),
      title: tr("order-tip"),
      onpointerdown: (event) => drag(event, list, id),
      onkeydown: (event) => moveByKey(event, list, id),
    },
    icon("grip"),
  );
export const focusGrip = (list, id) =>
  unitsOf(list)
    .find((one) => one.dataset.id === id)
    ?.querySelector(".grip")
    ?.focus({ preventScroll: true });
const unit = ({ list, id, name }, line, inner) => {
  line.prepend(grip(list, id, name));
  line.classList.add("moves");
  return el("div", { class: "unit", "data-unit": list, "data-id": id }, line, inner);
};
// All groups in the order of the menu. The protected groups are inside "Protected".
export function groupUnits() {
  const fixed = (group, about) =>
    el(
      "div",
      { class: "line" },
      icon(GROUPS[group]),
      el("div", { class: "cut" }, el("div", {}, groupName(group)), el("div", { class: "cut dim" }, tr(about))),
      el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock")),
    );
  const lines = {
    [GROUP.SUSPICIOUS]: () => builtin(ruleOf("Suspicious")),
    [GROUP.PROTECTED]: () => fixed(GROUP.PROTECTED, "about-Protected"),
    [GROUP.PATTERNS]: () => fixed(GROUP.PATTERNS, "about-Patterns"),
    [GROUP.MIXED]: () => fixed(GROUP.MIXED, "about-Mixed"),
    [GROUP.SINGLE]: () => fixed(GROUP.SINGLE, "about-Single"),
    [GROUP.PEOPLE]: () => builtin(ruleOf("People")),
    [GROUP.SPAM]: () => fixed(GROUP.SPAM, "about-Spam"),
  };
  const kinds = () =>
    guarded().map((key) => unit({ list: "kinds", id: key, name: kindName(key) }, builtin(ruleOf(key))));
  return groupOrder().map((group) =>
    group === GROUP.PATTERNS
      ? el("div", { class: "pinned" }, lines[group]())
      : unit(
          { list: "groups", id: String(group), name: groupName(group) },
          lines[group](),
          group === GROUP.PROTECTED && el("div", { class: "inside" }, kinds()),
        ),
  );
}
// People and Suspicious take senders, all other groups also take words and domains.
const takesSenders = (rule) => ["People", "Suspicious"].includes(rule.name);
async function save(rule, change, key) {
  const { name, off, auto, also, except } = rule;
  await run("builtin", { Name: name, off, auto, also, except, ...change }, () => "");
  if (key) document.querySelector(`[data-key="${key}"]`)?.focus();
}
function builtin(rule) {
  const isOpen = app.builtinEdit === rule.name;
  return el(
    "div",
    { class: "line rule" + (rule.off ? " off" : "") + (isOpen ? " open" : ""), "data-rule": rule.name },
    icon(kindIcon(rule.name)),
    titleBtn(rule, isOpen),
    ruleTools(rule),
    isOpen && editView(rule),
  );
}
const changesOf = (rule) =>
  [
    rule.off && tr("rule-off"),
    rule.also.length && tr("rule-added", { n: rule.also.length }),
    rule.except.length && tr("rule-excluded", { n: rule.except.length }),
    rule.auto && tr("rule-auto-on"),
  ]
    .filter(Boolean)
    .join(", ");
function titleBtn(rule, isOpen) {
  const changes = changesOf(rule);
  const about = isOwn(rule.name) ? rule.also.join(", ") || tr("about-own") : tr("about-" + rule.name);
  const fold = () => {
    app.builtinEdit = isOpen ? "" : rule.name;
    page.renderList();
    document.querySelector(`[data-rule="${rule.name}"] button.cut`)?.focus();
  };
  return el(
    "button",
    { type: "button", class: "cut", "aria-expanded": String(isOpen), onclick: fold },
    el(
      "div",
      {},
      kindName(rule.name),
      icon("down", isOpen ? "fold up" : "fold"),
      changes && el("span", { class: "changed" }, changes),
    ),
    el("div", { class: "cut dim" }, about),
  );
}
function ruleTools(rule) {
  const name = kindName(rule.name);
  const reset = () => run("builtin/reset", { Name: rule.name }, () => tr("rule-reset-done", { name }));
  return el(
    "div",
    { class: "end" },
    guarded().includes(rule.name) && iconBtn("edit", tr("group-edit"), () => editGroup(rule.name)),
    isOwn(rule.name) && iconBtn("remove", tr("group-remove"), () => removeGroup(rule.name)),
    !rule.default && !isOwn(rule.name) && iconBtn("reset", tr("rule-reset"), reset),
    rule.name === "Suspicious"
      ? el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock"))
      : toggle(!rule.off, name, (isOn) => save(rule, { off: !isOn })),
  );
}
function editView(rule) {
  const isSenders = takesSenders(rule);
  const canAuto = guarded().includes(rule.name) && !isOwn(rule.name) && !rule.off;
  const own = isSenders ? `rule-${rule.name.toLowerCase()}-` : "rule-";
  const words = (part) =>
    tokens({
      label: tr(own + part),
      key: `${rule.name}:${part}`,
      values: rule[part],
      hint: tr(isSenders ? "rule-hint-sender" : "rule-hint-any"),
      onchange: (value) => save(rule, { [part]: value }, `${rule.name}:${part}`),
    });
  return el(
    "div",
    { class: "edit" },
    canAuto &&
      el(
        "div",
        { class: "auto" },
        el("div", {}, el("div", {}, tr("rule-auto")), el("div", { class: "dim" }, tr("rule-auto-about"))),
        toggle(!!rule.auto, tr("rule-auto"), (isOn) => save(rule, { auto: isOn })),
      ),
    CHECKS[rule.name] && checksView(rule.name),
    terms(tr("terms-subject"), rule.terms.subject, rule.name + ":s"),
    terms(tr(isSenders ? "terms-brands" : "terms-domains"), rule.terms.domains, rule.name + ":d"),
    terms(tr(isSenders ? "terms-robots" : "terms-names"), rule.terms.names, rule.name + ":n"),
    words("also"),
    words("except"),
  );
}
function checksView(name) {
  const lines = Array.from({ length: CHECKS[name] }, (_, i) => tr(`check-${name.toLowerCase()}-${i + 1}`));
  return el(
    "div",
    { class: "lab" },
    tr("terms-checks"),
    el(
      "ul",
      {},
      lines.map((line) => el("li", {}, line)),
    ),
  );
}
