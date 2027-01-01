import { count1, when } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { avatar, chip, el, iconBtn, menu, parts, pattern, skeleton, tick, toggle, twoLines } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { ask } from "../core/ask.js";
import { allAway, decision, rowTools, settle, spamRule } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { arrived, arrow, newIn } from "../core/fresh.js";
import {
  ALL,
  accsOf,
  groupName,
  guarded,
  here,
  inGroup,
  kindName,
  lockOf,
  ofKind,
  ourSpam,
  ownAddr,
  placeName,
  targetsOf,
} from "../core/groups.js";
import { firstScan } from "../core/load.js";
import { look, pref } from "../core/look.js";
import { TOOL, grouping, widthOf } from "../core/move.js";
import { enqueueAll, wait } from "../core/queue.js";
import { readBtn } from "../core/read.js";
import { glow, parse, shown } from "../core/route.js";
import { deleted, spammed } from "../core/run.js";
import { dataTable } from "../core/sorting.js";
import { app, chosen, count, page, sum } from "../core/state.js";
import { why } from "../core/why.js";
import { nothing } from "./blank.js";

const oursSwitch = () =>
  el(
    "label",
    { class: "with ours" },
    el("span", { class: "dim" }, tr("spam-ours", { n: ourSpam() })),
    toggle(
      look().ours,
      tr("spam-ours", { n: ourSpam() }),
      (on) => {
        chosen.clear();
        pref("look", JSON.stringify({ ...look(), ours: on }));
        page.render();
        document.querySelector('#list [data-word="ours"]')?.focus();
      },
      { "data-word": "ours", title: tr("spam-ours-about") },
    ),
  );
export function groupList(g) {
  const { sub } = parse();
  const rows = sub ? ofKind(sub) : app.state.rows.filter((r) => inGroup(g)(r) && sum(r.counts));
  return [
    picked(rows) ??
      bar(
        sub ? kindName(sub) : groupName(g),
        g !== GROUP.SPAM && !sub && count(rows, "unread") > 0 && readBtn({ Group: g }),
        g === GROUP.SUSPICIOUS &&
          rows.length > 0 && [
            wait(iconBtn("spam", tr("all-to-spam"), () => allAway("spam", "all-to-spam-ask", spammed))),
            iconBtn("remove", tr("all-to-trash"), () => allAway("delete", "all-to-trash-ask", deleted)),
          ],
        g === GROUP.SPAM && (ourSpam() > 0 || look().ours) && oursSwitch(),
        el("span", { class: "dim num" }, num(count(rows, "counts")), " "),
      ),
    scroll(groupTable(g, rows)),
  ];
}
// The bar over a group list while rows are selected.
export function picked(rows) {
  const now = rows.filter((r) => chosen.has(r.key) && !r.moving);
  const keys = new Set(now.map((r) => r.key));
  for (const k of chosen) if (!keys.has(k)) chosen.delete(k);
  return now.length
    ? el(
        "div",
        { class: "bar" },
        el("h1", { class: "num cut" }, tr("selected", { n: now.length })),
        el("span", { class: "grow" }),
        parts(...bulk(now)),
      )
    : null;
}
// The actions for several rows. An action shows only if it fits the rows.
export function bulk(rows) {
  const all = (...g) => rows.every((r) => g.includes(r.group));
  const send = (list) => {
    chosen.clear();
    enqueueAll(list);
  };
  const one = (r, action) => {
    const ids = accsOf(r);
    return decision(r, action, ids.length < 2 ? ids[0] : 0);
  };
  const each = (action) => () => send(rows.map((r) => one(r, action)));
  const off = new Set(app.state.builtins.filter((b) => b.off).map((b) => b.name));
  const can = (t) =>
    rows.filter((r) => r.group < GROUP.SPAM && r.sender.includes("@") && !(t === "Suspicious" && r.pattern));
  const targets = targetsOf().filter(
    (t) =>
      !off.has(t) &&
      !(t === "Patterns" && all(GROUP.PATTERNS)) &&
      !(t === "People" && all(GROUP.PEOPLE)) &&
      !(t === "Suspicious" && all(GROUP.SUSPICIOUS)) &&
      can(t).length,
  );
  const spam = rows.filter(
    (r) =>
      [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(r.group) ||
      ([GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE].includes(r.group) && r.sender.includes("@") && !ownAddr(r.sender)),
  );
  const whole = spam.filter((r) => r.group > GROUP.PATTERNS);
  const toSpam = async () => {
    if (
      whole.length &&
      look().ask &&
      !(await ask(
        tr("ban"),
        el(
          "div",
          {},
          tr("ban-many", { n: new Set(whole.map((r) => r.sender)).size }),
          el("div", { class: "dim" }, tr("ban-note")),
        ),
        tr("spam-always"),
        () => true,
      ))
    )
      return;
    send(
      spam.map((r) =>
        r.group === GROUP.SUSPICIOUS
          ? one(r, "spam")
          : spamRule(r.sender, r.group === GROUP.PATTERNS ? r.pattern : ALL, sum(r.counts), r),
      ),
    );
  };
  return [
    [
      targets.length > 0 &&
        iconBtn("tag", tr("change-group"), (e) =>
          menu(
            e.currentTarget ?? e.target.closest("button"),
            targets.map((t) => [
              kindName(t),
              guarded().includes(t) ? tr("group-protected") : "",
              () => send(can(t).map((r) => grouping(t, r.sender, r.pattern, r))),
            ]),
          ),
        ),
      all(GROUP.SUSPICIOUS) && iconBtn("ok", tr("sender-ok"), () => send(rows.map((r) => settle(r, "checked")))),
    ],
    [
      spam.length > 0 &&
        iconBtn("spam", tr(all(GROUP.SUSPICIOUS) ? "spam-once" : whole.length ? "ban" : "spam-always"), toSpam),
      all(GROUP.PATTERNS) && iconBtn("always", tr("archive-always"), each("always")),
      all(GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE) &&
        iconBtn("archive", tr("archive-once"), each("once")),
      all(GROUP.SPAM) && iconBtn("toinbox", tr("not-spam"), each("inbox")),
      all(GROUP.SUSPICIOUS, GROUP.SPAM) && iconBtn("remove", tr("delete"), each("trash")),
    ],
  ];
}
// Group 0 is a search, with rows of all groups.
export function groupTable(g, rows) {
  const to = (r) => {
    location.hash = encodeURIComponent("key/" + r.key);
  };
  const fresh = (r) => g === GROUP.PEOPLE && sum(r.unread);
  const latest = g === GROUP.PROTECTED || g === GROUP.PEOPLE;
  const what = (r) =>
    r.pattern
      ? [r.group === GROUP.PROTECTED && [why(r), ": "], pattern(r.pattern, r.holes)]
      : why(r) || here(r).examples[0] || "";
  const free = rows.filter((r) => !r.moving);
  const full = free.length > 0 && chosen.size === free.length;
  const every = tick(full, tr("select-all"), () => {
    const some = chosen.size > 0;
    chosen.clear();
    if (!some) free.forEach((r) => chosen.add(r.key));
    page.renderList();
  });
  every.indeterminate = chosen.size > 0 && !full;
  const wide = Math.max(TOOL, ...rows.slice(0, 50).map((r) => widthOf(rowTools(r))));
  return rows.length
    ? dataTable({ [GROUP.PROTECTED]: "protected", [GROUP.PEOPLE]: "people", [GROUP.SPAM]: "spam" }[g] ?? "group", {
        label: g ? groupName(g) : tr("groups"),
        long: true,
        rows,
        above: g && arrived.size ? (r) => newIn(r) > 0 : null,
        pin: true,
        cls: (r) =>
          "group" +
          (chosen.has(r.key) ? " sel" : "") +
          (fresh(r) ? " fresh" : "") +
          (app.backAt?.key === r.key ? " was-open" : ""),
        onrow: to,
        onmenu: page.rowMenu,
        cols: [
          {
            at: "lead",
            w: "18px",
            text: every,
            cell: (r) => {
              const t = tick(chosen.has(r.key), tr("select"), (e) => {
                e.target.checked ? chosen.add(r.key) : chosen.delete(r.key);
                page.renderList();
              });
              t.disabled = !!r.moving;
              return t;
            },
          },
          { at: "lead", w: "34px", cell: (r) => avatar(r.name, r.sender) },
          {
            at: "main",
            key: "sender",
            text: tr("col-sender"),
            up: true,
            by: (r) => r.name || r.sender,
            cell: (r) =>
              el(
                "div",
                { class: "with-new" },
                el(
                  "button",
                  {
                    type: "button",
                    class: "cut",
                    onclick: (e) => {
                      e.stopPropagation();
                      to(r);
                    },
                  },
                  twoLines(
                    g ? r.name || shown(r) || tr("no-sender") : glow(r.name || shown(r)) || tr("no-sender"),
                    r.name && (g ? shown(r) : glow(shown(r))),
                  ),
                ),
                arrow(newIn(r)),
              ),
          },
          {
            at: "sub",
            w: "minmax(0, 1.9fr)",
            key: "what",
            text: tr(
              { 0: "col-pattern", 2: "col-last", 3: "col-pattern", 4: "col-example", 6: "col-last" }[g] ?? "col-reason",
            ),
            up: true,
            by: (r) => (latest ? here(r).last : r.pattern || why(r) || here(r).examples[0] || ""),
            cell: (r) =>
              here(r).folder && g !== GROUP.SPAM
                ? el(
                    "div",
                    { class: "folder" },
                    el(
                      "div",
                      { class: "cut dim pat", title: g === GROUP.PROTECTED ? why(r) : null },
                      latest ? here(r).last || tr("no-subject") : what(r),
                    ),
                    el(
                      "span",
                      { title: tr("all-in-folder", { name: here(r).folder }) },
                      chip(here(r).folder.split(/[/.]/).pop(), "grey"),
                    ),
                  )
                : el(
                    "div",
                    { class: "cut dim pat", title: g === GROUP.PROTECTED ? why(r) : null },
                    latest ? here(r).last || tr("no-subject") : what(r),
                  ),
          },
          !g && {
            w: "104px",
            key: "in",
            text: tr("group"),
            up: true,
            by: placeName,
            cell: (r) => chip(placeName(r), r.group === GROUP.SUSPICIOUS ? "red" : "grey"),
          },
          g === GROUP.PEOPLE && {
            w: "84px",
            right: true,
            key: "unread",
            text: tr("unread"),
            by: (r) => sum(r.unread),
            cell: (r) => fresh(r) > 0 && el("span", { class: "num fresh-n" }, num(fresh(r))),
          },
          g === GROUP.PATTERNS &&
            rows.some((r) => here(r).locked) && { w: "34px", key: "locked", text: "", cell: lockOf },
          g === GROUP.SPAM && {
            w: "92px",
            key: "good",
            text: tr("col-check"),
            by: (r) => Number(r.good),
            cell: (r) => (r.good ? chip(tr("maybe-good"), "green") : r.ours && chip(tr("spam-our"), "grey")),
          },
          {
            w: "60px",
            right: true,
            key: "latest",
            text: tr("col-latest"),
            by: (r) => here(r).latest,
            cell: (r) => el("span", { class: "when num" }, when(here(r).latest)),
          },
          {
            at: "side",
            w: "60px",
            right: true,
            key: "count",
            text: tr("col-mails"),
            by: (r) => sum(r.counts),
            cell: (r) => count1(sum(r.counts)),
          },
          { at: "acts", w: wide + "px", cell: (r) => el("div", { class: "acts" }, rowTools(r)) },
        ].filter(Boolean),
      })
    : firstScan()
      ? skeleton()
      : nothing();
}
