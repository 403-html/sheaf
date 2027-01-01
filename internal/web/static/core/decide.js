import { DAYS, daysOf } from "../base/format.js";
import { num, srv, tr } from "../base/l10n.js";
import { OTHERS, el, iconBtn, menu, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { ask } from "./ask.js";
import { ACTIONS, ALL, accName, accsOf, groupName, guarded, kindName, ownAddr, targetsOf } from "./groups.js";
import { look, wide } from "./look.js";
import { make, moveTo, quickBtns } from "./move.js";
import { beside } from "./panes.js";
import { enqueue } from "./queue.js";
import { readBtn } from "./read.js";
import { archived, deleted, run, spammed } from "./run.js";
import { $, app, count, page, sum } from "./state.js";

export const toSpam = (ids) => {
  const mails = mailsOf(ids).filter((mail) => mail.group !== GROUP.PROTECTED);
  if (mails.length)
    take(
      mails.map((mail) => mail.id),
      "spam",
      spammed,
    );
};
export const allAway = (path, question, done) =>
  confirm(
    tr(question, {
      n: count(
        app.state.rows.filter((row) => row.group === GROUP.SUSPICIOUS),
        "counts",
      ),
    }),
  ) && run(path, { All: true, Account: app.account }, done);
function regroup(anchor, { sender, group, why = [], pat = "" }) {
  // A pattern can go to a person or a protected group. "Patterns" puts it back.
  const here = {
    [GROUP.PATTERNS]: "Patterns",
    [GROUP.SUSPICIOUS]: "Suspicious",
    [GROUP.PROTECTED]: why.length === 1 ? why[0] : "",
    [GROUP.MIXED]: "Patterns",
    [GROUP.SINGLE]: "Patterns",
    [GROUP.PEOPLE]: "People",
  }[group];
  const off = new Set(app.state.builtins.filter((rule) => rule.off).map((rule) => rule.name));
  // Mixed and Single come from the sorting, so they show only as the group of now.
  const now = [GROUP.MIXED, GROUP.SINGLE].includes(group) ? [[groupName(group), "✓", () => {}]] : [];
  const row = app.state.rows.find((known) => known.group === group && known.sender === sender && known.pattern === pat);
  const kinds = targetsOf()
    .filter(
      (target) =>
        (target === here && !now.length) || (target !== here && !(pat && target === "Suspicious") && !off.has(target)),
    )
    .map((target) => [
      kindName(target),
      (target === here && "✓") || (guarded().includes(target) ? tr("group-protected") : ""),
      () => target !== here && moveTo(target, sender, pat, row),
    ]);
  const own = group === GROUP.PATTERNS && row && row.pattern !== "**" && rowActions(row, ["spam"])[0];
  const spam = group !== GROUP.PROTECTED && (own || banBtn(sender, row));
  menu(anchor, [
    ...now,
    ...kinds,
    [tr("group-new-dots"), "", () => page.editGroup("", sender, pat)],
    ...(spam && !spam.item.on ? [[tr("group-spam"), tr("always"), () => spam.item.run(anchor)]] : []),
  ]);
}
const anchorOf = (event) => event.currentTarget ?? event.target.closest("button");
// For mail in a pattern, the group changes only for that pattern.
export const sortBtns = ({ sender, subject, group, why, pat }) =>
  sender.includes("@") && group < GROUP.SPAM
    ? [
        iconBtn("tag", tr(group === GROUP.SUSPICIOUS ? "safe-move" : "change-group"), (event) =>
          regroup(anchorOf(event), { sender, group, why, pat }),
        ),
        group > GROUP.PROTECTED &&
          (!pat || pat === OTHERS) &&
          iconBtn("shape", tr("make-pattern"), () => make(sender, subject)),
      ]
    : [];
// A rule for the spam folder: who and which subject always goes to trash.
export const sweepBtn = (sender, name, subject) => iconBtn("shape", tr("sweep"), () => sweep(sender, name, subject));
export const draft = (mail) => ({
  Field: mail.field,
  Sender: mail.sender,
  Name: mail.name,
  Subject: mail.subject,
  Pattern: made(),
  Account: app.account,
});
async function sweep(sender, name, subject) {
  beside();
  try {
    const place = { spam: true, field: sender.includes("@") ? "sender" : "name", sender, name, subject };
    const found = await api("sweep/preview", {
      Field: place.field,
      Sender: sender,
      Name: name,
      Subject: subject,
      Pattern: "**",
      Account: app.account,
    });
    app.current = null;
    app.maker = {
      ...place,
      words: found.words,
      any: found.words.map(() => true),
      rest: true,
      holes: found.holes,
      found: found,
    };
    $("#read").dataset.stamp = "";
    page.renderRead();
    page.renderList();
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
}
// Words that vary at the end become "any text".
export function made() {
  const words = app.maker.words.map((word, i) => (app.maker.any[i] && word !== "*" ? "?" : word));
  if (app.maker.rest) {
    while (words.length && (words.at(-1) === "?" || words.at(-1) === "*")) words.pop();
    words.push("**");
  }
  return words.join(" ");
}
const mailsOf = (ids) => {
  const set = new Set(ids);
  const found = app.mails.items.filter((mail) => set.has(mail.id));
  return app.current && set.has(app.current.id) && !found.some((mail) => mail.id === app.current.id)
    ? [...found, app.current]
    : found;
};
export const archive = (ids) => take(ids, "archive", archived);
export const trash = (ids) => take(ids, "delete", deleted);
function take(ids, path, done) {
  if (app.current && ids.includes(app.current.id)) {
    const i = app.mails.items.findIndex((mail) => mail.id === app.current.id);
    const next = app.mails.items[i + 1];
    if (next && wide()) page.open(next);
    else page.close();
  }
  enqueue({ do: path, ids }, { mails: mailsOf(ids), done });
}
// With several accounts, a menu asks where the decision applies.
// These wait in the queue. The other decisions change only the lists of the app.
const MOVES = ["once", "always", "trash", "spam", "inbox"];
const decided = (action) => (result) => {
  const held = result.held ? tr("done-held", { n: result.held }) : "";
  if (held && !result.archived) return tr("none-held", { n: result.held });
  if (["always", "once"].includes(action)) return [archived(result), held].filter(Boolean).join(". ");
  const texts = { trash: deleted, spam: spammed, inbox: () => tr("done-inbox", { n: result.restored }) };
  return texts[action]?.(result) ?? tr("saved");
};
export const decision = (row, action, acc) => [
  { do: "decide", key: row.key, account: acc, action, seen: acc ? (row.counts[acc] ?? 0) : sum(row.counts) },
  { row, done: decided(action) },
];
export const settle = (row, action) => {
  const acc = accsOf(row)[0];
  return [
    { do: "decide", key: row.key, account: acc, action, seen: row.counts[acc] ?? 0 },
    { move: row.key, to: "Patterns", n: sum(row.counts), done: decided(action) },
  ];
};
export function decide(row, action, anchor) {
  if (row.moving) return; // it has a new key soon
  const ids = idsOf(row);
  const send = (acc) =>
    MOVES.includes(action)
      ? enqueue(...decision(row, action, acc))
      : run("decide", () => ({ rev: app.state.rev, key: row.key, account: acc, action }), decided(action));
  if (["checked", "automated"].includes(action)) return enqueue(...settle(row, action));
  if (ids.length < 2) return send(ids[0]);
  menu(anchor, [
    ...ids.map((id) => [accName(id), num(row.counts[id]), () => send(id)]),
    [tr("all-accounts"), num(sum(row.counts)), () => send(0)],
  ]);
}
async function ban(sender, row) {
  const rows = app.state.rows.filter(
    (one) => one.sender === sender && one.group !== GROUP.SPAM && one.group !== GROUP.PROTECTED && sum(one.counts),
  );
  const total = count(rows, "counts");
  const groups = [...new Set(rows.map((one) => groupName(one.group)))].join(", ");
  if (look().ask && (!row || rows.length > 1 || row.group === GROUP.PEOPLE))
    if (
      !(await ask({
        title: tr("ban"),
        body: el(
          "div",
          {},
          tr("ban-text", { n: total, sender: rows[0]?.real || sender, groups }),
          el("div", { class: "dim" }, tr("ban-note")),
        ),
        yes: tr("spam-always"),
      }))
    )
      return;
  enqueue(...spamRule(sender, ALL, total, row ?? rows[0]));
}
export const spamRule = (sender, pat, total, row) => [
  {
    do: "rule",
    account: app.account,
    seen: total,
    rule: { Sender: sender, Pattern: pat, Spam: true, Account: app.account },
  },
  { row, done: (result) => (result.spam ? spammed(result) : tr("saved")) },
];
export const banBtn = (sender, row) =>
  sender.includes("@") &&
  !ownAddr(sender) &&
  !row?.pattern?.startsWith(ALL) &&
  iconBtn("spam", tr("ban"), () => ban(sender, row));
// A lit button is a rule. A second click removes the rule.
export const rowActions = (row, only) =>
  ACTIONS[row.group]
    .filter(([action]) => !only || only.includes(action))
    .map(([action, name, tip]) => rowAction(row, action, name, tip))
    .filter(Boolean);
function rowAction(row, action, name, tip) {
  if (action === "automated" && row.mine) return null;
  if (action === "ban") return banBtn(row.sender, row) || null;
  if (action === "spam" && row.group === GROUP.PATTERNS) return spamAction(row, name, tip);
  if (action === "later") return laterAction(row, name, tip);
  const want = { always: "archive", keep: "keep" }[action];
  const set = want ? idsOf(row).filter((id) => row.decisions[id]?.action === want) : [];
  // "Change group" protects better, so "keep" shows only where such a rule exists.
  if (action === "keep" && !set.length) return null;
  const isOn = isWhole(row, set);
  return iconBtn(
    name,
    tr(isOn ? tip + "-off" : tip),
    (event) => (isOn ? dropRules(row, set) : decide(row, action, anchorOf(event))),
    { class: isOn ? "lit" : "", "aria-pressed": want ? String(isOn) : null },
  );
}
const idsOf = (row) =>
  Object.keys(row.counts)
    .map(Number)
    .filter((id) => !app.account || id === app.account);
const isWhole = (row, set) => set.length > 0 && set.length === idsOf(row).length;
const dropRules = (row, ids) =>
  run("rule/remove", { IDs: [...new Set(ids.map((id) => row.decisions[id].ruleId))] }, () => tr("rule-cleared"));
// One click makes the rule and moves the mail. A second click removes the rule.
function spamAction(row, name, tip) {
  const set = idsOf(row).filter((id) => row.decisions[id]?.action === "spam");
  const isOn = isWhole(row, set);
  return iconBtn(
    name,
    tr(isOn ? "spam-always-off" : tip),
    () => (isOn ? dropRules(row, set) : enqueue(...spamRule(row.sender, row.pattern, sum(row.counts), row))),
    { class: isOn ? "lit" : "", "aria-pressed": String(isOn) },
  );
}
function laterAction(row, name, tip) {
  const set = idsOf(row).filter((id) => daysOf(row.decisions[id]?.action));
  const now = set.length ? daysOf(row.decisions[set[0]].action) : 0;
  const archiveAfter = (days) =>
    run("rule/make", { Sender: row.sender, Pattern: row.pattern, Days: days, Account: app.account }, (result) =>
      result.archived ? archived(result) : tr("saved"),
    );
  return iconBtn(
    name,
    now ? tr("after-days", { n: now }) : tr(tip),
    (event) =>
      menu(anchorOf(event), [
        ...DAYS.map((days) => [tr("after-days", { n: days }), days === now ? "✓" : "", () => archiveAfter(days)]),
        ...(now ? [[tr("rule-drop"), "", () => dropRules(row, set)]] : []),
      ]),
    { class: now ? "lit" : "", "aria-pressed": String(now > 0) },
  );
}
// All tools of one row. In Suspicious, the safe choices come first and trash is last. It has no archive.
export const holesOf = (sender, pat) =>
  app.state.rows.find((row) => row.sender === sender && row.pattern === pat)?.holes;
// A row shows only the usual actions. An open group shows all.
const USUAL = ["spam", "ban", "always", "keep", "once"];
export const rowTools = (row, open) => {
  if (row.moving) return []; // it has a new key soon
  const subject = row.examples[0] ?? "";
  const isUsual = !open && [GROUP.PATTERNS, GROUP.PEOPLE].includes(row.group);
  const own = rowActions(row, isUsual ? USUAL : null);
  if (row.group === GROUP.SPAM) return [own[0], sweepBtn(row.sender, row.name, subject), own[1]];
  const seen = open && sum(row.unread) > 0 && readBtn({ Key: row.key });
  const first = row.group === GROUP.SUSPICIOUS ? 1 : 0; // "Sender is OK" comes before the sorting
  return [seen, ...own.slice(0, first), ...sortTools(row, subject, open), ...own.slice(first)].filter(Boolean);
};
function sortTools(row, subject, open) {
  const isNarrow = !open && (row.pattern || row.group === GROUP.PEOPLE);
  const tools = sortBtns({ sender: row.sender, subject, group: row.group, why: row.reasons, pat: row.pattern })
    .filter(Boolean)
    .slice(0, isNarrow ? 1 : 2);
  const quick = open ? [] : quickBtns(row);
  return quick.length ? [...quick, ...tools.slice(1)] : tools;
}
export const toInbox = (ids) =>
  enqueue({ do: "toinbox", ids }, { mails: mailsOf(ids), done: (result) => tr("done-inbox", { n: result.restored }) });
