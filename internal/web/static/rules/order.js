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
function grip(list, item, name) {
  const id = String(item);
  const drop = () => unitsOf(list).forEach((one) => one.classList.remove("lifted", "drop-before", "drop-after"));
  const mark = () => {
    drop();
    if (app.dragged.at === undefined) return;
    const all = unitsOf(list);
    const rest = all.filter((one) => one.dataset.id !== id);
    const next = rest.find((one) => one.dataset.id === app.dragged.at);
    all.find((one) => one.dataset.id === id)?.classList.add("lifted");
    if (next) next.classList.add("drop-before");
    else rest.at(-1)?.classList.add("drop-after");
  };
  const down = (event) => {
    if (event.button) return;
    event.preventDefault();
    event.currentTarget.focus();
    app.dragged = { list, id, at: undefined, mark };
    const stop = new AbortController();
    const listen = (type, listener) => window.addEventListener(type, listener, { signal: stop.signal, capture: true });
    const end = (save) => {
      const dragged = app.dragged;
      app.dragged = null;
      stop.abort();
      drop();
      document.body.classList.remove("dragging");
      if (save && dragged.at !== undefined) {
        setOrder(list, id, dragged.at);
        focusGrip(list, id);
      }
    };
    listen("pointermove", (move) => {
      const box = $("#list .scroll")?.getBoundingClientRect();
      if (!box) return end(false);
      document.body.classList.add("dragging");
      if (move.clientY < box.top + SCROLL_ZONE) $("#list .scroll").scrollTop -= SCROLL_STEP;
      else if (move.clientY > box.bottom - SCROLL_ZONE) $("#list .scroll").scrollTop += SCROLL_STEP;
      const next = unitsOf(list)
        .filter((one) => one.dataset.id !== id)
        .find((one) => {
          const rect = one.getBoundingClientRect();
          return move.clientY < rect.top + rect.height / 2;
        });
      app.dragged.at = next ? next.dataset.id : null;
      mark();
    });
    listen("pointerup", () => end(true));
    listen("pointercancel", () => end(false));
    listen("blur", (blur) => blur.target === window && end(false)); // a redraw also blurs the handle
    listen("keydown", (press) => {
      if (press.key === "Escape") {
        press.preventDefault();
        press.stopPropagation();
        end(false);
      }
    });
  };
  const key = (event) => {
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
    event.preventDefault();
    event.stopPropagation();
    const ids = unitsOf(list).map((one) => one.dataset.id);
    const i = ids.indexOf(id);
    const isUp = event.key === "ArrowUp";
    if (isUp ? i > 0 : i < ids.length - 1) {
      setOrder(list, id, isUp ? ids[i - 1] : (ids[i + 2] ?? null));
      focusGrip(list, id);
    }
  };
  return el(
    "button",
    {
      type: "button",
      class: "grip",
      "aria-label": tr("order-move", { name }),
      title: tr("order-tip"),
      onpointerdown: down,
      onkeydown: key,
    },
    icon("grip"),
  );
}
export const focusGrip = (list, id) =>
  unitsOf(list)
    .find((one) => one.dataset.id === id)
    ?.querySelector(".grip")
    ?.focus({ preventScroll: true });
const unit = (list, id, name, line, inner) => {
  line.prepend(grip(list, id, name));
  line.classList.add("moves");
  return el("div", { class: "unit", "data-unit": list, "data-id": String(id) }, line, inner);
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
  return groupOrder().map((group) =>
    group === GROUP.PATTERNS
      ? el("div", { class: "pinned" }, lines[GROUP.PATTERNS]())
      : unit(
          "groups",
          group,
          groupName(group),
          lines[group](),
          group === GROUP.PROTECTED &&
            el(
              "div",
              { class: "inside" },
              guarded().map((key) => unit("kinds", key, kindName(key), builtin(ruleOf(key)))),
            ),
        ),
  );
}
function builtin(rule) {
  const senders = rule.name === "People" || rule.name === "Suspicious";
  const own = senders ? `rule-${rule.name.toLowerCase()}-` : "rule-";
  const name = kindName(rule.name);
  const open = app.builtinEdit === rule.name;
  const save = async (change, key) => {
    await run(
      "builtin",
      { Name: rule.name, off: rule.off, auto: rule.auto, also: rule.also, except: rule.except, ...change },
      () => "",
    );
    if (key) document.querySelector(`[data-key="${key}"]`)?.focus();
  };
  const changes = [
    rule.off && tr("rule-off"),
    rule.also.length && tr("rule-added", { n: rule.also.length }),
    rule.except.length && tr("rule-excluded", { n: rule.except.length }),
    rule.auto && tr("rule-auto-on"),
  ]
    .filter(Boolean)
    .join(", ");
  const hint = tr(senders ? "rule-hint-sender" : "rule-hint-any");
  const mail = rule.terms;
  const keyOf = (part) => rule.name + ":" + part;
  const text = el(
    "button",
    {
      type: "button",
      class: "cut",
      "aria-expanded": String(open),
      onclick: () => {
        app.builtinEdit = open ? "" : rule.name;
        page.renderList();
        document.querySelector(`[data-rule="${rule.name}"] button.cut`)?.focus();
      },
    },
    el("div", {}, name, icon("down", open ? "fold up" : "fold"), changes && el("span", { class: "changed" }, changes)),
    el(
      "div",
      { class: "cut dim" },
      isOwn(rule.name) ? rule.also.join(", ") || tr("about-own") : tr("about-" + rule.name),
    ),
  );
  return el(
    "div",
    { class: "line rule" + (rule.off ? " off" : "") + (open ? " open" : ""), "data-rule": rule.name },
    icon(kindIcon(rule.name)),
    text,
    el(
      "div",
      { class: "end" },
      guarded().includes(rule.name) && iconBtn("edit", tr("group-edit"), () => editGroup(rule.name)),
      isOwn(rule.name) && iconBtn("remove", tr("group-remove"), () => removeGroup(rule.name)),
      !rule.default &&
        !isOwn(rule.name) &&
        iconBtn("reset", tr("rule-reset"), () =>
          run("builtin/reset", { Name: rule.name }, () => tr("rule-reset-done", { name })),
        ),
      rule.name === "Suspicious"
        ? el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock"))
        : toggle(!rule.off, name, (isOn) => save({ off: !isOn })),
    ),
    open &&
      el(
        "div",
        { class: "edit" },
        guarded().includes(rule.name) &&
          !isOwn(rule.name) &&
          !rule.off &&
          el(
            "div",
            { class: "auto" },
            el("div", {}, el("div", {}, tr("rule-auto")), el("div", { class: "dim" }, tr("rule-auto-about"))),
            toggle(!!rule.auto, tr("rule-auto"), (isOn) => save({ auto: isOn })),
          ),
        CHECKS[rule.name] &&
          el(
            "div",
            { class: "lab" },
            tr("terms-checks"),
            el(
              "ul",
              {},
              Array.from({ length: CHECKS[rule.name] }, (_, i) =>
                el("li", {}, tr(`check-${rule.name.toLowerCase()}-${i + 1}`)),
              ),
            ),
          ),
        terms(tr("terms-subject"), mail.subject, keyOf("s")),
        terms(tr(senders ? "terms-brands" : "terms-domains"), mail.domains, keyOf("d")),
        terms(tr(senders ? "terms-robots" : "terms-names"), mail.names, keyOf("n")),
        tokens({
          label: tr(own + "also"),
          key: keyOf("also"),
          values: rule.also,
          hint,
          onchange: (value) => save({ also: value }, keyOf("also")),
        }),
        tokens({
          label: tr(own + "except"),
          key: keyOf("except"),
          values: rule.except,
          hint,
          onchange: (value) => save({ except: value }, keyOf("except")),
        }),
      ),
  );
}
