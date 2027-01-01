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
  const ms = mailsOf(ids).filter((m) => m.group !== GROUP.PROTECTED);
  if (ms.length)
    take(
      ms.map((m) => m.id),
      "spam",
      spammed,
    );
};
export const allAway = (path, ask, done) =>
  confirm(
    tr(ask, {
      n: count(
        app.state.rows.filter((r) => r.group === GROUP.SUSPICIOUS),
        "counts",
      ),
    }),
  ) && run(path, { All: true, Account: app.account }, done);
function regroup(anchor, sender, group, why = [], pat = "") {
  // A pattern can go to a person or a protected group. "Patterns" puts it back.
  const here = {
    [GROUP.PATTERNS]: "Patterns",
    [GROUP.SUSPICIOUS]: "Suspicious",
    [GROUP.PROTECTED]: why.length === 1 ? why[0] : "",
    [GROUP.MIXED]: "Patterns",
    [GROUP.SINGLE]: "Patterns",
    [GROUP.PEOPLE]: "People",
  }[group];
  const off = new Set(app.state.builtins.filter((b) => b.off).map((b) => b.name));
  // Mixed and Single come from the sorting, so they show only as the group of now.
  const now = [GROUP.MIXED, GROUP.SINGLE].includes(group) ? [[groupName(group), "✓", () => {}]] : [];
  const row = app.state.rows.find((r) => r.group === group && r.sender === sender && r.pattern === pat);
  const kinds = targetsOf()
    .filter((t) => (t === here && !now.length) || (t !== here && !(pat && t === "Suspicious") && !off.has(t)))
    .map((t) => [
      kindName(t),
      t === here ? "✓" : guarded().includes(t) ? tr("group-protected") : "",
      () => t !== here && moveTo(t, sender, pat, row),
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
// For mail in a pattern, the group changes only for that pattern.
export const sortBtns = (sender, subject, group, why, pat) =>
  sender.includes("@") && group < GROUP.SPAM
    ? [
        iconBtn("tag", tr(group === GROUP.SUSPICIOUS ? "safe-move" : "change-group"), (e) =>
          regroup(e.currentTarget ?? e.target.closest("button"), sender, group, why, pat),
        ),
        group > GROUP.PROTECTED &&
          (!pat || pat === OTHERS) &&
          iconBtn("shape", tr("make-pattern"), () => make(sender, subject)),
      ]
    : [];
// A rule for the spam folder: who and which subject always goes to trash.
export const sweepBtn = (sender, name, subject) => iconBtn("shape", tr("sweep"), () => sweep(sender, name, subject));
export const draft = (m) => ({
  Field: m.field,
  Sender: m.sender,
  Name: m.name,
  Subject: m.subject,
  Pattern: made(),
  Account: app.account,
});
async function sweep(sender, name, subject) {
  beside();
  try {
    const at = { spam: true, field: sender.includes("@") ? "sender" : "name", sender, name, subject };
    const p = await api("sweep/preview", {
      Field: at.field,
      Sender: sender,
      Name: name,
      Subject: subject,
      Pattern: "**",
      Account: app.account,
    });
    app.current = null;
    app.maker = { ...at, words: p.words, any: p.words.map(() => true), rest: true, holes: p.holes, found: p };
    $("#read").dataset.stamp = "";
    page.renderRead();
    page.renderList();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
// Words that vary at the end become "any text".
export function made() {
  const w = app.maker.words.map((x, i) => (app.maker.any[i] && x !== "*" ? "?" : x));
  if (app.maker.rest) {
    while (w.length && (w.at(-1) === "?" || w.at(-1) === "*")) w.pop();
    w.push("**");
  }
  return w.join(" ");
}
const mailsOf = (ids) => {
  const set = new Set(ids);
  const found = app.mails.items.filter((m) => set.has(m.id));
  return app.current && set.has(app.current.id) && !found.some((m) => m.id === app.current.id)
    ? [...found, app.current]
    : found;
};
export const archive = (ids) => take(ids, "archive", archived);
export const trash = (ids) => take(ids, "delete", deleted);
function take(ids, path, done) {
  if (app.current && ids.includes(app.current.id)) {
    const i = app.mails.items.findIndex((m) => m.id === app.current.id);
    const next = app.mails.items[i + 1];
    next && wide() ? page.open(next) : page.close();
  }
  enqueue({ do: path, ids }, { mails: mailsOf(ids), done });
}
// With several accounts, a menu asks where the decision applies.
// These wait in the queue. The other decisions change only the lists of the app.
const MOVES = ["once", "always", "trash", "spam", "inbox"];
const decided = (action) => (r) =>
  r.held && !r.archived
    ? tr("none-held", { n: r.held })
    : ["always", "once"].includes(action)
      ? archived(r) + (r.held ? ". " + tr("done-held", { n: r.held }) : "")
      : action === "trash"
        ? deleted(r)
        : action === "spam"
          ? spammed(r)
          : action === "inbox"
            ? tr("done-inbox", { n: r.restored })
            : tr("saved");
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
  const ids = Object.keys(row.counts)
    .map(Number)
    .filter((id) => !app.account || id === app.account);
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
    (r) => r.sender === sender && r.group !== GROUP.SPAM && r.group !== GROUP.PROTECTED && sum(r.counts),
  );
  const n = count(rows, "counts");
  const groups = [...new Set(rows.map((r) => groupName(r.group)))].join(", ");
  if (look().ask && (!row || rows.length > 1 || row.group === GROUP.PEOPLE))
    if (
      !(await ask(
        tr("ban"),
        el(
          "div",
          {},
          tr("ban-text", { n, sender: rows[0]?.real || sender, groups }),
          el("div", { class: "dim" }, tr("ban-note")),
        ),
        tr("spam-always"),
        () => true,
      ))
    )
      return;
  enqueue(...spamRule(sender, ALL, n, row ?? rows[0]));
}
export const spamRule = (sender, pat, n, row) => [
  {
    do: "rule",
    account: app.account,
    seen: n,
    rule: { Sender: sender, Pattern: pat, Spam: true, Account: app.account },
  },
  { row, done: (x) => (x.spam ? spammed(x) : tr("saved")) },
];
export const banBtn = (sender, row) =>
  sender.includes("@") &&
  !ownAddr(sender) &&
  !row?.pattern?.startsWith(ALL) &&
  iconBtn("spam", tr("ban"), () => ban(sender, row));
// A lit button is a rule. A second click removes the rule.
export const rowActions = (r, only) =>
  ACTIONS[r.group]
    .filter(([a]) => !only || only.includes(a))
    .map(([action, name, tip]) => {
      const ids = Object.keys(r.counts)
        .map(Number)
        .filter((id) => !app.account || id === app.account);
      const want = { always: "archive", keep: "keep" }[action];
      const set = want ? ids.filter((id) => r.decisions[id]?.action === want) : [];
      const lit = set.length > 0 && set.length === ids.length;
      if (action === "automated" && r.mine) return null;
      if (action === "ban") return banBtn(r.sender, r) || null;
      // One click makes the rule and moves the mail. A second click removes the rule.
      if (action === "spam" && r.group === GROUP.PATTERNS) {
        const rs = ids.filter((id) => r.decisions[id]?.action === "spam");
        const on = rs.length > 0 && rs.length === ids.length;
        return iconBtn(
          name,
          on ? tr("spam-always-off") : tr(tip),
          () =>
            on
              ? run("rule/remove", { IDs: [...new Set(rs.map((id) => r.decisions[id].ruleId))] }, () =>
                  tr("rule-cleared"),
                )
              : enqueue(...spamRule(r.sender, r.pattern, sum(r.counts), r)),
          on ? "lit" : "",
          { "aria-pressed": String(on) },
        );
      }
      if (action === "later") {
        const rs = ids.filter((id) => daysOf(r.decisions[id]?.action));
        const now = rs.length ? daysOf(r.decisions[rs[0]].action) : 0;
        const drop = () =>
          run("rule/remove", { IDs: [...new Set(rs.map((id) => r.decisions[id].ruleId))] }, () => tr("rule-cleared"));
        return iconBtn(
          name,
          now ? tr("after-days", { n: now }) : tr(tip),
          (e) =>
            menu(e.currentTarget ?? e.target.closest("button"), [
              ...DAYS.map((n) => [
                tr("after-days", { n }),
                n === now ? "✓" : "",
                () =>
                  run("rule/make", { Sender: r.sender, Pattern: r.pattern, Days: n, Account: app.account }, (x) =>
                    x.archived ? archived(x) : tr("saved"),
                  ),
              ]),
              ...(now ? [[tr("rule-drop"), "", drop]] : []),
            ]),
          now ? "lit" : "",
          { "aria-pressed": String(now > 0) },
        );
      }
      // "Change group" protects better, so "keep" shows only where such a rule exists.
      if (action === "keep" && !set.length) return null;
      const off = () =>
        run("rule/remove", { IDs: [...new Set(set.map((id) => r.decisions[id].ruleId))] }, () => tr("rule-cleared"));
      return iconBtn(
        name,
        tr(lit ? tip + "-off" : tip),
        (e) => (lit ? off() : decide(r, action, e.currentTarget ?? e.target.closest("button"))),
        lit ? "lit" : "",
        { "aria-pressed": want ? String(lit) : null },
      );
    })
    .filter(Boolean);
// All tools of one row. In Suspicious, the safe choices come first and trash is last. It has no archive.
export const holesOf = (sender, pat) => app.state.rows.find((r) => r.sender === sender && r.pattern === pat)?.holes;
// A row shows only the usual actions. An open group shows all.
export const rowTools = (r, open) => {
  if (r.moving) return []; // it has a new key soon
  const own = rowActions(
    r,
    open || ![GROUP.PATTERNS, GROUP.PEOPLE].includes(r.group) ? null : ["spam", "ban", "always", "keep", "once"],
  );
  const sort = sortBtns(r.sender, r.examples[0] ?? "", r.group, r.reasons, r.pattern)
    .filter(Boolean)
    .slice(0, (r.pattern || r.group === GROUP.PEOPLE) && !open ? 1 : 2);
  const seen = open && r.group !== GROUP.SPAM && sum(r.unread) > 0 && readBtn({ Key: r.key });
  const quick = open ? [] : quickBtns(r);
  if (quick.length) sort.splice(0, 1, ...quick);
  return r.group === GROUP.SPAM
    ? [own[0], sweepBtn(r.sender, r.name, r.examples[0] ?? ""), own[1]]
    : r.group === GROUP.SUSPICIOUS
      ? [seen, own[0], ...sort, ...own.slice(1)].filter(Boolean)
      : [seen, ...sort, ...own].filter(Boolean);
};
export const toInbox = (ids) =>
  enqueue({ do: "toinbox", ids }, { mails: mailsOf(ids), done: (r) => tr("done-inbox", { n: r.restored }) });
