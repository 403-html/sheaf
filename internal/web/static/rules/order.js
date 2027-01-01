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

const unitsOf = (list) => [...document.querySelectorAll(`#list [data-unit="${list}"]`)];
function setOrder(list, id, at) {
  const now = list === "kinds" ? guarded() : groupOrder().slice(1);
  const next = now.filter((x) => String(x) !== id);
  next.splice(
    at === null ? next.length : next.findIndex((x) => String(x) === at),
    0,
    now.find((x) => String(x) === id),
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
function grip(list, id, name) {
  id = String(id);
  const drop = () => unitsOf(list).forEach((u) => u.classList.remove("lifted", "drop-before", "drop-after"));
  const mark = () => {
    drop();
    if (app.dragged.at === undefined) return;
    const all = unitsOf(list);
    const rest = all.filter((u) => u.dataset.id !== id);
    const next = rest.find((u) => u.dataset.id === app.dragged.at);
    all.find((u) => u.dataset.id === id)?.classList.add("lifted");
    next ? next.classList.add("drop-before") : rest.at(-1)?.classList.add("drop-after");
  };
  const down = (e) => {
    if (e.button) return;
    e.preventDefault();
    e.currentTarget.focus();
    app.dragged = { list, id, at: undefined, mark };
    const stop = new AbortController();
    const on = (type, f) => window.addEventListener(type, f, { signal: stop.signal, capture: true });
    const end = (save) => {
      const d = app.dragged;
      app.dragged = null;
      stop.abort();
      drop();
      document.body.classList.remove("dragging");
      if (save && d.at !== undefined) {
        setOrder(list, id, d.at);
        focusGrip(list, id);
      }
    };
    on("pointermove", (m) => {
      const box = $("#list .scroll")?.getBoundingClientRect();
      if (!box) return end(false);
      document.body.classList.add("dragging");
      if (m.clientY < box.top + 40) $("#list .scroll").scrollTop -= 12;
      else if (m.clientY > box.bottom - 40) $("#list .scroll").scrollTop += 12;
      const next = unitsOf(list)
        .filter((u) => u.dataset.id !== id)
        .find((u) => {
          const r = u.getBoundingClientRect();
          return m.clientY < r.top + r.height / 2;
        });
      app.dragged.at = next ? next.dataset.id : null;
      mark();
    });
    on("pointerup", () => end(true));
    on("pointercancel", () => end(false));
    on("blur", (x) => x.target === window && end(false)); // a redraw also blurs the handle
    on("keydown", (k) => {
      if (k.key === "Escape") {
        k.preventDefault();
        k.stopPropagation();
        end(false);
      }
    });
  };
  const key = (e) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    e.stopPropagation();
    const ids = unitsOf(list).map((u) => u.dataset.id);
    const i = ids.indexOf(id);
    const up = e.key === "ArrowUp";
    if (up ? i > 0 : i < ids.length - 1) {
      setOrder(list, id, up ? ids[i - 1] : (ids[i + 2] ?? null));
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
    .find((u) => u.dataset.id === id)
    ?.querySelector(".grip")
    ?.focus({ preventScroll: true });
const unit = (list, id, name, line, inner) => {
  line.prepend(grip(list, id, name));
  line.classList.add("moves");
  return el("div", { class: "unit", "data-unit": list, "data-id": String(id) }, line, inner);
};
// All groups in the order of the menu. The protected groups are inside "Protected".
export function groupUnits() {
  const fixed = (g, about) =>
    el(
      "div",
      { class: "line" },
      icon(GROUPS[g]),
      el("div", { class: "cut" }, el("div", {}, groupName(g)), el("div", { class: "cut dim" }, tr(about))),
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
  return groupOrder().map((g) =>
    g === GROUP.PATTERNS
      ? el("div", { class: "pinned" }, lines[GROUP.PATTERNS]())
      : unit(
          "groups",
          g,
          groupName(g),
          lines[g](),
          g === GROUP.PROTECTED &&
            el(
              "div",
              { class: "inside" },
              guarded().map((k) => unit("kinds", k, kindName(k), builtin(ruleOf(k)))),
            ),
        ),
  );
}
function builtin(b) {
  const senders = b.name === "People" || b.name === "Suspicious";
  const own = senders ? `rule-${b.name.toLowerCase()}-` : "rule-";
  const name = kindName(b.name);
  const open = app.builtinEdit === b.name;
  const save = async (change, key) => {
    await run(
      "builtin",
      { Name: b.name, off: b.off, auto: b.auto, also: b.also, except: b.except, ...change },
      () => "",
    );
    if (key) document.querySelector(`[data-key="${key}"]`)?.focus();
  };
  const changes = [
    b.off && tr("rule-off"),
    b.also.length && tr("rule-added", { n: b.also.length }),
    b.except.length && tr("rule-excluded", { n: b.except.length }),
    b.auto && tr("rule-auto-on"),
  ]
    .filter(Boolean)
    .join(", ");
  const hint = tr(senders ? "rule-hint-sender" : "rule-hint-any");
  const t = b.terms;
  const k = (x) => b.name + ":" + x;
  const text = el(
    "button",
    {
      type: "button",
      class: "cut",
      "aria-expanded": String(open),
      onclick: () => {
        app.builtinEdit = open ? "" : b.name;
        page.renderList();
        document.querySelector(`[data-rule="${b.name}"] button.cut`)?.focus();
      },
    },
    el("div", {}, name, icon("down", open ? "fold up" : "fold"), changes && el("span", { class: "changed" }, changes)),
    el("div", { class: "cut dim" }, isOwn(b.name) ? b.also.join(", ") || tr("about-own") : tr("about-" + b.name)),
  );
  return el(
    "div",
    { class: "line rule" + (b.off ? " off" : "") + (open ? " open" : ""), "data-rule": b.name },
    icon(kindIcon(b.name)),
    text,
    el(
      "div",
      { class: "end" },
      guarded().includes(b.name) && iconBtn("edit", tr("group-edit"), () => editGroup(b.name)),
      isOwn(b.name) && iconBtn("remove", tr("group-remove"), () => removeGroup(b.name)),
      !b.default &&
        !isOwn(b.name) &&
        iconBtn("reset", tr("rule-reset"), () =>
          run("builtin/reset", { Name: b.name }, () => tr("rule-reset-done", { name })),
        ),
      b.name === "Suspicious"
        ? el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock"))
        : toggle(!b.off, name, (on) => save({ off: !on })),
    ),
    open &&
      el(
        "div",
        { class: "edit" },
        guarded().includes(b.name) &&
          !isOwn(b.name) &&
          !b.off &&
          el(
            "div",
            { class: "auto" },
            el("div", {}, el("div", {}, tr("rule-auto")), el("div", { class: "dim" }, tr("rule-auto-about"))),
            toggle(!!b.auto, tr("rule-auto"), (on) => save({ auto: on })),
          ),
        CHECKS[b.name] &&
          el(
            "div",
            { class: "lab" },
            tr("terms-checks"),
            el(
              "ul",
              {},
              Array.from({ length: CHECKS[b.name] }, (_, i) =>
                el("li", {}, tr(`check-${b.name.toLowerCase()}-${i + 1}`)),
              ),
            ),
          ),
        terms(tr("terms-subject"), t.subject, k("s")),
        terms(tr(senders ? "terms-brands" : "terms-domains"), t.domains, k("d")),
        terms(tr(senders ? "terms-robots" : "terms-names"), t.names, k("n")),
        tokens(tr(own + "also"), k("also"), b.also, hint, (v) => save({ also: v }, k("also"))),
        tokens(tr(own + "except"), k("except"), b.except, hint, (v) => save({ except: v }, k("except"))),
      ),
  );
}
