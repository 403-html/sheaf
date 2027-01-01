import { same } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { pattern } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { guarded } from "../core/groups.js";
import { beside } from "../core/panes.js";
import { working } from "../core/queue.js";
import { run } from "../core/run.js";
import { $, app, page, sum } from "../core/state.js";

// One form for new and edited rules. "rule" is a rule for a pattern, with the action in "act".
export async function newRule(start = {}) {
  beside();
  app.current = null;
  app.maker = {
    rule: true,
    does: "rule",
    act: "archive",
    days: 0,
    account: app.account,
    sender: "",
    text: "**",
    field: "sender",
    value: "",
    group: "Bank",
    was: start,
    ...start,
  };
  $("#read").dataset.stamp = "";
  page.renderRead();
  page.renderList();
  countRule();
}
const wiped = (maker) => ({
  ID: same(maker) ? maker.id : 0,
  Field: maker.field,
  Sender: maker.field === "domain" ? "x@" + maker.value.replace(/^@/, "") : maker.value,
  Name: maker.value,
  Subject: "",
  Pattern: maker.text,
  Typed: true,
  Account: maker.account,
});
const actionOf = ({ act, days, group }) => {
  if (act === "group") return "group:" + group;
  return act === "archive" && days ? "after:" + days : act;
};
const changed = (maker) => ({
  ID: same(maker) ? maker.id : 0,
  Sender: maker.sender,
  Account: maker.account,
  Pattern: maker.text,
  Action: actionOf(maker),
});
let countAt = 0;
// An empty form is not a mistake yet, so it shows no error.
export const filled = (maker) =>
  maker.does === "rule" ? maker.sender.includes("@") : maker.field === "any" || maker.value.trim().length > 2;
async function previewOf(maker) {
  if (!filled(maker) || maker.does === "group") return {};
  try {
    return maker.does === "rule"
      ? { found: await api("rule/edit/preview", changed(maker)) }
      : { found: await api("sweep/preview", wiped(maker)) };
  } catch (error) {
    return { bad: srv(error.message) };
  }
}
const SAYS = { archive: "rule-now", spam: "rule-to-spam", delete: "rule-now-spam" };
export async function countRule() {
  const maker = app.maker;
  const id = ++countAt;
  const { found, bad = "" } = await previewOf(maker);
  if (app.maker !== maker || id !== countAt) return;
  maker.bad = !!bad;
  const says = SAYS[maker.does === "rule" ? maker.act : maker.does];
  showCount(found?.pattern ?? found?.words?.join(" "), bad || (found && says ? tr(says, { n: found.count }) : ""));
  const isOff = maker.bad || !filled(maker) || working;
  document.querySelector("#read .opt .btn")?.toggleAttribute("disabled", isOff);
}
function showCount(seen, text) {
  document.querySelector("#read .seen")?.replaceChildren(seen ? pattern(seen) : "");
  document.querySelector("#read .count")?.replaceChildren(text);
}
// The addresses of a domain that wrote, the one with the most mail first.
const sendersAt = (domain) => {
  const numbers = {};
  for (const row of app.state.rows) {
    const host = row.sender.split("@")[1] ?? "";
    if (row.group !== GROUP.SPAM && domain && (host === domain || host.endsWith("." + domain)))
      numbers[row.sender] = (numbers[row.sender] ?? 0) + sum(row.counts);
  }
  return Object.keys(numbers).sort((first, second) => numbers[second] - numbers[first]);
};
// The protected group that mail of this address or domain is in now.
const kindOf = (from) =>
  app.state.rows
    .find(
      (row) =>
        row.group === GROUP.PROTECTED &&
        from &&
        (row.sender === from || row.sender.endsWith("@" + from) || row.sender.endsWith("." + from)),
    )
    ?.reasons.find((reason) => guarded().includes(reason));
// Another action keeps the sender and the subject. The old values come back if the user returns to the first type.
export function become(maker, value) {
  const from = (maker.does === "rule" ? maker.sender : maker.value).trim().replace(/^@/, "");
  const isOne = (maker.does === "rule" || maker.field === "sender") && from.includes("@");
  // A group can take a whole domain or a word, but a pattern belongs to one sender.
  const isWide = value === "delete" || (value === "group" && (!maker.edit || !isOne));
  const does = isWide ? value : "rule";
  const act = isWide ? {} : { act: value };
  const next = { ...act, ...(value === "group" && { group: kindOf(from) ?? "HR" }) };
  if (does === maker.does) return value === "archive" || maker.edit ? next : { ...next, by: "sender" };
  if (maker.edit && does === maker.was.does) return { ...maker.was, does, ...act };
  return { does, ...next, ...(isWide ? wideFrom(maker, from, does) : senderFrom(maker, from, isOne)) };
}
function senderFrom(maker, from, isOne) {
  const known = !isOne && maker.field === "domain" ? sendersAt(from) : [];
  return { sender: isOne ? from : (known[0] ?? ""), known: known.length > 1 ? known : null };
}
function wideFrom(maker, from, does) {
  const fields = ["sender", "domain", ...(does === "delete" ? ["name", "any"] : [])];
  const canStay = maker.does !== "rule" && fields.includes(maker.field);
  return { value: from || maker.value, field: canStay ? maker.field : "sender" };
}
const addWord = (maker) => {
  const rule = app.state.builtins.find((one) => one.name === maker.group);
  const also = [...rule.also, maker.value.trim()];
  return { Name: rule.name, off: rule.off, auto: rule.auto, also, except: rule.except };
};
// An edit with another action takes the old rule away in the same step.
function swapOf(maker) {
  const parts = {
    rule: () => ({ Rule: changed(maker) }),
    delete: () => ({ Sweep: wiped(maker) }),
    group: () => ({ Group: maker.group, Word: maker.value.trim() }),
  };
  return { Old: { rule: "r", delete: "s" }[maker.was.does] + maker.id, ...parts[maker.does]() };
}
export function saveRule(maker, done) {
  if (maker.edit && !same(maker)) return run("rule/swap", swapOf(maker), done);
  if (maker.does === "rule") return run("rule/edit", changed(maker), done);
  if (maker.does === "delete") return run("sweep/make", wiped(maker), done);
  return run("builtin", addWord(maker), done);
}
