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
  const head = () =>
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
    );
  return [picked(rows) ?? head(), scroll(groupTable(group, rows))];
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
  const all = (...groups) => rows.every((row) => groups.includes(row.group));
  const act = (name, tip, action) => iconBtn(name, tr(tip), () => sendAll(rows.map((row) => oneDecision(row, action))));
  return [
    [
      regroupAll(rows, all),
      all(GROUP.SUSPICIOUS) && iconBtn("ok", tr("sender-ok"), () => sendAll(rows.map((row) => settle(row, "checked")))),
    ],
    [
      spamAll(rows, all),
      all(GROUP.PATTERNS) && act("always", "archive-always", "always"),
      all(GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE) &&
        act("archive", "archive-once", "once"),
      all(GROUP.SPAM) && act("toinbox", "not-spam", "inbox"),
      all(GROUP.SUSPICIOUS, GROUP.SPAM) && act("remove", "delete", "trash"),
    ],
  ];
}
const sendAll = (list) => {
  chosen.clear();
  enqueueAll(list);
};
const oneDecision = (row, action) => {
  const ids = accsOf(row);
  return decision(row, action, ids.length < 2 ? ids[0] : 0);
};
function regroupAll(rows, all) {
  const off = new Set(app.state.builtins.filter((rule) => rule.off).map((rule) => rule.name));
  const own = { Patterns: GROUP.PATTERNS, People: GROUP.PEOPLE, Suspicious: GROUP.SUSPICIOUS };
  const fits = (target) =>
    rows.filter(
      (row) => row.group < GROUP.SPAM && row.sender.includes("@") && !(target === "Suspicious" && row.pattern),
    );
  const targets = targetsOf().filter(
    (target) => !off.has(target) && !(own[target] && all(own[target])) && fits(target).length,
  );
  if (!targets.length) return null;
  const items = targets.map((target) => [
    kindName(target),
    guarded().includes(target) ? tr("group-protected") : "",
    () => sendAll(fits(target).map((row) => grouping(target, row.sender, row.pattern, row))),
  ]);
  return iconBtn("tag", tr("change-group"), (event) =>
    menu(event.currentTarget ?? event.target.closest("button"), items),
  );
}
function canBan(row) {
  if ([GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(row.group)) return true;
  const isOther = [GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE].includes(row.group);
  return isOther && row.sender.includes("@") && !ownAddr(row.sender);
}
function spamAll(rows, all) {
  const spam = rows.filter(canBan);
  if (!spam.length) return null;
  const whole = spam.filter((row) => row.group > GROUP.PATTERNS); // the rule takes all mail of these senders
  const tip = (all(GROUP.SUSPICIOUS) && "spam-once") || (whole.length ? "ban" : "spam-always");
  return iconBtn("spam", tr(tip), async () => {
    if (whole.length && look().ask && !(await askBan(whole))) return;
    sendAll(
      spam.map((row) => {
        if (row.group === GROUP.SUSPICIOUS) return oneDecision(row, "spam");
        const words = row.group === GROUP.PATTERNS ? row.pattern : ALL;
        return spamRule(row.sender, words, sum(row.counts), row);
      }),
    );
  });
}
const askBan = (rows) =>
  ask({
    title: tr("ban"),
    body: el(
      "div",
      {},
      tr("ban-many", { n: new Set(rows.map((row) => row.sender)).size }),
      el("div", { class: "dim" }, tr("ban-note")),
    ),
    yes: tr("spam-always"),
  });
const openRow = (row) => {
  location.hash = encodeURIComponent("key/" + row.key);
};
const LISTS = { [GROUP.PROTECTED]: "protected", [GROUP.PEOPLE]: "people", [GROUP.SPAM]: "spam" };
const hasLast = (group) => group === GROUP.PROTECTED || group === GROUP.PEOPLE;
const freshOf = (group, row) => (group === GROUP.PEOPLE ? sum(row.unread) : 0);
// Group 0 is a search, with rows of all groups.
export function groupTable(group, rows) {
  if (!rows.length) return firstScan() ? skeleton() : nothing();
  const wide = Math.max(TOOL, ...rows.slice(0, MEASURED).map((row) => widthOf(rowTools(row))));
  return dataTable(LISTS[group] ?? "group", {
    label: group ? groupName(group) : tr("groups"),
    long: true,
    rows,
    above: group && arrived.size ? (row) => newIn(row) > 0 : null,
    pin: true,
    cls: (row) =>
      "group" +
      (chosen.has(row.key) ? " sel" : "") +
      (freshOf(group, row) ? " fresh" : "") +
      (app.backAt?.key === row.key ? " was-open" : ""),
    onrow: openRow,
    onmenu: page.rowMenu,
    cols: [
      { at: "lead", w: "18px", text: selectAll(rows), cell: tickCell },
      { at: "lead", w: "34px", cell: (row) => avatar(row.name, row.sender) },
      {
        at: "main",
        key: "sender",
        text: tr("col-sender"),
        up: true,
        by: (row) => row.name || row.sender,
        cell: (row) => senderCell(group, row),
      },
      whatCol(group),
      ...extraCols(group, rows),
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
  });
}
function selectAll(rows) {
  const free = rows.filter((row) => !row.moving);
  const isFull = free.length > 0 && chosen.size === free.length;
  const box = tick(isFull, tr("select-all"), () => {
    const had = chosen.size > 0;
    chosen.clear();
    if (!had) free.forEach((row) => chosen.add(row.key));
    page.renderList();
  });
  box.indeterminate = chosen.size > 0 && !isFull;
  return box;
}
function tickCell(row) {
  const box = tick(chosen.has(row.key), tr("select"), (event) => {
    if (event.target.checked) chosen.add(row.key);
    else chosen.delete(row.key);
    page.renderList();
  });
  box.disabled = !!row.moving;
  return box;
}
// A search marks the found words.
function senderCell(group, row) {
  const mark = group ? (text) => text : glow;
  const click = (event) => {
    event.stopPropagation();
    openRow(row);
  };
  return el(
    "div",
    { class: "with-new" },
    el(
      "button",
      { type: "button", class: "cut", onclick: click },
      twoLines(mark(row.name || shown(row)) || tr("no-sender"), row.name && mark(shown(row))),
    ),
    arrow(newIn(row)),
  );
}
// The pattern, the last mail or the reason, as it fits the group.
function whatCol(group) {
  const names = {
    0: "col-pattern",
    [GROUP.PROTECTED]: "col-last",
    [GROUP.PATTERNS]: "col-pattern",
    [GROUP.MIXED]: "col-example",
    [GROUP.PEOPLE]: "col-last",
  };
  return {
    at: "sub",
    w: "minmax(0, 1.9fr)",
    key: "what",
    text: tr(names[group] ?? "col-reason"),
    up: true,
    by: (row) => (hasLast(group) ? here(row).last : row.pattern || why(row) || here(row).examples[0] || ""),
    cell: (row) => whatCell(group, row),
  };
}
function whatText(row) {
  if (!row.pattern) return why(row) || here(row).examples[0] || "";
  return [row.group === GROUP.PROTECTED && [why(row), ": "], pattern(row.pattern, row.holes)];
}
function whatCell(group, row) {
  const place = here(row).folder;
  const text = el(
    "div",
    { class: "cut dim pat", title: group === GROUP.PROTECTED ? why(row) : null },
    hasLast(group) ? here(row).last || tr("no-subject") : whatText(row),
  );
  if (!place || group === GROUP.SPAM) return text;
  const name = chip(place.split(/[/.]/).pop(), "grey");
  return el("div", { class: "folder" }, text, el("span", { title: tr("all-in-folder", { name: place }) }, name));
}
const extraCols = (group, rows) => [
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
    cell: (row) => freshOf(group, row) > 0 && el("span", { class: "num fresh-n" }, num(freshOf(group, row))),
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
];
