import { GROUPS, bare } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { look } from "./look.js";
import { app, count, sum } from "./state.js";

export const groupName = (g) => GROUPS[g] && tr("group-" + GROUPS[g]);
export const inGroup = (g) => (r) => r.group === g && !r.mine && (!r.ours || look().ours); // own sent mail in a folder is no person
export const placeName = (r) =>
  r.mine
    ? tr("role-sent")
    : r.group === GROUP.PROTECTED && r.reasons.length === 1
      ? kindName(r.reasons[0])
      : groupName(r.group);
// The protected groups: built in, or made by the user. The user can change their names and icons.
export const guarded = () =>
  orderOf(
    "kinds",
    app.state.builtins.map((b) => b.name).filter((n) => !["People", "Suspicious", "Starred"].includes(n)),
  );
export const groupOrder = () => [
  GROUP.PATTERNS,
  ...orderOf("groups", [GROUP.PEOPLE, GROUP.PROTECTED, GROUP.SUSPICIOUS, GROUP.MIXED, GROUP.SINGLE, GROUP.SPAM]),
]; // Patterns is always first
// The user can change the order in Rules. A new group comes last.
function orderOf(list, all) {
  let own = [];
  try {
    own = JSON.parse(app.state.prefs.order ?? "{}")[list] ?? [];
  } catch {
    /* the usual order */
  }
  return [...own.filter((x) => all.includes(x)), ...all.filter((x) => !own.includes(x))];
}
export const isOwn = (k) => /^own\d+$/.test(k);
export const groupRules = () => app.state.builtins.filter((b) => b.name !== "Starred"); // that one is a switch in Settings
export const ruleOf = (k) => app.state.builtins.find((b) => b.name === k);
export const kindName = (k) => ruleOf(k)?.title || (isOwn(k) ? tr("group-protected") : tr("kind-" + k));
export const kindIcon = (k) => ruleOf(k)?.icon || BUILTIN[k] || "tag";
export const ofKind = (k) =>
  app.state.rows.filter((r) => r.group === GROUP.PROTECTED && r.reasons.includes(k) && sum(r.counts));
export const GROUPED = [GROUP.SUSPICIOUS, GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.PEOPLE, GROUP.SPAM]; // shown as rows of groups, the rest as mails
export const ACTIONS = {
  [GROUP.SUSPICIOUS]: [
    ["checked", "ok", "sender-ok"],
    ["spam", "spam", "spam-once"],
    ["trash", "remove", "delete"],
  ],
  [GROUP.PROTECTED]: [["once", "archive", "archive-once"]],
  [GROUP.PATTERNS]: [
    ["spam", "spam", "spam-always"],
    ["always", "always", "archive-always"],
    ["later", "clock", "archive-later"],
    ["keep", "keep", "keep-always"],
    ["once", "archive", "archive-once"],
  ],
  [GROUP.MIXED]: [
    ["ban", "spam", "ban"],
    ["once", "archive", "archive-once"],
  ],
  [GROUP.SINGLE]: [
    ["ban", "spam", "ban"],
    ["once", "archive", "archive-once"],
  ],
  [GROUP.PEOPLE]: [
    ["automated", "bot", "not-person"],
    ["ban", "spam", "ban"],
    ["once", "archive", "archive-once"],
  ],
  [GROUP.SPAM]: [
    ["inbox", "toinbox", "not-spam"],
    ["trash", "remove", "delete"],
  ],
};
export const ROLES = {
  sent: "send",
  drafts: "drafts",
  archive: "archive",
  trash: "remove",
  spam: "spam",
  "": "folder",
};
// An account can have more than one spam folder, so each keeps its own name.
export const roleName = (r) => (r && r !== "spam" && r in ROLES ? tr("role-" + r) : "");
// The latest mail, its title and more: of the chosen account, or of all.
export const here = (r) => (app.account && r.parts?.[app.account]) || r;
export const accName = (id) =>
  id ? (app.state.accounts.find((a) => a.id === id)?.name ?? tr("removed")) : tr("all-accounts");
export const rowOf = (key) => app.state.rows.find((r) => r.key === key);
// These folders are one list for all accounts. They have an own line in the menu.
export const PLACES = ["sent", "drafts", "archive", "trash"];
// Protected mail is never spam. To send it there, move it out of the group first.
export const canSpam = (ms) => ms.some((m) => m.group !== GROUP.PROTECTED);
export const targetsOf = () => ["Patterns", "People", "Suspicious", ...guarded()];
// The provider does not let these folders go.
export const stuck = (a, name) =>
  (app.state.prefs["kept:" + a.id] ?? "").split("\n").some((k) => k === name || k.startsWith(name + "/"));
export const ownFolders = (id) =>
  (app.state.accounts.find((a) => a.id === id)?.folders ?? [])
    .filter((f) => !f.role)
    .sort((x, y) => x.name.localeCompare(y.name));
export const ownAddr = (addr) =>
  app.state.accounts.some((a) => [a.username, a.fromAddr].some((x) => x?.toLowerCase() === addr.toLowerCase()));
// Mail servers can read these signs as "a folder in a folder".
export const splits = (v) => /[/\\]/.test(v);
export const isGmail = (a) => a.host === "imap.gmail.com";
export const accsOf = (row) =>
  Object.keys(row.counts)
    .map(Number)
    .filter((id) => !app.account || id === app.account);
// All mail of a sender goes to spam, now and later. It asks first if that is more than the row shows.
export const ALL = "**";
// The first name of the user, if all accounts in view agree about it.
export function firstName() {
  const names = new Set(
    app.state.accounts
      .filter((a) => !app.account || a.id === app.account)
      .map((a) => (a.fromName ?? "").trim().split(/\s+/)[0])
      .filter(Boolean),
  );
  return names.size === 1 ? [...names][0] : "";
}
// Lines of the menu that the user can switch off. The groups always stay.
export const MENU = () => [
  ["inbox", "inbox", tr("whole-inbox")],
  ["unread", "unread", tr("unread")],
  ["starred", "star", tr("starred")],
  ...PLACES.map((p) => [p, ROLES[p], roleName(p)]),
  ["unsub", "leave", tr("unsubscribe")],
  ["folders", "folder", tr("folders")],
];
export const off = (line) => look().off.includes(line);
// Why a rule does not move this mail.
const lockText = (r) =>
  tr("locked", { n: here(r).locked, kinds: r.locks.map(kindName).join(", ") }) +
  (r.lockedBy?.length ? ` (${r.lockedBy.map(srv).join(", ")})` : "");
export const lockOf = (r) =>
  here(r).locked > 0 &&
  el("span", { class: "lock", role: "img", "aria-label": lockText(r), "data-tip": lockText(r) }, icon("protected"));
// Spam that a rule or the user put there stays out of sight until the switch is on.
export const ourSpam = () =>
  count(
    app.state.rows.filter((r) => r.group === GROUP.SPAM && r.ours),
    "counts",
  );
export const nameOf = (a) =>
  ownAddr(bare(a)) ? tr("me") : a.replace(/\s*<[^>]*>$/, "").replace(/^"|"$/g, "") || bare(a);
export const BUILTIN = {
  People: "people",
  Security: "key",
  HR: "hr",
  Bank: "bank",
  Health: "health",
  Government: "gov",
  School: "school",
  Suspicious: "suspicious",
};
export const mailCount = (id, what = "counts") =>
  app.state.rows.reduce((n, r) => n + (r.group === GROUP.SPAM ? 0 : (r[what][id] ?? 0)), 0);
