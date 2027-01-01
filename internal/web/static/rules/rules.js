import { dateOf, when } from "../base/format.js";
import { locale, num, tr } from "../base/l10n.js";
import { chip, choice, el, empty, icon, iconBtn, pattern, tabs } from "../base/ui.js";
import { holesOf } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { groupRules, isOwn } from "../core/groups.js";
import { run } from "../core/run.js";
import { dataTable } from "../core/sorting.js";
import { page } from "../core/state.js";
import { editGroup } from "./groupedit.js";
import { newRule } from "./newrule.js";
import { groupUnits } from "./order.js";
import { myRules } from "./own.js";

const KINDS = ["archive", "later", "spam", "delete", "group", "keep", "sender", "left", "folder"];
const COLORS = { spam: "red", delete: "red", group: "green", keep: "green", later: "amber", archive: "blue" };
let ruleKind = "";

export function rules(arg) {
  const isBuilt = arg === "built";
  const newBtn = el(
    "button",
    { type: "button", class: "btn", onclick: () => (isBuilt ? editGroup() : newRule()) },
    icon("plus"),
    tr(isBuilt ? "group-new" : "rule-new"),
  );
  return [
    bar(tr("rules"), newBtn),
    tabs(tr("rules"), [
      ["rules", tr("rules-own"), !isBuilt],
      ["rules/built", tr("rules-built"), isBuilt],
    ]),
    scroll(isBuilt ? builtView() : ownView()),
  ];
}
function builtView() {
  const reset = () =>
    confirm(tr("rules-reset-ask")) && run("builtin/reset", { Name: "" }, () => tr("rules-reset-done"));
  return [
    el(
      "div",
      { class: "cap with" },
      tr("rules-built-note"),
      groupRules().some((rule) => !rule.default && !isOwn(rule.name)) &&
        el("button", { type: "button", onclick: reset }, tr("rules-reset")),
    ),
    groupUnits(),
  ];
}
function ownView() {
  const all = myRules();
  if (!all.length) return empty("rules", tr("rules-none"), tr("blank-rules-about"));
  const kinds = Object.groupBy(all, (row) => row.kind);
  if (!kinds[ruleKind]) ruleKind = "";
  const rows = ruleKind ? kinds[ruleKind] : all;
  return [
    Object.keys(kinds).length > 1 && el("div", { class: "filters" }, kindChoice(kinds, all.length)),
    dataTable("rules", { label: tr("rules-own"), rows, cols: columns() }),
  ];
}
function kindChoice(kinds, total) {
  const line = (name, number) => [name, " ", el("span", { class: "dim num" }, num(number))];
  const options = KINDS.filter((kind) => kinds[kind]).map((kind) => [
    kind,
    line(tr("rules-" + kind), kinds[kind].length),
  ]);
  return choice(tr("col-action"), ruleKind, [["", line(tr("all"), total)], ...options], (value) => {
    ruleKind = value;
    page.renderList();
    document.querySelector(`#list .filters [data-value="${value}"]`)?.focus();
  });
}
// Only rules that move mail have a last use.
function usedCell({ used }) {
  if (!used) return used === 0 && el("span", { class: "dim" }, tr("used-never"));
  const date = dateOf(used.at).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" });
  return el("span", { class: "when num", title: tr("used-tip", { n: used.count, date }) }, when(used.at));
}
const textCell = (row) =>
  el(
    "div",
    { class: "cut dim" + (row.pat ? " pat" : "") },
    row.pat ? pattern(row.text, holesOf(row.who, row.text)) : row.text,
  );
const columns = () => [
  { at: "lead", w: "18px", cell: (row) => icon(row.icon) },
  {
    at: "main",
    key: "sender",
    text: tr("col-for"),
    up: true,
    by: (row) => row.who,
    cell: (row) => el("div", { class: "cut" }, row.who),
  },
  {
    at: "sub",
    w: "minmax(0, 1.2fr)",
    key: "pattern",
    text: tr("col-rule"),
    up: true,
    by: (row) => row.text,
    cell: textCell,
  },
  {
    at: "side",
    w: "150px",
    key: "action",
    text: tr("col-action"),
    up: true,
    by: (row) => row.does,
    cell: (row) => chip(row.does, COLORS[row.kind] ?? "grey"),
  },
  {
    w: "84px",
    right: true,
    key: "used",
    text: tr("col-used"),
    by: (row) => row.used?.at ?? (row.used === 0 ? 0 : -1),
    cell: usedCell,
  },
  {
    w: "110px",
    key: "account",
    text: tr("account"),
    up: true,
    by: (row) => row.scope,
    cell: (row) => el("span", { class: "dim cut" }, row.scope),
  },
  {
    at: "acts",
    w: "108px",
    cell: (row) =>
      el(
        "div",
        { class: "acts" },
        row.edit && iconBtn("edit", tr("edit"), row.edit),
        row.wide && iconBtn("all", tr("rule-all"), row.wide),
        iconBtn("remove", tr("remove"), row.off),
      ),
  },
];
