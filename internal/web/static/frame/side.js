import { GROUPS, pageOf } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { avatar, brand, context, el, icon, iconBtn } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { arrow, freshIn } from "../core/fresh.js";
import {
  PLACES,
  ROLES,
  groupName,
  groupOrder,
  guarded,
  inGroup,
  kindIcon,
  kindName,
  ofKind,
  off,
  ourSpam,
  roleName,
  ruleOf,
} from "../core/groups.js";
import { pref } from "../core/look.js";
import { folder, hasPlace, parse } from "../core/route.js";
import { $, app, count, page } from "../core/state.js";
import { signal, tellFresh } from "../core/tell.js";
import { hintSoon } from "./hints.js";
import { viewMenu } from "./menus.js";
import { tool } from "./status.js";

const openTrees = new Set();
const totalOf = (counts) => Object.values(counts).reduce((one, two) => one + two, 0);
export function renderSide() {
  hintSoon();
  const inbox = app.state.rows.filter((row) => row.group !== GROUP.SPAM);
  const top = $("#side").scrollTop;
  $("#side").replaceChildren(
    ...groupOrder().flatMap(groupLinks).filter(Boolean),
    el("div", { class: "sep" }),
    ...viewLinks(inbox).filter(Boolean),
    folderTree(),
  );
  $("#side").scrollTop = top;
  page.renderMe((id) =>
    num(inbox.reduce((total, row) => total + (id ? (row.counts[id] ?? 0) : totalOf(row.counts)), 0)),
  );
}
// A line of the menu. "came" is the number of mails since the last visit.
function link(to, mark, text, { total, isNew, came = 0 } = {}) {
  const hasZero = to.startsWith(pageOf(GROUP.PROTECTED)); // Protected and its groups stay in the menu with a 0
  return el(
    "a",
    {
      class: "nav",
      oncontextmenu: (event) => context(event, () => viewMenu(to)),
      href: "#" + encodeURIComponent(to),
      "aria-current": parse().h === to ? "page" : null,
      "aria-label": came ? `${text}, ${tr("arrived", { n: came })}` : text,
      title: text,
    },
    typeof mark === "string" ? icon(mark) : mark,
    el("span", { class: "name" }, text),
    arrow(came) || null,
    (total || hasZero) && el("span", { class: "num" + (isNew ? " new" : "") }, num(total)),
  );
}
function groupLinks(group) {
  const rows = app.state.rows.filter(inGroup(group));
  const total = count(rows, "counts");
  const isSpam = group === GROUP.SPAM;
  const stays = [GROUP.PATTERNS, GROUP.PROTECTED].includes(group) || (isSpam && ourSpam());
  if (!total && !stays) return [];
  const line = link(pageOf(group), GROUPS[group], groupName(group), { total, came: isSpam ? 0 : freshIn(rows) });
  if (group !== GROUP.PROTECTED) return [line];
  const canFold = total || guarded().some((key) => !ruleOf(key).off);
  return [canFold ? foldRow(line) : line, ...(kindsOpen() ? guarded().map(kindLink) : [])];
}
function kindLink(key) {
  const rows = ofKind(key);
  const total = count(rows, "counts");
  if (!total && ruleOf(key).off) return null;
  const line = link(pageOf(GROUP.PROTECTED, key), kindIcon(key), kindName(key), { total, came: freshIn(rows) });
  return el("div", { class: "kind" }, line);
}
const viewLinks = (inbox) => [
  !off("inbox") && link("inbox", "inbox", tr("whole-inbox"), { total: count(inbox, "counts") }),
  !off("unread") && link("unread", "unread", tr("unread"), { total: count(inbox, "unread"), isNew: true }),
  !off("starred") && link("starred", "star", tr("starred"), { total: count(inbox, "starred") }),
  ...PLACES.map((place) => !off(place) && hasPlace(place) && link(place, ROLES[place], roleName(place))),
  !off("unsub") &&
    app.state.unsubs > 0 &&
    link("unsub", "leave", tr("unsubscribe"), { total: app.account ? 0 : app.state.unsubs }),
];
// The kinds below "Protected" fold away. The page of a kind keeps them open.
const kindsOpen = () => app.state.prefs.kinds !== "0" || !!parse().sub;
function foldRow(row) {
  const open = kindsOpen();
  const name = row.title;
  const turn = iconBtn(
    "go",
    tr(open ? "kinds-hide" : "kinds-show"),
    () => {
      if (open && parse().sub) location.hash = encodeURIComponent(pageOf(GROUP.PROTECTED));
      pref("kinds", open ? "0" : "1");
      renderSide();
      $("#side .foldrow .ib")?.focus();
    },
    { class: open ? "down" : "", "aria-expanded": String(open) },
  );
  // The hidden copy of the name puts the arrow next to it.
  return el(
    "div",
    { class: "foldrow" },
    row,
    el("div", { class: "over" }, el("span", { "aria-hidden": "true" }, name), turn),
  );
}
// The folders of the provider. They stay closed, so they do not mix with our groups.
function folderTree() {
  if (off("folders")) return "";
  const mine = app.state.accounts
    .filter((account) => !app.account || account.id === app.account)
    .map((account) => tree(account))
    .filter(Boolean);
  if (!mine.length) return "";
  const open = app.state.prefs.folders === "1";
  const toggle = el(
    "details",
    { class: "folders-all" },
    el(
      "summary",
      { class: "nav", title: tr("folders") },
      icon("folder"),
      el("span", { class: "name" }, tr("folders")),
      icon("go", "turn"),
    ),
    mine,
  );
  toggle.open = open || !!folder()?.name;
  toggle.querySelector("summary").addEventListener("click", () => pref("folders", toggle.open ? "" : "1")); // the click comes before the change
  toggle.addEventListener("toggle", () => {
    if (toggle.open && toggle.contains(document.activeElement))
      (mine[0].querySelector(".nav") ?? toggle).scrollIntoView({ block: "center" });
  });
  return toggle;
}
// Folders only show how the mail server looks. All work happens in groups.
function tree(account) {
  const links = account.folders
    .filter((entry) => entry.name && !PLACES.includes(entry.role))
    .sort(
      (first, second) => (second.role === "spam") - (first.role === "spam") || first.name.localeCompare(second.name),
    )
    .map((entry) =>
      el("div", { class: "own" }, link(`f/${account.id}/${entry.name}`, ROLES[entry.role] ?? "folder", entry.name)),
    );
  if (!links.length) return null;
  if (app.account || app.state.accounts.length === 1) return el("div", { class: "tree" }, links);
  const toggle = el(
    "details",
    {
      class: "tree",
      ontoggle: () => {
        if (toggle.open) openTrees.add(account.id);
        else openTrees.delete(account.id);
      },
    },
    el(
      "summary",
      { class: "nav", title: account.name },
      avatar(account.name, account.name),
      el("span", { class: "name" }, account.name),
      icon("go", "turn"),
    ),
    links,
  );
  toggle.open = openTrees.has(account.id) || folder()?.account === account.id;
  return toggle;
}
export function renderTop() {
  $("#new").replaceChildren(
    brand(),
    el(
      "button",
      {
        type: "button",
        class: "btn",
        "aria-label": tr("write"),
        title: `${tr("write")} (c)`,
        disabled: !app.state?.accounts.length,
        onclick: () => page.write(),
      },
      icon("write"),
      el("span", {}, tr("write")),
    ),
  );
  $("#foot").replaceChildren(tool("rules", "rules", "rules", true), tool("log", "log", "undo-log", true));
  if (!app.busy && !app.scanning) app.doing = "";
  if (signal.parentNode !== $("#scan")) $("#scan").replaceChildren(signal);
  if (app.state) tellFresh();
}
