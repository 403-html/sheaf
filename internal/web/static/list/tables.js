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

export const MEASURED = 50; // the first rows tell how wide the buttons are

const oursSwitch = () =>
  el(
    "label",
    { class: "with ours" },
    el("span", { class: "dim" }, tr("spam-ours", { n: ourSpam() })),
    toggle(
      look().ours,
      tr("spam-ours", { n: ourSpam() }),
      (isOn) => {
        chosen.clear();
        pref("look", JSON.stringify({ ...look(), ours: isOn }));
        page.render();
        document.querySelector('#list [data-word="ours"]')?.focus();
      },
      { "data-word": "ours", title: tr("spam-ours-about") },
    ),
  );
export function groupList(group) {
  const { sub } = parse();
  const rows = sub ? ofKind(sub) : app.state.rows.filter((row) => inGroup(group)(row) && sum(row.counts));
  return [
    picked(rows) ??
      bar(
        sub ? kindName(sub) : groupName(group),
        group !== GROUP.SPAM && !sub && count(rows, "unread") > 0 && readBtn({ Group: group }),
        group === GROUP.SUSPICIOUS &&
          rows.length > 0 && [
            wait(iconBtn("spam", tr("all-to-spam"), () => allAway("spam", "all-to-spam-ask", spammed))),
            iconBtn("remove", tr("all-to-trash"), () => allAway("delete", "all-to-trash-ask", deleted)),
          ],
        group === GROUP.SPAM && (ourSpam() > 0 || look().ours) && oursSwitch(),
        el("span", { class: "dim num" }, num(count(rows, "counts")), " "),
      ),
    scroll(groupTable(group, rows)),
  ];
}
// The bar over a group list while rows are selected.
export function picked(rows) {
  const now = rows.filter((row) => chosen.has(row.key) && !row.moving);
  const keys = new Set(now.map((row) => row.key));
  for (const key of chosen) if (!keys.has(key)) chosen.delete(key);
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
  const all = (...group) => rows.every((row) => group.includes(row.group));
  const send = (list) => {
    chosen.clear();
    enqueueAll(list);
  };
  const one = (row, action) => {
    const ids = accsOf(row);
    return decision(row, action, ids.length < 2 ? ids[0] : 0);
  };
  const each = (action) => () => send(rows.map((row) => one(row, action)));
  const off = new Set(app.state.builtins.filter((rule) => rule.off).map((rule) => rule.name));
  const can = (target) =>
    rows.filter(
      (row) => row.group < GROUP.SPAM && row.sender.includes("@") && !(target === "Suspicious" && row.pattern),
    );
  const targets = targetsOf().filter(
    (target) =>
      !off.has(target) &&
      !(target === "Patterns" && all(GROUP.PATTERNS)) &&
      !(target === "People" && all(GROUP.PEOPLE)) &&
      !(target === "Suspicious" && all(GROUP.SUSPICIOUS)) &&
      can(target).length,
  );
  const spam = rows.filter(
    (row) =>
      [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(row.group) ||
      ([GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE].includes(row.group) &&
        row.sender.includes("@") &&
        !ownAddr(row.sender)),
  );
  const whole = spam.filter((row) => row.group > GROUP.PATTERNS);
  const toSpam = async () => {
    if (
      whole.length &&
      look().ask &&
      !(await ask(
        tr("ban"),
        el(
          "div",
          {},
          tr("ban-many", { n: new Set(whole.map((row) => row.sender)).size }),
          el("div", { class: "dim" }, tr("ban-note")),
        ),
        tr("spam-always"),
        () => true,
      ))
    )
      return;
    send(
      spam.map((row) =>
        row.group === GROUP.SUSPICIOUS
          ? one(row, "spam")
          : spamRule(row.sender, row.group === GROUP.PATTERNS ? row.pattern : ALL, sum(row.counts), row),
      ),
    );
  };
  return [
    [
      targets.length > 0 &&
        iconBtn("tag", tr("change-group"), (event) =>
          menu(
            event.currentTarget ?? event.target.closest("button"),
            targets.map((target) => [
              kindName(target),
              guarded().includes(target) ? tr("group-protected") : "",
              () => send(can(target).map((row) => grouping(target, row.sender, row.pattern, row))),
            ]),
          ),
        ),
      all(GROUP.SUSPICIOUS) && iconBtn("ok", tr("sender-ok"), () => send(rows.map((row) => settle(row, "checked")))),
    ],
    [
      spam.length > 0 &&
        iconBtn("spam", tr((all(GROUP.SUSPICIOUS) && "spam-once") || (whole.length ? "ban" : "spam-always")), toSpam),
      all(GROUP.PATTERNS) && iconBtn("always", tr("archive-always"), each("always")),
      all(GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE) &&
        iconBtn("archive", tr("archive-once"), each("once")),
      all(GROUP.SPAM) && iconBtn("toinbox", tr("not-spam"), each("inbox")),
      all(GROUP.SUSPICIOUS, GROUP.SPAM) && iconBtn("remove", tr("delete"), each("trash")),
    ],
  ];
}
// Group 0 is a search, with rows of all groups.
export function groupTable(group, rows) {
  const to = (row) => {
    location.hash = encodeURIComponent("key/" + row.key);
  };
  const fresh = (row) => group === GROUP.PEOPLE && sum(row.unread);
  const latest = group === GROUP.PROTECTED || group === GROUP.PEOPLE;
  const what = (row) =>
    row.pattern
      ? [row.group === GROUP.PROTECTED && [why(row), ": "], pattern(row.pattern, row.holes)]
      : why(row) || here(row).examples[0] || "";
  const free = rows.filter((row) => !row.moving);
  const full = free.length > 0 && chosen.size === free.length;
  const every = tick(full, tr("select-all"), () => {
    const some = chosen.size > 0;
    chosen.clear();
    if (!some) free.forEach((row) => chosen.add(row.key));
    page.renderList();
  });
  every.indeterminate = chosen.size > 0 && !full;
  const wide = Math.max(TOOL, ...rows.slice(0, MEASURED).map((row) => widthOf(rowTools(row))));
  return rows.length
    ? dataTable({ [GROUP.PROTECTED]: "protected", [GROUP.PEOPLE]: "people", [GROUP.SPAM]: "spam" }[group] ?? "group", {
        label: group ? groupName(group) : tr("groups"),
        long: true,
        rows,
        above: group && arrived.size ? (row) => newIn(row) > 0 : null,
        pin: true,
        cls: (row) =>
          "group" +
          (chosen.has(row.key) ? " sel" : "") +
          (fresh(row) ? " fresh" : "") +
          (app.backAt?.key === row.key ? " was-open" : ""),
        onrow: to,
        onmenu: page.rowMenu,
        cols: [
          {
            at: "lead",
            w: "18px",
            text: every,
            cell: (row) => {
              const box = tick(chosen.has(row.key), tr("select"), (event) => {
                if (event.target.checked) chosen.add(row.key);
                else chosen.delete(row.key);
                page.renderList();
              });
              box.disabled = !!row.moving;
              return box;
            },
          },
          { at: "lead", w: "34px", cell: (row) => avatar(row.name, row.sender) },
          {
            at: "main",
            key: "sender",
            text: tr("col-sender"),
            up: true,
            by: (row) => row.name || row.sender,
            cell: (row) =>
              el(
                "div",
                { class: "with-new" },
                el(
                  "button",
                  {
                    type: "button",
                    class: "cut",
                    onclick: (event) => {
                      event.stopPropagation();
                      to(row);
                    },
                  },
                  twoLines(
                    group ? row.name || shown(row) || tr("no-sender") : glow(row.name || shown(row)) || tr("no-sender"),
                    row.name && (group ? shown(row) : glow(shown(row))),
                  ),
                ),
                arrow(newIn(row)),
              ),
          },
          {
            at: "sub",
            w: "minmax(0, 1.9fr)",
            key: "what",
            text: tr(
              { 0: "col-pattern", 2: "col-last", 3: "col-pattern", 4: "col-example", 6: "col-last" }[group] ??
                "col-reason",
            ),
            up: true,
            by: (row) => (latest ? here(row).last : row.pattern || why(row) || here(row).examples[0] || ""),
            cell: (row) =>
              here(row).folder && group !== GROUP.SPAM
                ? el(
                    "div",
                    { class: "folder" },
                    el(
                      "div",
                      { class: "cut dim pat", title: group === GROUP.PROTECTED ? why(row) : null },
                      latest ? here(row).last || tr("no-subject") : what(row),
                    ),
                    el(
                      "span",
                      { title: tr("all-in-folder", { name: here(row).folder }) },
                      chip(here(row).folder.split(/[/.]/).pop(), "grey"),
                    ),
                  )
                : el(
                    "div",
                    { class: "cut dim pat", title: group === GROUP.PROTECTED ? why(row) : null },
                    latest ? here(row).last || tr("no-subject") : what(row),
                  ),
          },
          !group && {
            w: "104px",
            key: "in",
            text: tr("group"),
            up: true,
            by: placeName,
            cell: (row) => chip(placeName(row), row.group === GROUP.SUSPICIOUS ? "red" : "grey"),
          },
          group === GROUP.PEOPLE && {
            w: "84px",
            right: true,
            key: "unread",
            text: tr("unread"),
            by: (row) => sum(row.unread),
            cell: (row) => fresh(row) > 0 && el("span", { class: "num fresh-n" }, num(fresh(row))),
          },
          group === GROUP.PATTERNS &&
            rows.some((row) => here(row).locked) && { w: "34px", key: "locked", text: "", cell: lockOf },
          group === GROUP.SPAM && {
            w: "92px",
            key: "good",
            text: tr("col-check"),
            by: (row) => Number(row.good),
            cell: (row) => (row.good ? chip(tr("maybe-good"), "green") : row.ours && chip(tr("spam-our"), "grey")),
          },
          {
            w: "60px",
            right: true,
            key: "latest",
            text: tr("col-latest"),
            by: (row) => here(row).latest,
            cell: (row) => el("span", { class: "when num" }, when(here(row).latest)),
          },
          {
            at: "side",
            w: "60px",
            right: true,
            key: "count",
            text: tr("col-mails"),
            by: (row) => sum(row.counts),
            cell: (row) => count1(sum(row.counts)),
          },
          { at: "acts", w: wide + "px", cell: (row) => el("div", { class: "acts" }, rowTools(row)) },
        ].filter(Boolean),
      })
    : firstScan()
      ? skeleton()
      : nothing();
}
