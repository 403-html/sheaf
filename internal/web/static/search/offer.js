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
  [...found.querySelectorAll(".opt")].forEach((option, index) => {
    option.setAttribute("aria-selected", String(index === i));
    if (index === i) {
      if (!still) option.scrollIntoView({ block: "nearest" });
      searchBox.setAttribute("aria-activedescendant", option.id);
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
async function offer() {
  const text = searchBox.value.trim();
  const id = ++asked;
  if (!app.state?.accounts.length) return hideFound();
  picks = [];
  const opt = (cls, run, ...kids) => {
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
  };
  const part = (name, end) => el("div", { class: "part", role: "presentation" }, el("span", {}, name), end);
  const show = (...kids) => {
    found.replaceChildren(
      el("div", { class: "results" }, kids),
      el(
        "div",
        { class: "hints", "aria-hidden": "true" },
        [
          ["↑↓", "find-choose"],
          ["Enter", "find-open"],
          ["Esc", "close"],
        ].map(([key, label]) => el("span", {}, el("kbd", {}, key), tr(label))),
      ),
    );
    found.hidden = false;
    pick = -1;
    searchBox.setAttribute("aria-expanded", "true");
    searchBox.removeAttribute("aria-activedescendant");
  };
  if (!text) {
    const old = recent();
    if (!old.length) return hideFound();
    return show(
      part(
        tr("find-recent"),
        el(
          "button",
          {
            type: "button",
            class: "link",
            onclick: () => {
              pref("recent", "[]");
              hideFound();
            },
          },
          tr("find-forget"),
        ),
      ),
      ...old.map((query) =>
        opt(
          "one",
          () => {
            searchBox.value = query;
            search();
          },
          icon("log"),
          el("span", { class: "cut" }, query),
          iconBtn("close", tr("find-remove", { q: query }), (event) => {
            event.stopPropagation();
            pref("recent", JSON.stringify(recent().filter((other) => other !== query)));
            offer();
          }),
        ),
      ),
    );
  }
  let people;
  try {
    people = await api(
      "mails?" +
        new URLSearchParams({
          q: text,
          near: "",
          limit: 5,
          ...(app.account && { account: app.account }),
          ...(inSpam() && { group: GROUP.SPAM }),
        }),
    );
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  if (id !== asked) return;
  picks = [];
  const words = [...wordsOf(text), ...(people.lit ?? [])];
  const mark = (shownText) => lit(shownText, words);
  const typed = wordsOf(text).join(" ");
  const rows = app.state.rows
    .filter((row) => people.keys?.[row.key] && sum(row.counts))
    .sort((first, second) => people.keys[first.key] - people.keys[second.key]);
  const all = (mode, title, total) =>
    opt(
      "more-of",
      () => search(mode),
      icon("search"),
      el("span", { class: "cut" }, title),
      el("span", { class: "num" }, num(total)),
    );
  const openGroup = (row) => {
    remember(text);
    searchBox.value = app.query = app.seek = "";
    hideFound();
    const to = encodeURIComponent("key/" + row.key);
    if (location.hash === "#" + to) showPage();
    else location.hash = to;
  };
  const mail = (hit) =>
    opt(
      "",
      () => {
        remember(text);
        hideFound();
        searchBox.blur();
        page.open(hit);
      },
      avatar(hit.name, hit.addr),
      twoLines(mark(hit.subject) || tr("no-subject"), mark(hit.name || hit.addr)),
      el(
        "span",
        { class: "end" },
        hit.group < GROUP.OTHER &&
          chip(
            placeName(rowOf(hit.key) ?? { group: hit.group, reasons: [] }),
            hit.group === GROUP.SUSPICIOUS ? "red" : "grey",
          ),
        el("span", { class: "when num" }, when(hit.date)),
      ),
    );
  const to = pages()
    .filter(
      ([, , name]) =>
        wordsOf(name).join(" ").startsWith(typed) ||
        (typed.length > 2 && wordsOf(name).some((word) => word.startsWith(typed))),
    )
    .slice(0, SOME);
  const some = people.total > 0;
  const similar = people.near ? people.items : (people.similar ?? []);
  show(
    ...[
      to.length && [
        part(tr("find-go")),
        ...to.map(([hash, mark1, name]) =>
          opt(
            "one",
            () => {
              searchBox.value = app.query = app.seek = "";
              hideFound();
              searchBox.blur();
              const address = encodeURIComponent(hash);
              if (location.hash === "#" + address) showPage();
              else location.hash = address;
            },
            icon(mark1),
            el("span", { class: "cut" }, mark(name)),
          ),
        ),
      ],
      some &&
        rows.length &&
        !people.near && [
          part(tr("groups")),
          ...rows
            .slice(0, SOME)
            .map((row) =>
              opt(
                "",
                () => openGroup(row),
                avatar(row.name, row.sender),
                twoLines(
                  mark(row.name || shown(row)),
                  row.pattern ? pattern(row.pattern, row.holes) : mark(shown(row)),
                ),
                el(
                  "span",
                  { class: "end" },
                  chip(placeName(row), row.group === GROUP.SUSPICIOUS ? "red" : "grey"),
                  el("span", { class: "num" }, num(sum(row.counts))),
                ),
              ),
            ),
          rows.length > SOME && all("groups", tr("all-groups"), rows.length),
        ],
      some &&
        !people.near && [
          part(tr("mails")),
          ...people.items.map(mail),
          people.total > people.items.length && all("mails", tr("all-mails"), people.total),
        ],
      similar.length && [
        part(tr("find-similar")),
        ...similar.map(mail),
        people.near && people.total > people.items.length && all("mails", tr("find-all-similar"), people.total),
      ],
      !to.length &&
        !some &&
        !similar.length &&
        el("div", { class: "none", role: "presentation" }, icon("search"), tr("search-none")),
      text.length > 2 &&
        !inSpam() &&
        opt("more-of last", () => search("mails"), icon("read"), el("span", { class: "cut" }, tr("find-inside"))),
    ]
      .flat(2)
      .filter(Boolean),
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
