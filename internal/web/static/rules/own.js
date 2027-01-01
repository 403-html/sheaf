// All that the user decided, in one list: what it is, what it does, and how to remove it.
import { daysOf, when } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { accName, kindName } from "../core/groups.js";
import { enqueue, waiting } from "../core/queue.js";
import { run } from "../core/run.js";
import { app, page } from "../core/state.js";
import { newRule } from "./newrule.js";

const TO_GROUP = "group:"; // the start of an action that moves to a group

const own = (id) => (id ? accName(id) : tr("all"));
const gone = () => tr("removed");
const forget = (id, what) => ({ id, off: () => enqueue({ do: "forget", forget: what }, { rule: id, done: gone }) });
export function myRules() {
  const isGoing = (id) => waiting().some((step) => step.rule === id);
  return [
    ...app.state.rules.map(patternRule),
    ...app.state.sweeps.map(sweepRule),
    ...app.state.builtins.flatMap((rule) => [
      ...rule.also.map((entry) => wordRule(rule, entry, false)),
      ...rule.except.map((entry) => wordRule(rule, entry, true)),
    ]),
    ...app.state.marks.filter(isFirst).map(senderRule),
    ...app.state.left.map(leftRule),
    ...app.state.accounts.flatMap(folderRules),
  ].filter((row) => !isGoing(row.id) && (!app.account || !row.account || row.account === app.account));
}
const ICONS = { spam: "spam", archive: "always", later: "clock", group: "tag", keep: "keep" };
function patternRule(row) {
  const days = daysOf(row.action);
  const group = row.action.startsWith(TO_GROUP) && row.action.slice(TO_GROUP.length);
  const kind = (days && "later") || (group && "group") || row.action;
  const does = {
    later: () => tr("after-days", { n: days }),
    group: () => kindName(group),
    archive: () => tr("archive-always"),
    spam: () => tr("spam-always"),
  };
  const { id, account, sender, pattern: text } = row;
  const act = kind === "later" ? "archive" : kind;
  const canWiden = account > 0 && app.state.accounts.length > 1;
  return {
    kind,
    used: ["keep", "group"].includes(kind) ? null : (app.state.used["r" + id] ?? 0),
    account,
    icon: ICONS[kind],
    who: sender,
    text,
    pat: true,
    does: does[kind]?.() ?? tr("keep-always"),
    scope: own(account),
    edit: () => newRule({ edit: true, does: "rule", id, account, sender, text, act, days, group: group || "Bank" }),
    wide: canWiden && (() => run("rule/all", { ID: id }, () => tr("saved"))),
    ...forget("r" + id, { rule: id }),
  };
}
function sweepRule({ id, account, field, value, pattern: text }) {
  const isAll = text === "**";
  return {
    kind: "delete",
    used: app.state.used["s" + id] ?? 0,
    account,
    icon: "remove",
    who: field === "any" ? tr("sweep-any") : value,
    text: isAll ? tr("sweep-all") : text,
    pat: !isAll,
    does: tr("sweep"),
    scope: own(account),
    edit: () => newRule({ edit: true, does: "delete", id, account, field, value, text }),
    ...forget("s" + id, { sweep: id }),
  };
}
// These words belong to a built-in rule, so they open there.
function wordRule(rule, entry, isExcept) {
  const name = kindName(rule.name);
  return {
    kind: "group",
    icon: "tag",
    who: entry,
    text: tr("rule-word"),
    does: isExcept ? tr("rule-not", { name }) : name,
    scope: tr("all"),
    edit: () => {
      app.builtinEdit = rule.name;
      location.hash = encodeURIComponent("rules/built");
    },
    ...forget(`w${rule.name} ${isExcept} ${entry}`, { Word: { Name: rule.name, Word: entry, Except: isExcept } }),
  };
}
const isFirst = (mark, i, list) =>
  list.findIndex((other) => other.kind === mark.kind && other.sender === mark.sender && other.mark === mark.mark) === i;
function senderRule(mark) {
  const isOk = mark.mark === "checked";
  return {
    kind: "sender",
    icon: isOk ? "ok" : "bot",
    who: mark.sender,
    text: "",
    does: tr(isOk ? "sender-ok" : "not-person"),
    scope: tr(mark.kind === "work" ? "work" : "private"),
    ...forget(`m${mark.kind} ${mark.sender} ${mark.mark}`, { mark }),
  };
}
const leftRule = (entry) => ({
  kind: "left",
  icon: "leave",
  who: entry.sender,
  text: when(entry.at),
  does: tr("rule-left"),
  scope: tr(entry.kind === "work" ? "work" : "private"),
  ...forget(`l${entry.kind} ${entry.sender}`, { Left: { Kind: entry.kind, Sender: entry.sender } }),
});
const folderRules = (account) =>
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
      off: () => sortFolder(account.id, name),
    }));
// The rules work in this folder again.
async function sortFolder(id, name) {
  try {
    const folders = await api(`account/${id}/folders`);
    const rulesOff = folders.rulesOff.filter((folder) => folder !== name);
    await run("account/folders", { ...folders, rulesOff }, gone);
    page.scan(true);
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
}
