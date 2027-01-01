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
import { go } from "../core/load.js";
import { pref } from "../core/look.js";
import { hasPlace, inSpam, parse, q, shown } from "../core/route.js";
import { $, app, page, selected, sum } from "../core/state.js";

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
  q.setAttribute("aria-expanded", "false");
  q.removeAttribute("aria-activedescendant");
};
export function search(mode) {
  const { kind } = parse();
  app.query = q.value.trim();
  app.seek = mode ?? "";
  app.seekSorts = {};
  remember(app.query);
  hideFound();
  selected.clear();
  // "All" means all: a folder, a label or a settings page is not the place for it.
  if (app.query && (mode ? !["g", "inbox"].includes(kind) : ["rules", "log", "settings"].includes(kind)))
    location.hash = "inbox";
  else go();
}
function markPick(i, still) {
  pick = i;
  [...found.querySelectorAll(".opt")].forEach((o, n) => {
    o.setAttribute("aria-selected", String(n === i));
    if (n === i) {
      if (!still) o.scrollIntoView({ block: "nearest" });
      q.setAttribute("aria-activedescendant", o.id);
    }
  });
  if (i < 0) q.removeAttribute("aria-activedescendant");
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
  if (text.length > 1 && text.length < 100)
    pref(
      "recent",
      JSON.stringify([text, ...recent().filter((x) => x.toLowerCase() !== text.toLowerCase())].slice(0, RECENT)),
    );
};
// The pages and groups that a search can go to.
const pages = () => [
  ...groupOrder().map((g) => [pageOf(g), GROUPS[g], groupName(g)]),
  ...guarded()
    .filter((k) => !ruleOf(k).off)
    .map((k) => [pageOf(GROUP.PROTECTED, k), kindIcon(k), kindName(k)]),
  ["inbox", "inbox", tr("whole-inbox")],
  ["unread", "unread", tr("unread")],
  ["starred", "star", tr("starred")],
  ...PLACES.filter(hasPlace).map((p) => [p, ROLES[p], roleName(p)]),
  ["rules", "rules", tr("rules")],
  ["log", "log", tr("undo-log")],
  ["settings/accounts", "accounts", tr("settings")],
];
async function offer() {
  const text = q.value.trim();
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
        ].map(([k, t]) => el("span", {}, el("kbd", {}, k), tr(t))),
      ),
    );
    found.hidden = false;
    pick = -1;
    q.setAttribute("aria-expanded", "true");
    q.removeAttribute("aria-activedescendant");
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
      ...old.map((x) =>
        opt(
          "one",
          () => {
            q.value = x;
            search();
          },
          icon("log"),
          el("span", { class: "cut" }, x),
          iconBtn("close", tr("find-remove", { q: x }), (e) => {
            e.stopPropagation();
            pref("recent", JSON.stringify(recent().filter((y) => y !== x)));
            offer();
          }),
        ),
      ),
    );
  }
  let p;
  try {
    p = await api(
      "mails?" +
        new URLSearchParams({
          q: text,
          near: "",
          limit: 5,
          ...(app.account && { account: app.account }),
          ...(inSpam() && { group: GROUP.SPAM }),
        }),
    );
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  if (id !== asked) return;
  picks = [];
  const words = [...wordsOf(text), ...(p.lit ?? [])];
  const mark = (x) => lit(x, words);
  const typed = wordsOf(text).join(" ");
  const rows = app.state.rows
    .filter((r) => p.keys?.[r.key] && sum(r.counts))
    .sort((a, b) => p.keys[a.key] - p.keys[b.key]);
  const all = (mode, text, n) =>
    opt(
      "more-of",
      () => search(mode),
      icon("search"),
      el("span", { class: "cut" }, text),
      el("span", { class: "num" }, num(n)),
    );
  const openGroup = (r) => {
    remember(text);
    q.value = app.query = app.seek = "";
    hideFound();
    const to = encodeURIComponent("key/" + r.key);
    if (location.hash === "#" + to) go();
    else location.hash = to;
  };
  const mail = (m) =>
    opt(
      "",
      () => {
        remember(text);
        hideFound();
        q.blur();
        page.open(m);
      },
      avatar(m.name, m.addr),
      twoLines(mark(m.subject) || tr("no-subject"), mark(m.name || m.addr)),
      el(
        "span",
        { class: "end" },
        m.group < GROUP.OTHER &&
          chip(
            placeName(rowOf(m.key) ?? { group: m.group, reasons: [] }),
            m.group === GROUP.SUSPICIOUS ? "red" : "grey",
          ),
        el("span", { class: "when num" }, when(m.date)),
      ),
    );
  const to = pages()
    .filter(
      ([, , name]) =>
        wordsOf(name).join(" ").startsWith(typed) ||
        (typed.length > 2 && wordsOf(name).some((w) => w.startsWith(typed))),
    )
    .slice(0, 3);
  const some = p.total > 0;
  const similar = p.near ? p.items : (p.similar ?? []);
  show(
    ...[
      to.length && [
        part(tr("find-go")),
        ...to.map(([hash, mark1, name]) =>
          opt(
            "one",
            () => {
              q.value = app.query = app.seek = "";
              hideFound();
              q.blur();
              const h = encodeURIComponent(hash);
              if (location.hash === "#" + h) go();
              else location.hash = h;
            },
            icon(mark1),
            el("span", { class: "cut" }, mark(name)),
          ),
        ),
      ],
      some &&
        rows.length &&
        !p.near && [
          part(tr("groups")),
          ...rows
            .slice(0, 3)
            .map((r) =>
              opt(
                "",
                () => openGroup(r),
                avatar(r.name, r.sender),
                twoLines(mark(r.name || shown(r)), r.pattern ? pattern(r.pattern, r.holes) : mark(shown(r))),
                el(
                  "span",
                  { class: "end" },
                  chip(placeName(r), r.group === GROUP.SUSPICIOUS ? "red" : "grey"),
                  el("span", { class: "num" }, num(sum(r.counts))),
                ),
              ),
            ),
          rows.length > 3 && all("groups", tr("all-groups"), rows.length),
        ],
      some &&
        !p.near && [
          part(tr("mails")),
          ...p.items.map(mail),
          p.total > p.items.length && all("mails", tr("all-mails"), p.total),
        ],
      similar.length && [
        part(tr("find-similar")),
        ...similar.map(mail),
        p.near && p.total > p.items.length && all("mails", tr("find-all-similar"), p.total),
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
q.addEventListener("input", () => {
  clearTimeout(typing);
  if (!q.value.trim()) {
    if (app.query) search();
    return offer();
  }
  typing = setTimeout(offer, 120);
});
q.addEventListener("focus", () => {
  if (!q.value.trim() || q.value.trim() !== app.query) offer();
});
q.addEventListener("click", () => {
  if (found.hidden) offer();
});
q.addEventListener("blur", hideFound);
found.addEventListener("pointerdown", (e) => e.preventDefault()); // the box keeps the focus
q.addEventListener("keydown", (e) => {
  if (e.isComposing) return;
  if (e.key === "Enter") {
    e.preventDefault();
    return pick >= 0 ? picks[pick]() : search();
  }
  if (e.key === "Escape" && !found.hidden) {
    e.preventDefault();
    e.stopPropagation();
    return hideFound();
  }
  if ((e.key === "ArrowDown" || e.key === "ArrowUp") && picks.length) {
    e.preventDefault();
    markPick(e.key === "ArrowDown" ? (pick + 1) % picks.length : pick <= 0 ? picks.length - 1 : pick - 1);
  } else if (e.key === "ArrowDown") offer();
});
