import { daysOf, when } from "../base/format.js";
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

const KINDS = ["archive", "later", "spam", "delete", "group", "keep", "sender", "left", "folder"];
let ruleKind = "";
// All that the user decided, in one list: what it is, what it does, and how to remove it.
function myRules() {
  // These words belong to a built-in rule, so they open there.
  const words = (b) => () => {
    app.builtinEdit = b.name;
    location.hash = encodeURIComponent("rules/built");
  };
  const all = tr("all");
  const own = (id) => (id ? accName(id) : all);
  const gone = () => tr("removed");
  const off = (id) => waiting().some((q) => q.rule === id);
  const forget = (id, what) => ({ id, off: () => enqueue({ do: "forget", forget: what }, { rule: id, done: gone }) });
  const word = (b, e, Except) => forget(`w${b.name} ${Except} ${e}`, { Word: { Name: b.name, Word: e, Except } });
  return [
    ...app.state.rules.map((r) => {
      const days = daysOf(r.action);
      const group = r.action.startsWith("group:") && r.action.slice(6);
      const kind = days ? "later" : group ? "group" : r.action;
      return {
        kind,
        used: ["keep", "group"].includes(kind) ? null : (app.state.used["r" + r.id] ?? 0),
        account: r.account,
        icon: { spam: "spam", archive: "always", later: "clock", group: "tag", keep: "keep" }[kind],
        who: r.sender,
        text: r.pattern,
        pat: true,
        does: days
          ? tr("after-days", { n: days })
          : group
            ? kindName(group)
            : tr({ archive: "archive-always", spam: "spam-always" }[r.action] ?? "keep-always"),
        scope: own(r.account),
        edit: () =>
          newRule({
            edit: true,
            does: "rule",
            id: r.id,
            account: r.account,
            sender: r.sender,
            text: r.pattern,
            act: days ? "archive" : group ? "group" : r.action,
            days,
            group: group || "Bank",
          }),
        wide:
          r.account > 0 && app.state.accounts.length > 1 && (() => run("rule/all", { ID: r.id }, () => tr("saved"))),
        ...forget("r" + r.id, { rule: r.id }),
      };
    }),
    ...app.state.sweeps.map((w) => ({
      kind: "delete",
      used: app.state.used["s" + w.id] ?? 0,
      account: w.account,
      icon: "remove",
      who: w.field === "any" ? tr("sweep-any") : w.value,
      text: w.pattern === "**" ? tr("sweep-all") : w.pattern,
      pat: w.pattern !== "**",
      does: tr("sweep"),
      scope: own(w.account),
      edit: () =>
        newRule({
          edit: true,
          does: "delete",
          id: w.id,
          account: w.account,
          field: w.field,
          value: w.value,
          text: w.pattern,
        }),
      ...forget("s" + w.id, { sweep: w.id }),
    })),
    ...app.state.builtins.flatMap((b) => [
      ...b.also.map((e) => ({
        kind: "group",
        icon: "tag",
        who: e,
        text: tr("rule-word"),
        does: kindName(b.name),
        scope: all,
        edit: words(b),
        ...word(b, e, false),
      })),
      ...b.except.map((e) => ({
        kind: "group",
        icon: "tag",
        who: e,
        text: tr("rule-word"),
        does: tr("rule-not", { name: kindName(b.name) }),
        scope: all,
        edit: words(b),
        ...word(b, e, true),
      })),
    ]),
    ...app.state.marks
      .filter(
        (m, i, list) => list.findIndex((x) => x.kind === m.kind && x.sender === m.sender && x.mark === m.mark) === i,
      )
      .map((m) => ({
        kind: "sender",
        icon: m.mark === "checked" ? "ok" : "bot",
        who: m.sender,
        text: "",
        does: tr(m.mark === "checked" ? "sender-ok" : "not-person"),
        scope: tr(m.kind === "work" ? "work" : "private"),
        ...forget(`m${m.kind} ${m.sender} ${m.mark}`, { mark: m }),
      })),
    ...app.state.left.map((l) => ({
      kind: "left",
      icon: "leave",
      who: l.sender,
      text: when(l.at),
      does: tr("rule-left"),
      scope: tr(l.kind === "work" ? "work" : "private"),
      ...forget(`l${l.kind} ${l.sender}`, { Left: { Kind: l.kind, Sender: l.sender } }),
    })),
    ...app.state.accounts.flatMap((a) =>
      (a.rulesOff || "")
        .split("\n")
        .filter(Boolean)
        .map((name) => ({
          kind: "folder",
          account: a.id,
          icon: "folder",
          who: name,
          text: "",
          does: tr("rule-folder"),
          scope: a.name,
          off: async () => {
            try {
              const f = await api(`account/${a.id}/folders`);
              await run("account/folders", { ...f, rulesOff: f.rulesOff.filter((x) => x !== name) }, gone);
              page.scan(true);
            } catch (e) {
              toast(srv(e.message), { bad: true });
            }
          },
        })),
    ),
  ].filter((r) => !off(r.id) && (!app.account || !r.account || r.account === app.account));
}
export function rules(arg) {
  const built = arg === "built";
  const rs = built ? [] : myRules();
  const n = Object.groupBy(rs, (r) => r.kind);
  if (!n[ruleKind]) ruleKind = "";
  const rows = ruleKind ? n[ruleKind] : rs;
  const line = (x) => [x[0], " ", el("span", { class: "dim num" }, num(x[1]))];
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
          groupRules().some((b) => !b.default && !isOwn(b.name)) &&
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
      !rs.length
        ? empty("rules", tr("rules-none"), tr("blank-rules-about"))
        : [
            Object.keys(n).length > 1 &&
              el(
                "div",
                { class: "filters" },
                choice(
                  tr("col-action"),
                  ruleKind,
                  [
                    ["", line([tr("all"), rs.length])],
                    ...KINDS.filter((k) => n[k]).map((k) => [k, line([tr("rules-" + k), n[k].length])]),
                  ],
                  (v) => {
                    ruleKind = v;
                    page.renderList();
                    document.querySelector(`#list .filters [data-value="${v}"]`)?.focus();
                  },
                ),
              ),
            dataTable("rules", {
              label: tr("rules-own"),
              rows,
              cols: [
                { at: "lead", w: "18px", cell: (r) => icon(r.icon) },
                {
                  at: "main",
                  key: "sender",
                  text: tr("col-for"),
                  up: true,
                  by: (r) => r.who,
                  cell: (r) => el("div", { class: "cut" }, r.who),
                },
                {
                  at: "sub",
                  w: "minmax(0, 1.2fr)",
                  key: "pattern",
                  text: tr("col-rule"),
                  up: true,
                  by: (r) => r.text,
                  cell: (r) =>
                    el(
                      "div",
                      { class: "cut dim" + (r.pat ? " pat" : "") },
                      r.pat ? pattern(r.text, holesOf(r.who, r.text)) : r.text,
                    ),
                },
                {
                  at: "side",
                  w: "150px",
                  key: "action",
                  text: tr("col-action"),
                  up: true,
                  by: (r) => r.does,
                  cell: (r) =>
                    chip(
                      r.does,
                      {
                        spam: "red",
                        delete: "red",
                        group: "green",
                        keep: "green",
                        later: "amber",
                        archive: "blue",
                        move: "blue",
                      }[r.kind] ?? "grey",
                    ),
                },
                // Only rules that move mail have a last use.
                {
                  w: "84px",
                  right: true,
                  key: "used",
                  text: tr("col-used"),
                  by: (r) => r.used?.at ?? (r.used === 0 ? 0 : -1),
                  cell: (r) =>
                    r.used
                      ? el(
                          "span",
                          {
                            class: "when num",
                            title: tr("used-tip", {
                              n: r.used.count,
                              date: new Date(r.used.at * 1000).toLocaleString(locale(), {
                                dateStyle: "medium",
                                timeStyle: "short",
                              }),
                            }),
                          },
                          when(r.used.at),
                        )
                      : r.used === 0 && el("span", { class: "dim" }, tr("used-never")),
                },
                {
                  w: "110px",
                  key: "account",
                  text: tr("account"),
                  up: true,
                  by: (r) => r.scope,
                  cell: (r) => el("span", { class: "dim cut" }, r.scope),
                },
                {
                  at: "acts",
                  w: "108px",
                  cell: (r) =>
                    el(
                      "div",
                      { class: "acts" },
                      r.edit && iconBtn("edit", tr("edit"), r.edit),
                      r.wide && iconBtn("all", tr("rule-all"), r.wide),
                      iconBtn("remove", tr("remove"), r.off),
                    ),
                },
              ],
            }),
          ],
    ),
  ];
}
