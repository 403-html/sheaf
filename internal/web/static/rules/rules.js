import { dateOf, daysOf, when } from "../base/format.js";
import { locale, num, srv, tr } from "../base/l10n.js";
import { chip, choice, el, empty, icon, iconBtn, pattern, tabs, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { holesOf } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { accName, groupRules, isOwn, kindName } from "../core/groups.js";
import { enqueue, waiting } from "../core/queue.js";
import { run } from "../core/run.js";
import { dataTable } from "../core/sorting.js";
import { app, page } from "../core/state.js";
import { editGroup } from "./groupedit.js";
import { newRule } from "./newrule.js";
import { groupUnits } from "./order.js";

const TO_GROUP = "group:"; // the start of an action that moves to a group

const KINDS = ["archive", "later", "spam", "delete", "group", "keep", "sender", "left", "folder"];
let ruleKind = "";
// All that the user decided, in one list: what it is, what it does, and how to remove it.
function myRules() {
  // These words belong to a built-in rule, so they open there.
  const words = (rule) => () => {
    app.builtinEdit = rule.name;
    location.hash = encodeURIComponent("rules/built");
  };
  const all = tr("all");
  const own = (id) => (id ? accName(id) : all);
  const gone = () => tr("removed");
  const off = (id) => waiting().some((step) => step.rule === id);
  const forget = (id, what) => ({ id, off: () => enqueue({ do: "forget", forget: what }, { rule: id, done: gone }) });
  const word = (rule, entry, Except) =>
    forget(`w${rule.name} ${Except} ${entry}`, { Word: { Name: rule.name, Word: entry, Except } });
  return [
    ...app.state.rules.map((row) => {
      const days = daysOf(row.action);
      const group = row.action.startsWith(TO_GROUP) && row.action.slice(TO_GROUP.length);
      const kind = (days && "later") || (group && "group") || row.action;
      const does = {
        later: () => tr("after-days", { n: days }),
        group: () => kindName(group),
        archive: () => tr("archive-always"),
        spam: () => tr("spam-always"),
      };
      return {
        kind,
        used: ["keep", "group"].includes(kind) ? null : (app.state.used["r" + row.id] ?? 0),
        account: row.account,
        icon: { spam: "spam", archive: "always", later: "clock", group: "tag", keep: "keep" }[kind],
        who: row.sender,
        text: row.pattern,
        pat: true,
        does: does[kind]?.() ?? tr("keep-always"),
        scope: own(row.account),
        edit: () =>
          newRule({
            edit: true,
            does: "rule",
            id: row.id,
            account: row.account,
            sender: row.sender,
            text: row.pattern,
            act: kind === "later" ? "archive" : kind,
            days,
            group: group || "Bank",
          }),
        wide:
          row.account > 0 &&
          app.state.accounts.length > 1 &&
          (() => run("rule/all", { ID: row.id }, () => tr("saved"))),
        ...forget("r" + row.id, { rule: row.id }),
      };
    }),
    ...app.state.sweeps.map((row) => ({
      kind: "delete",
      used: app.state.used["s" + row.id] ?? 0,
      account: row.account,
      icon: "remove",
      who: row.field === "any" ? tr("sweep-any") : row.value,
      text: row.pattern === "**" ? tr("sweep-all") : row.pattern,
      pat: row.pattern !== "**",
      does: tr("sweep"),
      scope: own(row.account),
      edit: () =>
        newRule({
          edit: true,
          does: "delete",
          id: row.id,
          account: row.account,
          field: row.field,
          value: row.value,
          text: row.pattern,
        }),
      ...forget("s" + row.id, { sweep: row.id }),
    })),
    ...app.state.builtins.flatMap((rule) => [
      ...rule.also.map((entry) => ({
        kind: "group",
        icon: "tag",
        who: entry,
        text: tr("rule-word"),
        does: kindName(rule.name),
        scope: all,
        edit: words(rule),
        ...word(rule, entry, false),
      })),
      ...rule.except.map((entry) => ({
        kind: "group",
        icon: "tag",
        who: entry,
        text: tr("rule-word"),
        does: tr("rule-not", { name: kindName(rule.name) }),
        scope: all,
        edit: words(rule),
        ...word(rule, entry, true),
      })),
    ]),
    ...app.state.marks
      .filter(
        (rule, i, list) =>
          list.findIndex(
            (other) => other.kind === rule.kind && other.sender === rule.sender && other.mark === rule.mark,
          ) === i,
      )
      .map((rule) => ({
        kind: "sender",
        icon: rule.mark === "checked" ? "ok" : "bot",
        who: rule.sender,
        text: "",
        does: tr(rule.mark === "checked" ? "sender-ok" : "not-person"),
        scope: tr(rule.kind === "work" ? "work" : "private"),
        ...forget(`m${rule.kind} ${rule.sender} ${rule.mark}`, { mark: rule }),
      })),
    ...app.state.left.map((entry) => ({
      kind: "left",
      icon: "leave",
      who: entry.sender,
      text: when(entry.at),
      does: tr("rule-left"),
      scope: tr(entry.kind === "work" ? "work" : "private"),
      ...forget(`l${entry.kind} ${entry.sender}`, { Left: { Kind: entry.kind, Sender: entry.sender } }),
    })),
    ...app.state.accounts.flatMap((account) =>
      (account.rulesOff || "")
        .split("\n")
        .filter(Boolean)
        .map((name) => ({
          kind: "folder",
          account: account.id,
          icon: "folder",
          who: name,
          text: "",
          does: tr("rule-folder"),
          scope: account.name,
          off: async () => {
            try {
              const folders = await api(`account/${account.id}/folders`);
              await run(
                "account/folders",
                { ...folders, rulesOff: folders.rulesOff.filter((folder) => folder !== name) },
                gone,
              );
              page.scan(true);
            } catch (error) {
              toast(srv(error.message), { bad: true });
            }
          },
        })),
    ),
  ].filter((row) => !off(row.id) && (!app.account || !row.account || row.account === app.account));
}
export function rules(arg) {
  const built = arg === "built";
  const results = built ? [] : myRules();
  const numbers = Object.groupBy(results, (row) => row.kind);
  if (!numbers[ruleKind]) ruleKind = "";
  const rows = ruleKind ? numbers[ruleKind] : results;
  const line = (pair) => [pair[0], " ", el("span", { class: "dim num" }, num(pair[1]))];
  const head = [
    bar(
      tr("rules"),
      el(
        "button",
        { type: "button", class: "btn", onclick: () => (built ? editGroup() : newRule()) },
        icon("plus"),
        tr(built ? "group-new" : "rule-new"),
      ),
    ),
    tabs(tr("rules"), [
      ["rules", tr("rules-own"), !built],
      ["rules/built", tr("rules-built"), built],
    ]),
  ];
  if (built)
    return [
      ...head,
      scroll([
        el(
          "div",
          { class: "cap with" },
          tr("rules-built-note"),
          groupRules().some((rule) => !rule.default && !isOwn(rule.name)) &&
            el(
              "button",
              {
                type: "button",
                onclick: () =>
                  confirm(tr("rules-reset-ask")) && run("builtin/reset", { Name: "" }, () => tr("rules-reset-done")),
              },
              tr("rules-reset"),
            ),
        ),
        groupUnits(),
      ]),
    ];
  return [
    ...head,
    scroll(
      !results.length
        ? empty("rules", tr("rules-none"), tr("blank-rules-about"))
        : [
            Object.keys(numbers).length > 1 &&
              el(
                "div",
                { class: "filters" },
                choice(
                  tr("col-action"),
                  ruleKind,
                  [
                    ["", line([tr("all"), results.length])],
                    ...KINDS.filter((key) => numbers[key]).map((key) => [
                      key,
                      line([tr("rules-" + key), numbers[key].length]),
                    ]),
                  ],
                  (value) => {
                    ruleKind = value;
                    page.renderList();
                    document.querySelector(`#list .filters [data-value="${value}"]`)?.focus();
                  },
                ),
              ),
            dataTable("rules", {
              label: tr("rules-own"),
              rows,
              cols: [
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
                  cell: (row) =>
                    el(
                      "div",
                      { class: "cut dim" + (row.pat ? " pat" : "") },
                      row.pat ? pattern(row.text, holesOf(row.who, row.text)) : row.text,
                    ),
                },
                {
                  at: "side",
                  w: "150px",
                  key: "action",
                  text: tr("col-action"),
                  up: true,
                  by: (row) => row.does,
                  cell: (row) =>
                    chip(
                      row.does,
                      {
                        spam: "red",
                        delete: "red",
                        group: "green",
                        keep: "green",
                        later: "amber",
                        archive: "blue",
                        move: "blue",
                      }[row.kind] ?? "grey",
                    ),
                },
                // Only rules that move mail have a last use.
                {
                  w: "84px",
                  right: true,
                  key: "used",
                  text: tr("col-used"),
                  by: (row) => row.used?.at ?? (row.used === 0 ? 0 : -1),
                  cell: (row) =>
                    row.used
                      ? el(
                          "span",
                          {
                            class: "when num",
                            title: tr("used-tip", {
                              n: row.used.count,
                              date: dateOf(row.used.at).toLocaleString(locale(), {
                                dateStyle: "medium",
                                timeStyle: "short",
                              }),
                            }),
                          },
                          when(row.used.at),
                        )
                      : row.used === 0 && el("span", { class: "dim" }, tr("used-never")),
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
              ],
            }),
          ],
    ),
  ];
}
