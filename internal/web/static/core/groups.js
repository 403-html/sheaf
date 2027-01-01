import { GROUPS, bare } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { look } from "./look.js";
import { app, count, sum } from "./state.js";

export const groupName = (group) => GROUPS[group] && tr("group-" + GROUPS[group]);
export const inGroup = (group) => (row) => row.group === group && !row.mine && (!row.ours || look().ours); // own sent mail in a folder is no person
export const placeName = (row) => {
  if (row.mine) return tr("role-sent");
  return row.group === GROUP.PROTECTED && row.reasons.length === 1 ? kindName(row.reasons[0]) : groupName(row.group);
};
// The protected groups: built in, or made by the user. The user can change their names and icons.
export const guarded = () =>
  orderOf(
    "kinds",
    app.state.builtins.map((rule) => rule.name).filter((name) => !["People", "Suspicious", "Starred"].includes(name)),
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
  return [...own.filter((id) => all.includes(id)), ...all.filter((id) => !own.includes(id))];
}
export const isOwn = (key) => /^own\d+$/.test(key);
export const groupRules = () => app.state.builtins.filter((rule) => rule.name !== "Starred"); // that one is a switch in Settings
export const ruleOf = (key) => app.state.builtins.find((rule) => rule.name === key);
export const kindName = (key) => ruleOf(key)?.title || (isOwn(key) ? tr("group-protected") : tr("kind-" + key));
export const kindIcon = (key) => ruleOf(key)?.icon || BUILTIN[key] || "tag";
export const ofKind = (key) =>
  app.state.rows.filter((row) => row.group === GROUP.PROTECTED && row.reasons.includes(key) && sum(row.counts));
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
export const roleName = (role) => (role && role !== "spam" && role in ROLES ? tr("role-" + role) : "");
// The latest mail, its title and more: of the chosen account, or of all.
export const here = (row) => (app.account && row.parts?.[app.account]) || row;
export const accName = (id) =>
  id ? (app.state.accounts.find((account) => account.id === id)?.name ?? tr("removed")) : tr("all-accounts");
export const rowOf = (key) => app.state.rows.find((row) => row.key === key);
// These folders are one list for all accounts. They have an own line in the menu.
export const PLACES = ["sent", "drafts", "archive", "trash"];
// Protected mail is never spam. To send it there, move it out of the group first.
export const canSpam = (mails) => mails.some((mail) => mail.group !== GROUP.PROTECTED);
export const targetsOf = () => ["Patterns", "People", "Suspicious", ...guarded()];
// The provider does not let these folders go.
export const stuck = (account, name) =>
  (app.state.prefs["kept:" + account.id] ?? "")
    .split("\n")
    .some((folder) => folder === name || folder.startsWith(name + "/"));
export const ownFolders = (id) =>
  (app.state.accounts.find((account) => account.id === id)?.folders ?? [])
    .filter((folder) => !folder.role)
    .sort((first, second) => first.name.localeCompare(second.name));
export const ownAddr = (addr) =>
  app.state.accounts.some((account) =>
    [account.username, account.fromAddr].some((address) => address?.toLowerCase() === addr.toLowerCase()),
  );
// Mail servers can read these signs as "a folder in a folder".
export const splits = (name) => /[/\\]/.test(name);
export const isGmail = (account) => account.host === "imap.gmail.com";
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
      .filter((account) => !app.account || account.id === app.account)
      .map((account) => (account.fromName ?? "").trim().split(/\s+/)[0])
      .filter(Boolean),
  );
  return names.size === 1 ? [...names][0] : "";
}
// Lines of the menu that the user can switch off. The groups always stay.
export const MENU = () => [
  ["inbox", "inbox", tr("whole-inbox")],
  ["unread", "unread", tr("unread")],
  ["starred", "star", tr("starred")],
  ...PLACES.map((place) => [place, ROLES[place], roleName(place)]),
  ["unsub", "leave", tr("unsubscribe")],
  ["folders", "folder", tr("folders")],
];
export const off = (line) => look().off.includes(line);
// Why a rule does not move this mail.
const lockText = (row) =>
  tr("locked", { n: here(row).locked, kinds: row.locks.map(kindName).join(", ") }) +
  (row.lockedBy?.length ? ` (${row.lockedBy.map(srv).join(", ")})` : "");
export const lockOf = (row) =>
  here(row).locked > 0 &&
  el("span", { class: "lock", role: "img", "aria-label": lockText(row), "data-tip": lockText(row) }, icon("protected"));
// Spam that a rule or the user put there stays out of sight until the switch is on.
export const ourSpam = () =>
  count(
    app.state.rows.filter((row) => row.group === GROUP.SPAM && row.ours),
    "counts",
  );
export const nameOf = (address) =>
  ownAddr(bare(address)) ? tr("me") : address.replace(/\s*<[^>]*>$/, "").replace(/^"|"$/g, "") || bare(address);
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
  app.state.rows.reduce((total, row) => total + (row.group === GROUP.SPAM ? 0 : (row[what][id] ?? 0)), 0);
