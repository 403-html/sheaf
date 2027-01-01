import { GROUPS, pageOf, when } from "../base/format.js";
import { num, srv, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, lit, pattern, toast, twoLines, wordsOf } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import {
  PLACES,
  ROLES,
  groupName,
  groupOrder,
  guarded,
  kindIcon,
  kindName,
  placeName,
  roleName,
  rowOf,
  ruleOf,
} from "../core/groups.js";
import { showPage } from "../core/load.js";
import { pref } from "../core/look.js";
import { hasPlace, inSpam, parse, searchBox, shown } from "../core/route.js";
import { $, app, page, selected, sum } from "../core/state.js";

const LONGEST = 100; // letters of a search that the app remembers
const SOME = 3; // results of each kind, then a line leads to all
const TYPE_WAIT = 120; // milliseconds

const found = $("#found");
let typing;
let asked = 0;
let picks = [];
let pick = -1;
const hideFound = () => {
  clearTimeout(typing);
  asked++;
  found.hidden = true;
  picks = [];
  pick = -1;
  searchBox.setAttribute("aria-expanded", "false");
  searchBox.removeAttribute("aria-activedescendant");
};
export function search(mode) {
  const { kind } = parse();
  app.query = searchBox.value.trim();
  app.seek = mode ?? "";
  app.seekSorts = {};
  remember(app.query);
  hideFound();
  selected.clear();
  // "All" means all: a folder, a label or a settings page is not the place for it.
  if (app.query && (mode ? !["g", "inbox"].includes(kind) : ["rules", "log", "settings"].includes(kind)))
    location.hash = "inbox";
  else showPage();
}
function markPick(i, still) {
  pick = i;
  [...found.querySelectorAll(".opt")].forEach((line, index) => {
    line.setAttribute("aria-selected", String(index === i));
    if (index === i) {
      if (!still) line.scrollIntoView({ block: "nearest" });
      searchBox.setAttribute("aria-activedescendant", line.id);
    }
  });
  if (i < 0) searchBox.removeAttribute("aria-activedescendant");
}
// The last searches. They stay on this computer.
const RECENT = 6;
const recent = () => {
  try {
    return JSON.parse(app.state.prefs.recent || "[]");
  } catch {
    return [];
  }
};
const remember = (text) => {
  if (text.length > 1 && text.length < LONGEST)
    pref(
      "recent",
      JSON.stringify(
        [text, ...recent().filter((other) => other.toLowerCase() !== text.toLowerCase())].slice(0, RECENT),
      ),
    );
};
// The pages and groups that a search can go to.
const pages = () => [
  ...groupOrder().map((group) => [pageOf(group), GROUPS[group], groupName(group)]),
  ...guarded()
    .filter((key) => !ruleOf(key).off)
    .map((key) => [pageOf(GROUP.PROTECTED, key), kindIcon(key), kindName(key)]),
  ["inbox", "inbox", tr("whole-inbox")],
  ["unread", "unread", tr("unread")],
  ["starred", "star", tr("starred")],
  ...PLACES.filter(hasPlace).map((place) => [place, ROLES[place], roleName(place)]),
  ["rules", "rules", tr("rules")],
  ["log", "log", tr("undo-log")],
  ["settings/accounts", "accounts", tr("settings")],
];
// One line that the arrow keys can choose.
function option(cls, run, ...kids) {
  const i = picks.push(run) - 1;
  return el(
    "div",
    {
      class: "opt " + cls,
      id: "opt" + i,
      role: "option",
      "aria-selected": "false",
      onclick: run,
      onpointermove: () => pick !== i && markPick(i, true),
    },
    kids,
  );
}
const part = (name, end) => el("div", { class: "part", role: "presentation" }, el("span", {}, name), end);
function show(...kids) {
  const keys = { "↑↓": "find-choose", Enter: "find-open", Esc: "close" };
  const hints = Object.entries(keys).map(([key, label]) => el("span", {}, el("kbd", {}, key), tr(label)));
  found.replaceChildren(
    el("div", { class: "results" }, kids),
    el("div", { class: "hints", "aria-hidden": "true" }, hints),
  );
  found.hidden = false;
  pick = -1;
  searchBox.setAttribute("aria-expanded", "true");
  searchBox.removeAttribute("aria-activedescendant");
}
async function offer() {
  const text = searchBox.value.trim();
  const id = ++asked;
  if (!app.state?.accounts.length) return hideFound();
  if (!text) return offerRecent();
  try {
    const answer = await api("mails?" + paramsOf(text));
    if (id === asked) offerFound(text, answer);
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
}
const paramsOf = (text) =>
  new URLSearchParams({
    q: text,
    near: "",
    limit: 5,
    ...(app.account && { account: app.account }),
    ...(inSpam() && { group: GROUP.SPAM }),
  });
function offerRecent() {
  const old = recent();
  if (!old.length) return hideFound();
  picks = [];
  const forget = () => {
    pref("recent", "[]");
    hideFound();
  };
  show(
    part(tr("find-recent"), el("button", { type: "button", class: "link", onclick: forget }, tr("find-forget"))),
    ...old.map(recentLine),
  );
}
function recentLine(query) {
  const again = () => {
    searchBox.value = query;
    search();
  };
  const remove = (event) => {
    event.stopPropagation();
    pref("recent", JSON.stringify(recent().filter((other) => other !== query)));
    offer();
  };
  return option(
    "one",
    again,
    icon("log"),
    el("span", { class: "cut" }, query),
    iconBtn("close", tr("find-remove", { q: query }), remove),
  );
}
// Pages, groups and mails come first, then mails that are only similar.
function offerFound(text, answer) {
  picks = [];
  const words = [...wordsOf(text), ...(answer.lit ?? [])];
  const mark = (shownText) => lit(shownText, words);
  const to = pagesFor(text).map((target) => pageLine(target, mark));
  const exact = answer.near
    ? []
    : [...partOf("groups", groupLines(text, answer, mark)), ...mailPart(text, answer, mark)];
  const similar = partOf("find-similar", similarLines(text, answer, mark));
  const isEmpty = !to.length && !exact.length && !similar.length;
  show(
    ...partOf("find-go", to),
    ...exact,
    ...similar,
    isEmpty && el("div", { class: "none", role: "presentation" }, icon("search"), tr("search-none")),
    text.length > 2 &&
      !inSpam() &&
      option("more-of last", () => search("mails"), icon("read"), el("span", { class: "cut" }, tr("find-inside"))),
  );
}
function mailPart(text, { items, total }, mark) {
  const lines = items.map((mail) => mailLine(text, mail, mark));
  if (total > items.length) lines.push(allLine("mails", tr("all-mails"), total));
  return partOf("mails", lines);
}
function similarLines(text, answer, mark) {
  const lines = (answer.near ? answer.items : (answer.similar ?? [])).map((mail) => mailLine(text, mail, mark));
  if (answer.near && lines.length && answer.total > lines.length)
    lines.push(allLine("mails", tr("find-all-similar"), answer.total));
  return lines;
}
const partOf = (name, lines) => (lines.length ? [part(tr(name)), ...lines] : []);
function pagesFor(text) {
  const typed = wordsOf(text).join(" ");
  const isFor = (name) =>
    wordsOf(name).join(" ").startsWith(typed) ||
    (typed.length > 2 && wordsOf(name).some((word) => word.startsWith(typed)));
  return pages()
    .filter(([, , name]) => isFor(name))
    .slice(0, SOME);
}
function goThere(target) {
  searchBox.value = app.query = app.seek = "";
  hideFound();
  searchBox.blur(); // the keys work on the list again
  const address = encodeURIComponent(target);
  if (location.hash === "#" + address) showPage();
  else location.hash = address;
}
function pageLine([hash, mark1, name], mark) {
  return option("one", () => goThere(hash), icon(mark1), el("span", { class: "cut" }, mark(name)));
}
const allLine = (mode, title, total) =>
  option(
    "more-of",
    () => search(mode),
    icon("search"),
    el("span", { class: "cut" }, title),
    el("span", { class: "num" }, num(total)),
  );
const placeChip = (row) => chip(placeName(row), row.group === GROUP.SUSPICIOUS ? "red" : "grey");
function groupLines(text, { keys, total }, mark) {
  if (!total) return [];
  const rows = app.state.rows
    .filter((row) => keys?.[row.key] && sum(row.counts))
    .sort((first, second) => keys[first.key] - keys[second.key]);
  const lines = rows.slice(0, SOME).map((row) =>
    option(
      "",
      () => {
        remember(text);
        goThere("key/" + row.key);
      },
      avatar(row.name, row.sender),
      twoLines(mark(row.name || shown(row)), row.pattern ? pattern(row.pattern, row.holes) : mark(shown(row))),
      el("span", { class: "end" }, placeChip(row), el("span", { class: "num" }, num(sum(row.counts)))),
    ),
  );
  return rows.length > SOME ? [...lines, allLine("groups", tr("all-groups"), rows.length)] : lines;
}
function mailLine(text, mail, mark) {
  const open = () => {
    remember(text);
    hideFound();
    searchBox.blur();
    page.open(mail);
  };
  return option(
    "",
    open,
    avatar(mail.name, mail.addr),
    twoLines(mark(mail.subject) || tr("no-subject"), mark(mail.name || mail.addr)),
    el(
      "span",
      { class: "end" },
      mail.group < GROUP.OTHER && placeChip(rowOf(mail.key) ?? { group: mail.group, reasons: [] }),
      el("span", { class: "when num" }, when(mail.date)),
    ),
  );
}
searchBox.addEventListener("input", () => {
  clearTimeout(typing);
  if (!searchBox.value.trim()) {
    if (app.query) search();
    return offer();
  }
  typing = setTimeout(offer, TYPE_WAIT);
});
searchBox.addEventListener("focus", () => {
  if (!searchBox.value.trim() || searchBox.value.trim() !== app.query) offer();
});
searchBox.addEventListener("click", () => {
  if (found.hidden) offer();
});
searchBox.addEventListener("blur", hideFound);
found.addEventListener("pointerdown", (event) => event.preventDefault()); // the box keeps the focus
searchBox.addEventListener("keydown", (event) => {
  if (event.isComposing) return;
  if (event.key === "Enter") {
    event.preventDefault();
    return pick >= 0 ? picks[pick]() : search();
  }
  if (event.key === "Escape" && !found.hidden) {
    event.preventDefault();
    event.stopPropagation();
    return hideFound();
  }
  if ((event.key === "ArrowDown" || event.key === "ArrowUp") && picks.length) {
    event.preventDefault();
    const before = pick <= 0 ? picks.length - 1 : pick - 1;
    markPick(event.key === "ArrowDown" ? (pick + 1) % picks.length : before);
  } else if (event.key === "ArrowDown") offer();
});
