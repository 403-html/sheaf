import { LANGS, locale, num, setLang, srv, tr } from "./l10n.js";
import {
  brand,
  actions,
  context,
  el,
  icon,
  iconBtn,
  avatar,
  chip,
  tick,
  empty,
  skeleton,
  note,
  menu,
  select,
  toggle,
  tokens,
  table,
  tabs,
  choice,
  parts,
  pattern,
  hole,
  OTHERS,
  twoLines,
  toast,
  toastBox,
  lit,
  wordsOf,
} from "./ui.js";
import { closed, help } from "./help.js";
import { GROUP } from "./values.js";
const $ = (s) => document.querySelector(s);

const GROUPS = {
  [GROUP.PATTERNS]: "patterns",
  [GROUP.PEOPLE]: "people",
  [GROUP.PROTECTED]: "protected",
  [GROUP.SUSPICIOUS]: "suspicious",
  [GROUP.MIXED]: "mixed",
  [GROUP.SINGLE]: "single",
  [GROUP.SPAM]: "spam", // icon and text
};
// The address of a group in the page. A kind is a part of Protected.
const pageOf = (group, kind) => `g/${group}${kind ? "/" + kind : ""}`;
const groupName = (g) => GROUPS[g] && tr("group-" + GROUPS[g]);
const inGroup = (g) => (r) => r.group === g && !r.mine && (!r.ours || look().ours); // own sent mail in a folder is no person
const placeName = (r) =>
  r.mine
    ? tr("role-sent")
    : r.group === GROUP.PROTECTED && r.reasons.length === 1
      ? kindName(r.reasons[0])
      : groupName(r.group);
// The protected groups: built in, or made by the user. The user can change their names and icons.
const guarded = () =>
  orderOf(
    "kinds",
    state.builtins.map((b) => b.name).filter((n) => !["People", "Suspicious", "Starred"].includes(n)),
  );
const groupOrder = () => [
  GROUP.PATTERNS,
  ...orderOf("groups", [GROUP.PEOPLE, GROUP.PROTECTED, GROUP.SUSPICIOUS, GROUP.MIXED, GROUP.SINGLE, GROUP.SPAM]),
]; // Patterns is always first
// The user can change the order in Rules. A new group comes last.
function orderOf(list, all) {
  let own = [];
  try {
    own = JSON.parse(state.prefs.order ?? "{}")[list] ?? [];
  } catch {
    /* the usual order */
  }
  return [...own.filter((x) => all.includes(x)), ...all.filter((x) => !own.includes(x))];
}
const isOwn = (k) => /^own\d+$/.test(k);
const groupRules = () => state.builtins.filter((b) => b.name !== "Starred"); // that one is a switch in Settings
const ruleOf = (k) => state.builtins.find((b) => b.name === k);
const kindName = (k) => ruleOf(k)?.title || (isOwn(k) ? tr("group-protected") : tr("kind-" + k));
const kindIcon = (k) => ruleOf(k)?.icon || BUILTIN[k] || "tag";
const ofKind = (k) => state.rows.filter((r) => r.group === GROUP.PROTECTED && r.reasons.includes(k) && sum(r.counts));
const GROUPED = [GROUP.SUSPICIOUS, GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.PEOPLE, GROUP.SPAM]; // shown as rows of groups, the rest as mails
const ACTIONS = {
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
const PAGE = 200;
const REMOTE = 100; // mails per load, from the database and from a mail server
let state = null;
let account = 0;
let busy = 0;
let mails = { items: [], total: 0 };
let current = null;
let cursor = -1;
let query = "";
let seek = "";
let request = 0;
let images = false;
const selected = new Set();
const chosen = new Set(); // mails, and rows of a group list
let maker = null; // the open pattern editor
let pager;
let loading = 0;
let compose = null;
let leaves = [];
const ROLES = { sent: "send", drafts: "drafts", archive: "archive", trash: "remove", spam: "spam", "": "folder" };
// An account can have more than one spam folder, so each keeps its own name.
const roleName = (r) => (r && r !== "spam" && r in ROLES ? tr("role-" + r) : "");
const openTrees = new Set();

async function api(path, body, signal) {
  const r = await fetch(
    "api/" + path,
    body === undefined
      ? { signal }
      : body instanceof FormData
        ? { method: "POST", body }
        : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  ).catch(() => {
    throw new Error(tr("offline"));
  });
  const text = await r.text();
  let v;
  try {
    v = JSON.parse(text);
  } catch {
    throw new Error(text || r.statusText);
  }
  if (!r.ok) throw new Error(v.error);
  return v;
}
const sum = (o) => (account ? (o[account] ?? 0) : Object.values(o).reduce((a, b) => a + b, 0));
// The latest mail, its title and more: of the chosen account, or of all.
const here = (r) => (account && r.parts?.[account]) || r;
const accName = (id) => (id ? (state.accounts.find((a) => a.id === id)?.name ?? tr("removed")) : tr("all-accounts"));
const count = (rows, k) => rows.reduce((a, r) => a + sum(r[k]), 0);
const when = (t) => {
  const d = new Date(t * 1000);
  const now = new Date();
  if (d.toDateString() === now.toDateString())
    return d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  return d.toLocaleDateString(locale(), {
    day: "numeric",
    month: "short",
    ...(d.getFullYear() !== now.getFullYear() && { year: "2-digit" }),
  });
};
const rowOf = (key) => state.rows.find((r) => r.key === key);

// ---- sorting ----

const SORT = {
  mail: { key: "date" },
  group: { key: "count" },
  protected: { key: "latest" },
  people: { key: "latest" },
  spam: { key: "" },
  unsub: { key: "count" },
  rules: { key: "sender", asc: true },
  log: { key: "when" },
};
let sorts = null;
const sortOf = (list) => {
  if (!sorts)
    try {
      sorts = JSON.parse(state.prefs.sorts ?? "{}");
    } catch {
      sorts = {};
    }
  return sorts[list] ?? SORT[list];
};
const pref = (name, value) => {
  state.prefs[name] = value;
  api("pref", { Name: name, Value: value }).catch(() => {});
};
// A search starts with the best match on top. A click on a header changes only this search.
let seekSorts = {};
const orderOfList = (list) => (query ? (seekSorts[list] ?? { key: "" }) : sortOf(list));
const dataTable = (list, props) =>
  table({
    ...props,
    sort: orderOfList(list),
    onsort: async (by) => {
      if (query) seekSorts[list] = by;
      else {
        sorts[list] = by;
        pref("sorts", JSON.stringify(sorts));
      }
      if (list === "mail") {
        mails = { items: [], total: mails.total };
        try {
          await loadMails();
        } catch (e) {
          toast(srv(e.message), { bad: true });
        }
        cursor = current ? mails.items.findIndex((m) => m.id === current.id) : -1;
      }
      renderList();
      $("#list .scroll").scrollTop = 0;
      document.querySelector(`#list [data-sort="${by.key}"]`)?.focus({ preventScroll: true });
    },
  });
const count1 = (v) => el("span", { class: "num big" }, num(v));

// ---- data ----

// Settings of the layout. Our groups come first, not the list of the provider.
const LOOK = {
  theme: "dark",
  density: "normal",
  size: "normal",
  reader: "beside",
  start: pageOf(GROUP.PATTERNS),
  off: ["archive", "trash", "folders"],
  stars: false,
  quick: false,
  ask: true,
  ours: false,
};
const look = () => {
  try {
    return { ...LOOK, ...JSON.parse(state?.prefs.look ?? "{}") };
  } catch {
    return LOOK;
  }
};
const home = () => look().start;
const wide = () => innerWidth > 1080 && look().reader === "beside"; // the list stays next to the mail
const light = matchMedia("(prefers-color-scheme: light)");
function applyLook() {
  const { theme, density, size, reader } = look();
  Object.assign(document.documentElement.dataset, {
    theme: theme === "system" ? (light.matches ? "light" : "dark") : theme,
    density,
    size,
    reader,
  });
  setSplit(state?.prefs.split);
  arrange();
}
light.addEventListener("change", applyLook);
// The width of the list in percent. Empty means the default.
const split = $("#split");
const panes = $("#panes");
function setSplit(v) {
  v ? panes.style.setProperty("--split", v + "%") : panes.style.removeProperty("--split");
  const now = Math.round(($("#list").offsetWidth / panes.offsetWidth) * 100);
  if (now) split.setAttribute("aria-valuenow", now);
}
const keepSplit = (px) => {
  // the same limits as in the CSS
  const w = panes.offsetWidth;
  const v = ((Math.max(300, Math.min(w - 400, px)) / w) * 100).toFixed(1);
  setSplit(v);
  return v;
};
split.addEventListener("pointerdown", (e) => {
  if (e.button) return;
  e.preventDefault();
  split.setPointerCapture(e.pointerId);
  split.classList.add("on");
  const off = e.clientX - split.offsetLeft;
  let v;
  split.onpointermove = (e) => {
    v = keepSplit(e.clientX - off);
  };
  split.onpointerup = split.onpointercancel = () => {
    split.onpointermove = split.onpointerup = split.onpointercancel = null;
    split.classList.remove("on");
    if (v) pref("split", v);
  };
});
split.addEventListener("dblclick", () => {
  setSplit("");
  pref("split", "");
});
split.addEventListener("keydown", (e) => {
  const step = { ArrowLeft: -24, ArrowRight: 24 }[e.key];
  if (step) {
    e.preventDefault();
    pref("split", keepSplit($("#list").offsetWidth + step));
  }
});
// The open mail and the draft share the space: next to each other, or one above the other.
const desk = $("#desk");
const cut = $("#cut");
const dock = $("#dock");
const SIDES = { left: "right", right: "left", above: "below", below: "above" };
const fits = () => ({ beside: desk.offsetWidth >= 720, stacked: desk.offsetHeight >= 420 });
// Where the mail goes. Without a choice of the user, the space decides.
function sideOf() {
  const { beside, stacked } = fits();
  const p = state?.prefs.place || (desk.offsetWidth >= 900 ? "left" : "above");
  const side = p === "left" || p === "right";
  if (side && !beside) return p === "left" ? "above" : "below";
  if (!side && !stacked && beside) return p === "above" ? "left" : "right";
  return p;
}
const beside = () => {
  if (compose) compose.alone = false;
};
// Shows the panels that have something in them. In a narrow window, a small draft is a bar at the bottom.
function arrange() {
  const mail = !!(current || maker) && !compose?.alone;
  const small = !!compose?.small;
  const is = { open: mail || compose, mail, small, narrow: !wide() };
  for (const [k, on] of Object.entries(is)) panes.classList.toggle(k, !!on);
  $("#read").hidden = !mail;
  $("#draft").hidden = !compose;
  dock.hidden = !small;
  desk.classList.toggle("both", mail && !!compose);
  desk.dataset.place = sideOf();
  setCut(state?.prefs.cut);
  if (small)
    dock.replaceChildren(
      icon("drafts"),
      el("span", { class: "cut" }, compose.subject.trim() || tr("no-subject")),
      el("span", { class: "dim" }, tr("draft-back")),
    );
}
function setCut(v) {
  v ? desk.style.setProperty("--mail", v + "%") : desk.style.removeProperty("--mail");
  cut.setAttribute("aria-valuenow", Math.round(v || 50));
}
const upright = () => ["left", "right"].includes(desk.dataset.place);
const mailSize = () => $("#read")[upright() ? "offsetWidth" : "offsetHeight"];
const keepCut = (px) => {
  // the same limits as in the CSS
  const all = desk[upright() ? "offsetWidth" : "offsetHeight"];
  const [least, rest] = upright() ? [340, 340] : [150, 200];
  const v = ((Math.max(least, Math.min(all - rest, px)) / all) * 100).toFixed(1);
  setCut(v);
  return v;
};
cut.addEventListener("pointerdown", (e) => {
  if (e.button) return;
  e.preventDefault();
  cut.setPointerCapture(e.pointerId);
  cut.classList.add("on");
  const at = (e) => (upright() ? e.clientX : e.clientY);
  const from = at(e);
  const size = mailSize();
  const way = ["left", "above"].includes(desk.dataset.place) ? 1 : -1;
  let v;
  cut.onpointermove = (e) => {
    v = keepCut(size + (at(e) - from) * way);
  };
  cut.onpointerup = cut.onpointercancel = () => {
    cut.onpointermove = cut.onpointerup = cut.onpointercancel = null;
    cut.classList.remove("on");
    if (v) pref("cut", v);
  };
});
cut.addEventListener("dblclick", () => {
  pref("cut", "");
  pref("place", "");
  arrange();
});
cut.addEventListener("keydown", (e) => {
  const step = (upright() ? { ArrowLeft: -24, ArrowRight: 24 } : { ArrowUp: -24, ArrowDown: 24 })[e.key];
  if (step) {
    e.preventDefault();
    pref("cut", keepCut(mailSize() + step * (["left", "above"].includes(desk.dataset.place) ? 1 : -1)));
  }
});
// A handle moves the mail or the draft to another side. The other one takes the space that is left.
const putAt = (pane, side) => {
  pref("place", pane === "read" ? side : SIDES[side]);
  arrange();
};
const sideNow = (pane) => (pane === "read" ? desk.dataset.place : SIDES[desk.dataset.place]);
function mover(pane) {
  const can = () => {
    const { beside, stacked } = fits();
    return Object.keys(SIDES).filter((s) => (s === "left" || s === "right" ? beside : stacked || !beside));
  };
  const down = (e) => {
    if (e.button) return;
    e.preventDefault();
    btn.focus();
    btn.setPointerCapture(e.pointerId);
    let side = "";
    let moved = false;
    const end = (save) => {
      btn.onpointermove = btn.onpointerup = btn.onpointercancel = btn.onlostpointercapture = null;
      document.body.classList.remove("dragging");
      $("#" + pane).classList.remove("lifted");
      delete desk.dataset.drop;
      if (save) putAt(pane, moved ? side : SIDES[sideNow(pane)]); // a click swaps the two
    };
    btn.onpointermove = (m) => {
      if (!moved && Math.hypot(m.clientX - e.clientX, m.clientY - e.clientY) < 6) return;
      moved = true;
      const r = desk.getBoundingClientRect();
      const x = (m.clientX - r.left) / r.width;
      const y = (m.clientY - r.top) / r.height;
      const near = { left: x, right: 1 - x, above: y, below: 1 - y };
      side = can().sort((a, b) => near[a] - near[b])[0];
      document.body.classList.add("dragging");
      $("#" + pane).classList.add("lifted");
      desk.dataset.drop = side;
    };
    btn.onpointerup = () => end(true);
    btn.onpointercancel = btn.onlostpointercapture = () => end(false);
    btn.stop = () => {
      if (!btn.onpointermove) return false;
      end(false);
      return true;
    };
  };
  const key = (e) => {
    if (e.key === "Escape" && btn.stop?.()) {
      e.preventDefault();
      return e.stopPropagation();
    }
    const side =
      e.key === "Enter" || e.key === " "
        ? SIDES[sideNow(pane)]
        : { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "above", ArrowDown: "below" }[e.key];
    if (!side) return;
    e.preventDefault();
    e.stopPropagation();
    if (can().includes(side)) putAt(pane, side);
  };
  const btn = el(
    "button",
    {
      type: "button",
      class: "grip mover",
      "aria-label": tr(pane === "read" ? "mover-mail" : "mover-draft"),
      "data-tip": tr("mover-tip"),
      onpointerdown: down,
      onkeydown: key,
    },
    icon("grip"),
  );
  return btn;
}
// Each view draws its own top bar, so the handle comes after it.
for (const pane of ["read", "draft"])
  new MutationObserver(() => {
    const bar = $(`#${pane} > .bar`);
    if (bar && !bar.querySelector(".mover")) bar.prepend(mover(pane));
  }).observe($("#" + pane), { childList: true });
dock.addEventListener("click", () => {
  compose.small = false;
  arrange();
  $("#draft form").text.focus();
});
new ResizeObserver(() => {
  if (state) arrange();
}).observe(panes);
async function applyLang() {
  await setLang(state.prefs.lang);
  $("#q").placeholder = tr("search");
  $("#q").setAttribute("aria-label", tr("search"));
  wipe.setAttribute("aria-label", tr("search-clear"));
  wipe.dataset.tip = tr("search-clear");
  for (const [id, text] of [
    ["side", "nav-mail"],
    ["list", "list"],
    ["read", "mail"],
    ["split", "split"],
    ["draft", "draft"],
    ["cut", "cut"],
  ])
    $("#" + id).setAttribute("aria-label", tr(text));
  placeHint.step = "";
  split.dataset.tip = tr("split-tip");
  cut.dataset.tip = tr("cut-tip");
  addForm = null;
  $("#read").dataset.stamp = $("#draft").dataset.stamp = "";
}
let cameFrom = ""; // the list that opened the group, for the back button
const parse = () => {
  const h = decodeURIComponent(location.hash.slice(1)) || home();
  if (h === "accounts") return { h: "settings/accounts", kind: "settings", arg: "accounts" };
  const [kind, ...rest] = h.split("/");
  // "g/2/HR" is one kind of the Protected group.
  return kind === "g" ? { h, kind, arg: rest[0], sub: rest[1] ?? "" } : { h, kind, arg: rest.join("/") };
};
function filter() {
  const { kind, arg } = parse();
  const f = new URLSearchParams();
  const all = query && kind === "g" && arg !== "7"; // a search looks in all groups
  if (account) f.set("account", account);
  if (query) f.set("q", query);
  if (kind === "unread" || kind === "starred") f.set(kind, "");
  if (kind === "key") f.set(kind, arg);
  if (kind === "g" && !all) f.set("group", arg);
  return f;
}
// These folders are one list for all accounts. They have an own line in the menu.
const PLACES = ["sent", "drafts", "archive", "trash"];
const folder = () => {
  const { kind, arg } = parse();
  if (PLACES.includes(kind)) return { account, name: "", role: kind, local: false };
  if (kind !== "f") return null;
  const i = arg.indexOf("/");
  const id = Number(arg.slice(0, i));
  const name = arg.slice(i + 1);
  return {
    account: id,
    name,
    local: Boolean(state?.accounts.find((a) => a.id === id)?.folders.find((f) => f.name === name)?.local),
  };
};
const roleIn = (box, id = box?.account) =>
  box && (box.role ?? state.accounts.find((a) => a.id === id)?.folders.find((f) => f.name === box.name)?.role);
// A search finds groups and mails. It starts with what the page had before.
const seeking = () => {
  const { kind } = parse();
  return !query || !showsMails() || folder() || kind === "key" ? "" : seek || (kind === "g" ? "groups" : "mails");
};
const hits = () =>
  state.rows.filter((r) => mails.keys?.[r.key] && sum(r.counts)).sort((a, b) => mails.keys[a.key] - mails.keys[b.key]);
const glow = (text) => (query ? lit(text, [...wordsOf(query), ...(mails.lit ?? [])]) : text);
const looking = () =>
  query && inside.wait && inside.at === insideAt()
    ? el("span", { class: "looking dim cut", role: "status" }, iconSpin(), tr("search-inside"))
    : "";
const iconSpin = () => el("span", { class: "spin" }, icon("scan"));
const nearNote = () => (query && mails.near ? [note("search", tr("search-near", { q: query }), "slim")] : []);
const seekTabs = () =>
  choice(
    tr("search"),
    seeking(),
    [
      ["groups", [tr("groups"), " ", el("span", { class: "dim num" }, num(hits().length))]],
      ["mails", [tr("mails"), " ", el("span", { class: "dim num" }, num(mails.total))]],
    ],
    (v) => {
      seek = v;
      cursor = -1;
      selected.clear();
      renderList();
      $("#list .scroll").scrollTop = 0;
      document.querySelector(`#list [data-value="${v}"]`)?.focus();
    },
  );
const showsMails = () => {
  const { kind, arg } = parse();
  return (
    !["rules", "log", "settings", "unsub"].includes(kind) && !(kind === "g" && GROUPED.includes(Number(arg)) && !query)
  );
};
// The same view as the list, for an action on all of it.
const viewOf = (box) => {
  const f = filter();
  return {
    Account: box?.account ?? account,
    Folder: box?.name ?? "",
    Group: Number(f.get("group") ?? 0),
    Key: f.get("key") ?? "",
    Query: query,
    Starred: f.has("starred"),
  };
};
async function loadMails(more) {
  // A full load already brings the newest list.
  if (more && loading) return;
  if (!more) loading++;
  try {
    await fetchMails(more);
  } finally {
    if (!more) loading--;
  }
}
// The mail server also searches the text and the headers of the mails. That is slower, so its
// results come later. They go below the other results, but above mails that are only similar.
let inside = { at: "" };
const insideAt = () => JSON.stringify([query, account, parse().h]);
function pour(more) {
  if (inside.at !== insideAt() || mails.poured || !inside.items?.length || mails.items.length < mails.total) return;
  const have = new Set(mails.items.map((m) => m.id));
  const extra = inside.items.filter((m) => !have.has(m.id) && !gone(m));
  mails = {
    ...mails,
    poured: true,
    total: mails.total + extra.length,
    items: mails.near && !more ? [...extra, ...mails.items] : [...mails.items, ...extra],
    keys: { ...mails.keys },
  };
  for (const m of extra) mails.keys[m.key] ??= (mails.near ? 0 : 1e6) + mails.items.indexOf(m);
}
async function look4text(f) {
  const at = insideAt();
  if (inside.at === at || query.length < 3 || parse().arg === String(GROUP.SPAM)) return;
  inside.stop?.abort();
  const stop = new AbortController();
  const mine = (inside = { at, stop, wait: true });
  try {
    const p = await api("inside?" + f, undefined, stop.signal);
    mine.items = p.items;
    if (p.errors) toast(p.errors.map(srv).join("\n"), { bad: true });
  } catch (e) {
    if (!stop.signal.aborted) toast(srv(e.message), { bad: true });
  }
  mine.wait = false;
  if (inside !== mine || insideAt() !== at || !showsMails()) return;
  marked(mine.items ?? []);
  pour();
  renderList();
}
async function fetchMails(more) {
  if (parse().kind === "unsub") leaves = await api("unsubs");
  if (!showsMails()) {
    mails = { items: [], total: 0 };
    return;
  }
  const id = ++request;
  const f = filter();
  const box = folder();
  if (box?.local) {
    f.set("account", box.account);
    f.set("folder", box.name);
  }
  if (box && !box.local) {
    // Other folders come straight from the server.
    if (!more && mails.items.length > REMOTE) return;
    if (box.role) {
      const from = {};
      if (more) for (const m of mails.items) from[m.account] = (from[m.account] ?? 0) + 1;
      const p = await api("place", { Role: box.role, Query: query, Account: account, From: from });
      if (id !== request) return;
      if (p.errors) toast(p.errors.map(srv).join("\n"), { bad: true });
      mails = drop(
        more ? { total: p.items.length ? p.total : mails.items.length, items: [...mails.items, ...p.items] } : p,
      );
      return;
    }
    const q = new URLSearchParams({
      account: box.account,
      name: box.name,
      q: query,
      offset: more ? mails.items.length : 0,
    });
    const p = await api("folder?" + q);
    if (id === request) mails = drop(more ? { total: p.total, items: [...mails.items, ...p.items] } : p);
    return;
  }
  const skipped = mails.skip ?? 0; // mails in the queue are still on the server
  f.set("offset", more ? mails.items.length + skipped : 0);
  const by = orderOfList("mail");
  f.set("sort", by.key);
  if (query) f.set("near", "");
  if (by.asc) f.set("asc", "");
  f.set("limit", more ? PAGE : Math.max(PAGE, mails.items.length + skipped));
  const p = await api("mails?" + f);
  if (id !== request) return;
  // New mail moves the pages, so a mail can come twice.
  const have = new Set(mails.items.map((m) => m.id));
  const extra = p.items.filter((m) => !have.has(m.id));
  mails = drop(
    !more
      ? p
      : {
          keys: p.keys,
          near: p.near,
          lit: p.lit,
          total: extra.length ? p.total - skipped : mails.items.length,
          items: [...mails.items, ...extra],
          skip: skipped,
        },
  );
  pour(more);
  if (query && !more) look4text(f);
}
// The first scan of an account can take minutes. "Empty" would be wrong then.
const firstScan = () =>
  scanning && state.accounts.some((a) => !a.lastScan && !a.lastError && (!account || a.id === account));
async function refresh() {
  const first = !state;
  await loadState();
  if (first) {
    applyLook();
    await applyLang();
  }
  if (!state.accounts.some((a) => a.id === account)) account = 0;
  await loadMails();
  const here = new Set(mails.items.map((m) => m.id));
  for (const id of selected) if (!here.has(id)) selected.delete(id);
  render();
}
async function go() {
  selected.clear();
  chosen.clear();
  cursor = -1;
  maker = null;
  if (compose && !wide()) compose.small = true;
  if (!compose?.alone) close();
  mails = { items: [], total: 0, wait: showsMails() };
  // The page shows an account at once if there is space for it.
  const at = parse();
  if (at.kind === "settings" && !["layout", "language"].includes(at.arg) && wide() && state.accounts.length && !compose)
    openAccount(account || state.accounts[0].id, true);
  // Local data is fast. A skeleton for a few milliseconds would only flicker.
  const f = folder();
  const slow = setTimeout(render, f && !f.local ? 0 : 120);
  try {
    await loadMails();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
  clearTimeout(slow);
  render();
  $("#list .scroll")?.scrollTo(0, 0);
  if (backAt) toPlace(backAt);
}
// Back from a group, the list shows the same place, and the row that was open.
let leftAt = null;
let backAt = null;
function toPlace({ key, at }) {
  const t = $("#list .table");
  const i = t?.find?.((r) => r.key === key) ?? -1;
  t?.goto?.(at);
  if (i >= 0) t.show(i);
}
// ---- queue ----

// Clicks on mail wait here, so that many of them go to the mail server together.
const GAP = 2500;
const LONGEST = 15000;
const MOST = 500; // the server takes 500 steps at once
let queue = [];
let sending = [];
let working = false;
let timer = 0;
let firstAt = 0;
let carry = [];
const waiting = () => [...sending, ...queue];
const queuing = () => working || queue.length > 0;
const gone = (m) =>
  waiting().some((q) =>
    q.move
      ? q.move === m.key && parse().kind === "g"
      : q.ids
        ? q.ids.has(m.id)
        : q.row && q.row === m.key && (!q.account || q.account === m.account),
  );
// Mails in the queue leave the page at once, also from the numbers.
function drop(p) {
  marked(p.items);
  const items = waiting().length ? p.items.filter((m) => !gone(m)) : p.items;
  const n = p.items.length - items.length;
  return { ...p, items, total: p.total - n, skip: (p.skip ?? 0) + n };
}
function conceal(items) {
  const less = (r, id, n) => {
    for (const k of ["counts", "unread", "starred"]) if (r[k][id] && (r[k][id] -= n[k]) <= 0) delete r[k][id];
  };
  for (const q of items) {
    if (q.move) {
      const r = rowOf(q.move);
      r && regrouped(r, q.to);
    } else if (q.ids)
      for (const m of q.mails) {
        const r = rowOf(m.key);
        r && less(r, m.account, { counts: 1, unread: m.seen ? 0 : 1, starred: m.flagged ? 1 : 0 });
      }
    else
      for (const r of state.rows)
        if (r.key === q.row)
          for (const id of Object.keys(r.counts))
            if (!q.account || Number(id) === q.account)
              less(r, id, { counts: Infinity, unread: Infinity, starred: Infinity });
  }
}
// A row that waits for its new group shows there at once. For "Patterns", the server decides later if it is Mixed or Single.
function regrouped(r, to) {
  r.group =
    {
      People: GROUP.PEOPLE,
      Suspicious: GROUP.SUSPICIOUS,
      Patterns: r.pattern ? GROUP.PATTERNS : sum(r.counts) > 1 ? GROUP.MIXED : GROUP.SINGLE,
    }[to] ?? GROUP.PROTECTED;
  r.reasons = r.group === GROUP.PROTECTED ? [to] : [];
  r.because = [];
  r.moving = true;
}
async function loadState() {
  state = await api("state");
  tellWindow();
  tallyAll();
  conceal(waiting());
}
// A step says what the server does. "mails" or "row" says what leaves the page.
const enqueue = (step, what) => enqueueAll([[step, what]]);
function enqueueAll(list) {
  if (!list.length) return;
  const qs = list.map(([step, { mails: ms, row, done, n, move, to, rule }]) =>
    move || rule
      ? { step, done, move, to, rule, n: n ?? 1 }
      : ms
        ? { step, done, mails: ms, ids: new Set(ms.map((m) => m.id)), n: ms.length }
        : { step, done, row: row?.key, account: step.account, n: n ?? step.seen },
  );
  if (!queue.length) firstAt = Date.now();
  if (inside.items) inside.items = inside.items.filter((m) => !qs.some((q) => q.ids?.has(m.id)));
  queue.push(...qs);
  conceal(qs);
  mails = drop(mails);
  if (current && gone(current)) close();
  for (const id of selected) if (qs.some((q) => q.ids?.has(id))) selected.delete(id);
  cursor = current ? mails.items.findIndex((m) => m.id === current.id) : Math.min(cursor, mails.items.length - 1);
  clearTimeout(timer);
  timer = setTimeout(flush, Math.max(0, Math.min(GAP, firstAt + LONGEST - Date.now())));
  render();
  announce();
}
// Removed rules are no mails, so they have their own number.
const waits = () => {
  const mail = queue.filter((q) => !q.rule);
  return mail.length
    ? tr("queue-wait", { n: mail.reduce((t, q) => t + q.n, 0) })
    : tr("queue-rules", { n: queue.length });
};
// The title of the window shows how many mails came since the user looked at it. Spam and suspicious mail do not count.
let unseen = 0;
let lastFresh = null;
function tellWindow() {
  const all = state.rows
    .filter((r) => ![GROUP.SUSPICIOUS, GROUP.SPAM, GROUP.OTHER].includes(r.group) && !r.mine)
    .reduce((n, r) => n + Object.values(state.fresh[r.key] ?? {}).reduce((a, b) => a + b, 0), 0);
  const more = lastFresh === null ? 0 : Math.max(0, all - lastFresh);
  lastFresh = all;
  if (state.window && more && !document.hasFocus()) sayUnseen(unseen + more);
}
const sayUnseen = (n) => {
  unseen = n;
  api("window/news", { N: n }).catch(() => {});
};
addEventListener("focus", () => {
  if (unseen) sayUnseen(0);
});
const announce = () =>
  toast(waits(), {
    stay: true,
    time: Math.max(0, Math.min(GAP, firstAt + LONGEST - Date.now())),
    undo: async () => {
      clearTimeout(timer);
      queue = [];
      try {
        await refresh();
      } catch (e) {
        return toast(srv(e.message), { bad: true });
      }
      toast(tr("queue-off"));
    },
  });
// Buttons that need the mail server are off while the queue works.
function wait(btn) {
  if (btn) {
    btn.dataset.wait = "";
    if (working && !btn.disabled) {
      btn.disabled = true;
      btn.dataset.held = "";
    }
  }
  return btn;
}
function setWorking(on) {
  working = on;
  busy += on ? 1 : -1;
  for (const b of document.querySelectorAll(on ? "[data-wait]:not(:disabled)" : "[data-held]")) {
    b.disabled = on;
    on ? (b.dataset.held = "") : delete b.dataset.held;
  }
  renderTop();
}
let round = null;
// Every action tells in the top bar how far it is.
setInterval(async () => {
  if (busy && !scanning)
    try {
      const t = await api("progress");
      if (busy && t) tell(t);
    } catch {}
}, 400);
async function flush() {
  clearTimeout(timer);
  if (round) {
    await round;
    if (!queue.length) return;
  }
  round ??= sendQueue().finally(() => {
    round = null;
  });
  return round;
}
const drain = async () => {
  while (queuing()) await flush();
};
function stepsOf(list) {
  const out = [];
  for (const { step } of list) {
    const same =
      step.ids && out.find((s) => s.ids && s.do === step.do && s.account === step.account && s.folder === step.folder);
    same ? same.ids.push(...step.ids) : out.push(step.ids ? { ...step, ids: [...step.ids] } : step);
  }
  return out;
}
async function sendQueue() {
  if (!queue.length) return;
  sending = queue;
  queue = [];
  const list = sending;
  const last = state.batches[0]?.id ?? 0;
  const at = parse();
  const was = at.kind === "key" ? rowOf(at.arg) : null;
  doing = tr("queue-busy", { n: list.reduce((t, q) => t + q.n, 0) });
  setWorking(true);
  toast("");
  const rs = [];
  let err;
  await sendMarks();
  try {
    for (let all = stepsOf(list); all.length; all = all.slice(MOST))
      rs.push(...(await api("batch", { steps: all.slice(0, MOST) })));
  } catch (e) {
    err = e;
  }
  sending = [];
  try {
    await refresh();
    if (was?.moving) await follow(was, at.arg);
  } catch (e) {
    err ??= e;
  }
  setWorking(false);
  const bad = err ? srv(err.message) : [...new Set(rs.flatMap((r) => r.errors).map(srv))].join(" ");
  carry.push({ list, rs, made: state.batches.filter((b) => b.id > last && !b.automatic).map((b) => b.id) });
  if (bad) {
    carry = [];
    return toast(bad, { bad: true });
  }
  if (queue.length) return announce(); // the next result also tells about this one
  const all = carry;
  carry = [];
  const made = all.flatMap((c) => c.made);
  const clicks = all.flatMap((c) => c.list);
  const r = {};
  for (const x of all.flatMap((c) => c.rs)) for (const k in x) if (typeof x[k] === "number") r[k] = (r[k] ?? 0) + x[k];
  const parts = ["archived", "deleted", "spam"].filter((k) => r[k]).map((k) => tr("done-" + k, { n: r[k] }));
  const regroups = clicks.filter((q) => q.move).length;
  const rules = clicks.filter((q) => q.rule).length;
  if (regroups) parts.push(tr("done-grouped", { n: regroups }));
  if (rules) parts.push(tr("done-rules", { n: rules }));
  if (r.restored) parts.push(tr("done-inbox", { n: r.restored }));
  if (r.held) parts.push(tr("done-held", { n: r.held }));
  if (r.locked) parts.push(stays(r));
  if (r.skipped > 0 && parts.length) parts.push(tr("done-kept", { n: r.skipped }));
  toast(clicks.length === 1 ? clicks[0].done(r) : parts.join(", ") || tr(r.skipped ? "none-filed" : "saved"), {
    undo: made.length ? () => undo(made) : null,
  });
}
// The open group has another key after the move, so the page goes there.
async function follow(was, key) {
  const now =
    !rowOf(key) &&
    parse().arg === key &&
    state.rows.find((r) => r.sender === was.sender && r.pattern === was.pattern && r.group !== GROUP.SPAM);
  if (!now) return;
  history.replaceState(null, "", "#" + encodeURIComponent("key/" + now.key));
  await loadMails();
  render();
}
// After a reload, the server can still work on earlier clicks. New clicks wait for it.
async function catchUp() {
  if (round || !(await api("queued"))) return;
  setWorking(true);
  round = (async () => {
    try {
      for (let n; (n = await api("queued")); await new Promise((r) => setTimeout(r, 800)))
        tell(tr("queue-late", { n }));
      await refresh();
    } catch {}
    setWorking(false);
    if (!queue.length) toast(tr("saved"));
  })().finally(() => {
    round = null;
  });
}
// A closed page still sends what waits. The browser drops a very long list, so the page asks first.
addEventListener("beforeunload", (e) => {
  if (queue.length && JSON.stringify(stepsOf(queue)).length > 60000) e.preventDefault();
});
addEventListener("pagehide", () => {
  for (const q of flagsOf(marks))
    fetch("api/flag", {
      method: "POST",
      keepalive: true,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(q),
    }).catch(() => {});
  marks = new Map();
  if (!queue.length) return;
  fetch("api/batch", {
    method: "POST",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ steps: stepsOf(queue) }),
  }).catch(() => {});
  queue = [];
  clearTimeout(timer);
});

// Other actions wait until the queue is empty. The body can be a function, because the list can change until then.
// "first" runs before the page loads again, for example to leave a folder that is gone.
async function run(path, body, done, first) {
  if (queuing()) await drain();
  await sendMarks();
  if (typeof body === "function") body = body();
  busy++;
  renderTop();
  const last = state.batches[0]?.id ?? 0;
  let r;
  let err;
  try {
    r = await api(path, body);
    first?.(r);
  } catch (e) {
    err = e;
  }
  busy--;
  try {
    await refresh();
  } catch (e) {
    err ??= e;
  }
  renderTop();
  if (err || r?.errors?.length) return toast(err ? srv(err.message) : r.errors.map(srv).join(" "), { bad: true });
  const made = state.batches.filter((b) => b.id > last && !b.automatic).map((b) => b.id);
  const text = done?.(r);
  if (text) toast(text, { undo: made.length ? () => undo(made) : null });
}
async function undo(ids) {
  let back = 0;
  let lost = 0;
  let bad = "";
  if (queuing()) await drain();
  busy++;
  toast("");
  renderTop();
  try {
    for (const r of await api("batch", { steps: ids.map((id) => ({ do: "undo", id })) })) {
      back += r.restored;
      lost += r.missing;
      bad ||= r.errors.map(srv).join(" ");
    }
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    busy--;
  }
  await refresh();
  renderTop();
  if (bad) return toast(bad, { bad: true });
  toast(tr("done-back", { n: back }) + (lost ? ", " + tr("done-lost", { n: lost }) : ""), { bad: lost > 0 });
}
const moved = (what) => (r) =>
  r[what]
    ? tr("done-" + what, { n: r[what] }) + (r.skipped ? ", " + tr("done-kept", { n: r.skipped }) : "")
    : tr("none-" + what);
// Mail with the lock stays, and the message tells how many.
const stays = (r) => (r.locked ? tr("done-locked", { n: r.locked }) : "");
const archived = (r) =>
  r.locked ? (r.archived ? tr("done-archived", { n: r.archived }) + ". " : "") + stays(r) : moved("archived")(r);
const deleted = moved("deleted");
const spammed = moved("spam");
let scanning = false;
let again = false;
async function scan(quiet) {
  if (scanning) {
    again ||= quiet === "again";
    return;
  }
  if (!state?.accounts.length) return;
  if (queuing()) {
    if (quiet) return void setTimeout(() => scan(quiet), 5000);
    await drain();
    if (scanning) return;
  }
  if (!quiet) toast("");
  scanning = true;
  doing = "";
  renderTop();
  if (firstScan()) renderList();
  // After a reload, the server joins this call to the running scan.
  let pull = null;
  let said = "";
  let at = 0;
  const step = async () => {
    try {
      const t = await api("progress");
      if (!scanning) return;
      if (t) tell(t);
      // Shows the mails that are here, while the rest downloads. A form or an editor stays untouched.
      if (
        pull ||
        t === said ||
        !t.includes(": reading ") ||
        Date.now() - at < 1500 ||
        compose ||
        maker ||
        ["settings", "rules"].includes(parse().kind)
      )
        return;
      said = t;
      pull = refresh();
      try {
        await pull;
      } finally {
        pull = null;
        at = Date.now();
      }
    } catch {}
  };
  const poll = setInterval(step, 700);
  setTimeout(step, 80);
  let text = "";
  let bad = false;
  try {
    const r = await api("scan", {});
    text =
      [
        r.new && tr("done-new", { n: r.new }),
        r.archived && tr("done-archived", { n: r.archived }),
        r.spam && tr("done-spam", { n: r.spam }),
        r.deleted && tr("done-deleted", { n: r.deleted }),
      ]
        .filter(Boolean)
        .join(", ") || (quiet ? "" : tr("no-new"));
    if (r.errors.length && !quiet) {
      text = r.errors.map(srv).join(" ");
      bad = true;
    } // else the note next to the arrows is enough
  } catch (e) {
    if (!quiet) {
      text = srv(e.message);
      bad = true;
    }
  }
  clearInterval(poll);
  scanning = false;
  try {
    await pull;
  } catch {}
  try {
    await refresh();
  } catch (e) {
    text = srv(e.message);
    bad = true;
  }
  renderTop();
  if (text) toast(text, { bad, act: bad ? [tr("try-again"), () => scan()] : null });
  if (again) {
    again = false;
    return scan(true);
  }
}

// ---- mail actions ----

// New stars are off at the start: a star is a decision for later. Removing always works.
const unstarred = new Set(); // these can get their star back, because a click can be a mistake
const nextStar = (ms) =>
  ms.every((m) => m.flagged)
    ? false
    : look().stars || ms.every((m) => m.flagged || unstarred.has(m.id))
      ? true
      : ms.some((m) => m.flagged)
        ? false
        : null;
const starBtn = (ms, lit) => {
  const on = ms.length ? nextStar(ms) : null;
  return (
    on !== null &&
    iconBtn(
      "star",
      tr(on ? "star" : "star-off"),
      () =>
        flag(
          ms.map((m) => m.id),
          false,
          on,
        ),
      lit && !on ? "on" : "",
    )
  );
};
// Clicks on "read" and "star" show at once and go to the server together, without a message.
let marks = new Map();
let marking = new Map();
let markTimer = 0;
let markRound = null;
function flagsOf(map) {
  const out = [];
  for (const Seen of [true, false])
    for (const On of [true, false]) {
      const IDs = [...map].filter(([, m]) => m[Seen ? "seen" : "flagged"] === On).map(([id]) => id);
      if (IDs.length) out.push({ IDs, Seen, On });
    }
  return out;
}
const marked = (items) => {
  for (const m of items)
    for (const map of [marking, marks])
      for (const k of ["seen", "flagged"]) if (map.get(m.id)?.[k] !== undefined) m[k] = map.get(m.id)[k];
};
// The numbers of the row follow at once. "was" is what the server still counts.
function tally(m, k, was, now) {
  const r = rowOf(m.key);
  const box = r?.[k === "seen" ? "unread" : "starred"];
  const by = (k === "seen" ? -1 : 1) * (Number(!!now) - Number(!!was));
  if (box && by) {
    box[m.account] = (box[m.account] ?? 0) + by;
    if (box[m.account] <= 0) delete box[m.account];
  }
}
const tallyAll = () => {
  for (const map of [marking, marks])
    for (const x of map.values())
      for (const k of ["seen", "flagged"]) if (x[k] !== undefined && x.m) tally(x.m, k, x.was[k], x[k]);
};
async function sendMarks() {
  clearTimeout(markTimer);
  while (markRound) await markRound;
  if (!marks.size) return;
  markRound = (async () => {
    marking = marks;
    marks = new Map();
    let err;
    try {
      for (const q of flagsOf(marking)) await api("flag", q);
    } catch (e) {
      err = e;
    }
    marking = new Map();
    try {
      if (err) await refresh();
      else {
        await loadState();
        renderSide();
        if (parse().kind === "g" && !showsMails()) renderList();
      }
    } catch (e) {
      err ??= e;
    }
    if (err) toast(srv(err.message), { bad: true });
  })().finally(() => {
    markRound = null;
  });
  return markRound;
}
function flag(ids, seen, on) {
  if (!seen && !on) for (const id of ids) unstarred.add(id);
  const set = new Set(ids);
  const known = new Map(); // the mails on the page, as they were
  const apply = (v) => {
    const counted = new Set();
    const k = seen ? "seen" : "flagged";
    for (const m of [...mails.items, current].filter(Boolean))
      if (set.has(m.id)) {
        if (seen && !!m.seen !== v && cameNow(m) && !counted.has(m.id)) {
          counted.add(m.id);
          arrived.set(m.key, Math.max(0, (arrived.get(m.key) ?? 0) + (v ? -1 : 1)));
        }
        if (!known.has(m.id)) {
          known.set(m.id, { seen: !!m.seen, flagged: !!m.flagged, m });
          tally(m, k, m[k], v);
        }
        m[k] = v;
      }
    render();
  };
  apply(on);
  for (const id of ids) {
    const old = marks.get(id);
    const { m, ...was } = known.get(id) ?? {};
    marks.set(id, { m, was, ...old, [seen ? "seen" : "flagged"]: on });
  }
  clearTimeout(markTimer);
  markTimer = setTimeout(sendMarks, 400);
}
async function readAll(view) {
  let ids;
  await run("read/all", { Account: account, ...view }, (r) => {
    ids = r;
  });
  if (ids?.length) toast(tr("done-read", { n: ids.length }), { undo: () => flag(ids, true, false) });
}
const readBtn = (view) => iconBtn("read", tr("read-all"), () => readAll(view));
// Protected mail is never spam. To send it there, move it out of the group first.
const canSpam = (ms) => ms.some((m) => m.group !== GROUP.PROTECTED);
const toSpam = (ids) => {
  const ms = mailsOf(ids).filter((m) => m.group !== GROUP.PROTECTED);
  if (ms.length)
    take(
      ms.map((m) => m.id),
      "spam",
      spammed,
    );
};
const allAway = (path, ask, done) =>
  confirm(
    tr(ask, {
      n: count(
        state.rows.filter((r) => r.group === GROUP.SUSPICIOUS),
        "counts",
      ),
    }),
  ) && run(path, { All: true, Account: account }, done);
const targetsOf = () => ["Patterns", "People", "Suspicious", ...guarded()];
const grouping = (t, sender, pat, row) => [
  { do: "group", sender, to: t, pattern: pat },
  { move: row?.key ?? "-", to: t, n: row ? sum(row.counts) : 1, done: () => `${sender}: ${kindName(t)}` },
];
const moveTo = (...a) => enqueue(...grouping(...a));
// Settings, Layout: the protected groups as icons, in place of "Change group". The right-click menu keeps all targets.
const quicks = () => (look().quick ? guarded().filter((k) => !ruleOf(k).off) : []);
const QUICK = 28;
const TOOL = 36;
const quickBtns = (r) =>
  !r || r.moving || r.group > GROUP.PEOPLE || !r.sender.includes("@")
    ? []
    : quicks().map((k, i, all) => {
        const here = r.group === GROUP.PROTECTED && r.reasons.length === 1 && r.reasons[0] === k;
        const b = iconBtn(
          kindIcon(k),
          kindName(k),
          () => moveTo(k, r.sender, r.pattern, r),
          "quick" + (here ? " here" : "") + (i === all.length - 1 ? " edge" : ""),
        );
        b.disabled = here;
        return b;
      });
const widthOf = (tools) => {
  const n = tools.filter((b) => b.classList.contains("quick")).length;
  return n * QUICK + (n ? 9 : 0) + (tools.length - n) * TOOL;
};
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
  const off = new Set(state.builtins.filter((b) => b.off).map((b) => b.name));
  // Mixed and Single come from the sorting, so they show only as the group of now.
  const now = [GROUP.MIXED, GROUP.SINGLE].includes(group) ? [[groupName(group), "✓", () => {}]] : [];
  const row = state.rows.find((r) => r.group === group && r.sender === sender && r.pattern === pat);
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
    [tr("group-new-dots"), "", () => editGroup("", sender, pat)],
    ...(spam && !spam.item.on ? [[tr("group-spam"), tr("always"), () => spam.item.run(anchor)]] : []),
  ]);
}
// For mail in a pattern, the group changes only for that pattern.
const sortBtns = (sender, subject, group, why, pat) =>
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

// ---- move to a folder ----

// The provider does not let these folders go.
const stuck = (a, name) =>
  (state.prefs["kept:" + a.id] ?? "").split("\n").some((k) => k === name || k.startsWith(name + "/"));
const ownFolders = (id) =>
  (state.accounts.find((a) => a.id === id)?.folders ?? [])
    .filter((f) => !f.role)
    .sort((x, y) => x.name.localeCompare(y.name));
const ownAddr = (addr) =>
  state.accounts.some((a) => [a.username, a.fromAddr].some((x) => x?.toLowerCase() === addr.toLowerCase()));

// ---- right-click menus ----

// The buttons of a row, with their names. A line comes before each part.
const itemsOf = (...parts) =>
  parts
    .map((p) =>
      p
        .flat(3)
        .filter(Boolean)
        .map((b) => b.item ?? b),
    )
    .filter((p) => p.length)
    .flatMap((p, i) => (i ? [{ ...p[0], line: true }, ...p.slice(1)] : p));
// "from" is the account that writes. Without it there is no "write": for suspicious mail.
const bySender = (addr, from) =>
  addr.includes("@")
    ? [
        from && { icon: "send", text: tr("write-to"), run: () => write({ account: from, to: addr }) },
        {
          icon: "search",
          text: tr("ctx-from"),
          run: () => {
            q.value = addr;
            search("groups");
          },
        },
        {
          icon: "copy",
          text: tr("ctx-copy"),
          run: () =>
            navigator.clipboard.writeText(addr).then(
              () => toast(tr("ctx-copied")),
              () => toast(addr),
            ),
        },
      ].filter(Boolean)
    : [];
// An address that opens a menu.
const address = (addr, m, inner = addr, cls = "") =>
  el(
    "button",
    {
      type: "button",
      class: "addr " + cls,
      title: tr("address-menu", { addr: bare(addr) }),
      "aria-haspopup": "menu",
      onclick: (e) => actions(e.currentTarget, bySender(bare(addr), !unsafeMail(m) && m.account)),
    },
    inner,
  );
function rowMenu(r) {
  if (chosen.size > 1 && chosen.has(r.key)) return itemsOf(...bulk(state.rows.filter((x) => chosen.has(x.key))));
  const id = Object.keys(r.counts)
    .map(Number)
    .find((x) => !account || x === account);
  const tools = rowTools(r, true);
  const bin = tools.filter((b) => b.item.icon === "remove");
  const extra = [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(r.group) && banBtn(r.sender, r);
  return itemsOf(
    [
      {
        icon: "read",
        text: tr("ctx-open"),
        run: () => {
          location.hash = encodeURIComponent("key/" + r.key);
        },
      },
    ],
    [...tools.filter((b) => !bin.includes(b)), extra],
    bySender(r.sender, r.group !== GROUP.SUSPICIOUS && r.group !== GROUP.SPAM && id),
    bin,
  );
}
// A right click on a selected mail works for all selected mails.
function mailMenu(m) {
  const ms = selected.has(m.id) ? mails.items.filter((x) => selected.has(x.id)) : [m];
  const ids = ms.map((x) => x.id);
  const one = ms.length === 1;
  const g = m.group;
  const row = rowOf(m.key);
  const plain = g < GROUP.SPAM;
  const box = folder();
  const role = roleIn(box);
  const seen = ms.some((x) => !x.seen);
  const risky = ms.some((x) => x.group === GROUP.SUSPICIOUS);
  return itemsOf(
    (one && [
      { icon: "read", text: tr("ctx-open"), run: () => open(m) },
      !unsafeMail(m) &&
        g !== GROUP.OTHER && {
          icon: "reply",
          text: tr("reply"),
          run: async () => {
            await open(m);
            if (current === m) reply(false);
          },
        },
      isMine(m) &&
        role !== "drafts" && {
          icon: "copy",
          text: tr("send-similar"),
          run: async () => {
            await open(m);
            if (current === m) similar();
          },
        },
    ]) ||
      [],
    g !== GROUP.SPAM
      ? [
          starBtn(ms),
          iconBtn(seen ? "read" : "unread", tr(seen ? "mark-read" : "mark-unread"), () => flag(ids, true, seen)),
        ]
      : [],
    one && plain
      ? [
          row &&
            g !== GROUP.SINGLE &&
            parse().kind !== "key" &&
            iconBtn(GROUPS[g], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + m.key);
            }),
          sortBtns(m.addr, m.subject, g, row?.reasons, row?.pattern),
        ]
      : [],
    [
      g === GROUP.SPAM || (g === GROUP.OTHER && !["sent", "drafts"].includes(role))
        ? iconBtn("toinbox", tr(g === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox(ids))
        : null,
      plain && !risky && iconBtn("archive", tr("archive"), () => archive(ids)),
      plain && canSpam(ms) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
      one && plain && g !== GROUP.PROTECTED && banBtn(m.addr),
    ],
    one
      ? [
          m.unsub && !unsafeMail(m) && unsubBtn(m.id, m.unsub, m.name || m.addr),
          bySender(m.addr, !unsafeMail(m) && m.account),
        ]
      : [],
    g !== GROUP.OTHER ? [iconBtn("remove", tr("delete"), () => trash(ids))] : [],
  );
}
// A page of the left menu can only mark its mail as read.
const viewMenu = (to) => {
  const [kind, arg, sub] = to.split("/");
  const g = Number(arg);
  if (kind === "f") return [];
  if (sub) return groupItems(sub);
  if (g === GROUP.PROTECTED && kind === "g")
    return [
      ...(count(state.rows.filter(inGroup(2)), "unread")
        ? [{ icon: "read", text: tr("read-all"), run: () => readAll({ Group: 2 }) }]
        : []),
      { icon: "plus", text: tr("group-new"), run: () => editGroup() },
    ];
  const rows =
    kind === "g" && g < GROUP.SPAM
      ? state.rows.filter(inGroup(g))
      : to === "inbox"
        ? state.rows.filter((r) => r.group !== GROUP.SPAM)
        : [];
  return count(rows, "unread")
    ? [{ icon: "read", text: tr("read-all"), run: () => readAll(kind === "g" ? { Group: g } : {}) }]
    : [];
};

// ---- create, change and remove protected groups ----

const ICONS = [
  "tag",
  "folder",
  "key",
  "hr",
  "bank",
  "health",
  "gov",
  "school",
  ...[
    "house",
    "heart",
    "users",
    "baby",
    "paw-print",
    "car",
    "plane",
    "train-front",
    "ticket",
    "shopping-cart",
    "package",
    "gift",
    "utensils",
    "wallet",
    "receipt",
    "shield",
    "file-text",
    "hammer",
    "server",
    "code-xml",
    "globe",
    "phone",
    "wifi",
    "zap",
    "gamepad-2",
    "music",
    "film",
    "camera",
    "book-open",
    "dumbbell",
    "palette",
    "leaf",
    "bell",
  ].map((x) => "g-" + x),
];
function iconPick(value, onpick) {
  const box = el("div", { class: "icons", role: "radiogroup", "aria-label": tr("icon") });
  const btns = ICONS.map((name) =>
    el(
      "button",
      {
        type: "button",
        role: "radio",
        class: "ib",
        "aria-label": tr("icon-" + name),
        "data-tip": tr("icon-" + name),
        onclick: () => choose(name),
      },
      icon(name),
    ),
  );
  const choose = (name, first) => {
    ICONS.forEach((x, i) => {
      btns[i].setAttribute("aria-checked", String(x === name));
      btns[i].tabIndex = x === name ? 0 : -1;
    });
    if (!first) {
      onpick(name);
      btns[ICONS.indexOf(name)].focus();
    }
  };
  box.addEventListener("keydown", (e) => {
    const at = btns.indexOf(document.activeElement);
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (step && at >= 0) {
      e.preventDefault();
      choose(ICONS[(at + step + ICONS.length) % ICONS.length]);
    }
  });
  box.append(...btns);
  choose(value, true);
  return box;
}
// Mail servers can read these signs as "a folder in a folder".
const splits = (v) => /[/\\]/.test(v);
const slashNote = (text) => {
  const n = el("div", { class: "slash", role: "status" });
  return {
    n,
    show: (v) => {
      const t = splits(v) ? tr(text) : "";
      if (n.textContent !== t) n.textContent = t;
    },
  };
};
// Without a name it makes a new group. "sender" goes to the new group at once.
async function editGroup(k = "", sender = "", pat = "") {
  const was = k ? kindName(k) : "";
  const name = nameField(was);
  const before = k ? kindIcon(k) : "tag";
  let mark = before;
  name.id = "group-name";
  name.maxLength = 30;
  name.setAttribute("aria-label", tr("group-name"));
  if (k && !isOwn(k)) {
    name.required = false;
    name.placeholder = tr("kind-" + k);
  }
  const bad = el("div", { class: "warned", role: "alert" });
  const slash = slashNote("slash-group");
  name.addEventListener("input", () => {
    bad.textContent = "";
    slash.show(name.value);
  });
  slash.show(was);
  const taken = (v) =>
    [
      ...targetsOf()
        .filter((x) => x !== k)
        .map(kindName),
      ...Object.keys(GROUPS).map(groupName),
    ].some((x) => x.toLowerCase() === v.toLowerCase());
  const v = await ask(
    tr(k ? "group-edit" : "group-new"),
    [
      el("div", { class: "lab" }, tr("group-name"), name, bad, slash.n),
      el(
        "div",
        { class: "lab" },
        tr("icon"),
        iconPick(before, (x) => {
          mark = x;
        }),
      ),
      !k && el("div", { class: "dim" }, tr(sender ? "group-new-with" : "group-new-note", { sender })),
    ],
    tr(k ? "save" : "group-make"),
    () => {
      const t = name.value.trim();
      if (taken(t)) {
        bad.textContent = tr("srv-name-used");
        name.focus();
        return undefined;
      }
      return { t };
    },
  );
  if (!v) return;
  // The default name and icon of a built-in group are not saved, so they follow the language.
  const Title = !isOwn(k) && k && v.t === tr("kind-" + k) ? "" : v.t;
  const Icon = mark === BUILTIN[k] ? "" : mark;
  let made = "";
  await run(
    "group/save",
    { Name: k, Title, Icon },
    () => (sender && !k ? "" : tr(k ? "saved" : "group-made", { name: v.t })),
    (r) => {
      made = r;
    },
  );
  if (!made || k) return;
  if (sender) return run("group", { Sender: sender, To: made, Pattern: pat }, () => `${sender}: ${v.t}`);
  pref("kinds", "1");
  builtinEdit = made;
  location.hash = encodeURIComponent("rules/built");
  renderSide();
  renderList();
  const row = document.querySelector(`[data-rule="${made}"]`);
  row?.scrollIntoView({ block: "nearest" });
  row?.querySelector(".tokens button")?.focus();
}
async function removeGroup(k) {
  const b = ruleOf(k);
  const name = kindName(k);
  const n = b.also.length + b.except.length + state.rules.filter((r) => r.action === "group:" + k).length;
  if (
    !(await ask(
      tr("group-remove-ask", { name }),
      [el("div", {}, tr("group-remove-note")), n > 0 && el("div", { class: "dim" }, tr("group-remove-rules", { n }))],
      tr("group-remove"),
      () => true,
      true,
    ))
  )
    return;
  if (parse().sub === k) location.hash = encodeURIComponent(pageOf(GROUP.PROTECTED));
  return run("group/remove", { Name: k }, () => tr("group-removed", { name }));
}

// Nothing else can start until the server is ready. It gives the result after the user closes the window.
function blocked(title, path, input, done, note) {
  return new Promise(async (end) => {
    let r = null;
    let err = "";
    const text = el("div", { class: "dim", role: "status" }, tr("working"));
    const body = el("div", { class: "busybox" }, el("div", {}, tr("shelve-busy")), text);
    const d = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        oncancel: (e) => e.preventDefault(),
        onclose: () => {
          if (!body.dataset.done) return d.showModal();
          d.remove();
          end(r);
        },
      },
      el("div", { class: "bar" }, el("h1", { class: "cut" }, title)),
      body,
    );
    document.body.append(d);
    d.showModal();
    const poll = setInterval(async () => {
      try {
        const t = await api("progress");
        if (t && !body.dataset.done) text.textContent = srv(t);
      } catch {}
    }, 700);
    await run(
      path,
      input,
      () => "",
      (x) => {
        r = x;
      },
    ).catch((e) => {
      err = e.message;
    });
    clearInterval(poll);
    body.dataset.done = "1";
    const bad = [...(r ? r.errors : [err || tr("shelve-failed")])].filter(Boolean);
    const close = el("button", { type: "button", class: "btn", onclick: () => d.close() }, "OK");
    body.replaceChildren(
      ...[
        r && el("div", {}, done(r)),
        bad.length > 0 &&
          el(
            "div",
            { class: "warned" },
            bad.map((x) => el("div", {}, srv(x))),
            tr("shelve-again"),
          ),
        el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, note)),
        el("div", { class: "opt" }, close),
      ].filter(Boolean),
    );
    close.focus();
  });
}
// The groups of Sheaf become the folders at the provider.
async function shelveAll() {
  let list;
  let rest;
  try {
    const all = await api("shelve");
    list = all.filter((s) => s.group);
    rest = all.filter((s) => !s.group);
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  if (!list.length) return toast(tr("shelve-none"));
  // One line for each group: its folder has the same name in all accounts.
  const mine = state.accounts.filter((a) => list.some((s) => s.account === a.id));
  const low = (x) => x.trim().toLowerCase();
  const lines = [...new Set(list.map((s) => s.group))]
    .sort((x, y) => (x === "sent") - (y === "sent") || guarded().indexOf(x) - guarded().indexOf(y))
    .map((group) => ({
      group,
      at: list.filter((s) => s.group === group),
      own: group === "sent",
      name: group === "sent" ? tr("role-sent") : kindName(group),
      icon: group === "sent" ? "send" : kindIcon(group),
      field: el("input", {
        class: "field",
        value: group === "sent" ? tr("role-sent") : kindName(group),
        maxlength: 60,
        autocomplete: "off",
        "aria-label": tr("shelve-name", { name: group === "sent" ? tr("role-sent") : kindName(group) }),
        oninput: () => say(),
      }),
      mails: el("span", { class: "dim num" }),
    }));
  // Only the mail that is not yet in its folder counts.
  const total = (g) =>
    g.at.reduce(
      (n, s) => n + Object.entries(s.places).reduce((k, [f, x]) => k + (low(f) === low(g.field.value) ? 0 : x), 0),
      0,
    );
  const missing = (g) =>
    g.own ? 0 : g.at.filter((s) => !ownFolders(s.account).some((f) => low(f.name) === low(g.field.value))).length;
  const open = (g) => total(g) || missing(g);
  const on = new Set(lines);
  const mails = el("b", { class: "num" });
  const old = el("div", { class: "dim under" });
  const slash = slashNote("slash-folder");
  const sure = el("input", { type: "checkbox", class: "tick", onchange: () => say() });
  const tidy = el("input", { type: "checkbox", class: "tick", checked: true, onchange: () => say() });
  // The server refuses such a name for a new folder, so the button waits for a better one.
  const risky = () => [...on].find((g) => splits(g.field.value.trim()) && missing(g))?.field.value ?? "";
  // Old folders that can go. Their other mail goes to the inbox first.
  const leave = () =>
    mine.flatMap((a) =>
      ownFolders(a.id)
        .filter(
          (f) =>
            !/^(\[Gmail\]|\[Google Mail\])(\/|$)|spam|junk|unbekannt/i.test(f.name) &&
            ![...on].some((g) => low(g.field.value) === low(f.name)),
        )
        .map((f) => f.name),
    );
  const loose = () =>
    tidy.checked
      ? rest.reduce(
          (n, s) => n + Object.entries(s.places).reduce((k, [f, x]) => k + (f && leave().includes(f) ? x : 0), 0),
          0,
        )
      : 0;
  const ready = () => on.size > 0 && sure.checked && !risky() && [...on].every((g) => g.field.value.trim());
  const say = () => {
    const names = [...new Set(leave())];
    old.textContent = names.length && tidy.checked ? tr("shelve-old", { list: names.join(", ") }) : "";
    slash.show(risky());
    mails.replaceChildren(
      tr("shelve-count", {
        folders: [...on].reduce((n, g) => n + missing(g), 0),
        n: loose() + [...on].reduce((n, g) => n + total(g), 0),
      }),
    );
    for (const g of lines) {
      g.field.disabled = g.own || !on.has(g);
      g.mails.textContent = open(g) ? num(total(g)) : tr("shelve-ready");
    }
    document.querySelector("dialog.box .textbtn")?.toggleAttribute("disabled", !ready());
  };
  if (
    !lines.some(open) &&
    !mine.some((a) => ownFolders(a.id).some((f) => leave().includes(f.name) && !stuck(a, f.name)))
  )
    return ask(
      tr("same"),
      [el("div", {}, tr("shelve-same")), el("div", { class: "dim" }, tr("shelve-new"))],
      tr("hint-ok"),
      () => true,
    );
  const rows = lines.map((g) =>
    el(
      "div",
      { class: "boxline shelf" },
      tick(true, g.name, (e) => {
        e.target.checked ? on.add(g) : on.delete(g);
        say();
      }),
      icon(g.icon),
      el("span", { class: "cut", title: g.own ? tr("shelve-own") : null }, g.own ? tr("shelve-own") : g.name),
      icon("go"),
      g.field,
      g.mails,
    ),
  );
  const asked = ask(
    tr("same"),
    [
      el(
        "div",
        { class: "alarm" },
        icon("suspicious"),
        el(
          "ul",
          {},
          ["move", mine.some(isGmail) && "gmail", "undo"].filter(Boolean).map((k) => el("li", {}, tr("shelve-" + k))),
        ),
      ),
      el("div", { class: "dim" }, tr("shelve-in", { list: mine.map((a) => a.name).join(", ") })),
      el("div", { class: "boxes" }, rows),
      slash.n,
      mails,
      el("label", { class: "sure" }, tidy, el("span", {}, tr("shelve-tidy"))),
      old,
      el("label", { class: "sure" }, sure, el("span", {}, tr("shelve-sure"))),
    ],
    tr("shelve-do"),
    () => ready() || undefined,
    true,
  );
  say();
  if (!(await asked)) return;
  await blocked(
    tr("same"),
    "shelve",
    {
      Tidy: tidy.checked,
      Groups: [...on].flatMap((g) =>
        g.at.map((s) => ({ Account: s.account, Group: g.group, Folder: g.field.value.trim() })),
      ),
    },
    (r) =>
      tr("shelve-done", { n: r.filed, folders: r.folders }) +
      (r.kept ? " " + tr("shelve-kept", { list: r.kept.join(", ") }) : ""),
    tr("shelve-filters"),
  );
  renderSide();
}
const isGmail = (a) => a.host === "imap.gmail.com";
const groupItems = (k) => [
  { icon: "edit", text: tr("group-edit"), run: () => editGroup(k) },
  {
    icon: "rules",
    text: tr("group-words"),
    run: () => {
      builtinEdit = k;
      location.hash = encodeURIComponent("rules/built");
    },
  },
  ...(isOwn(k) ? [{ icon: "remove", text: tr("group-remove"), run: () => removeGroup(k), line: true }] : []),
];

// ---- windows with a question ----

// A window with a form. It gives the answer of "read", or null if the user closes it.
function ask(title, body, ok, read, danger) {
  if (document.querySelector("dialog.box")) return Promise.resolve(null);
  return new Promise((done) => {
    let answer = null;
    const accept = () => {
      const v = read();
      if (v === undefined) return;
      answer = v;
      d.close();
    };
    // In a warning, Cancel is the main button, and Enter cancels too.
    const stop = el(
      "button",
      { type: danger ? "submit" : "button", class: danger ? "btn" : "btn quiet", onclick: () => d.close() },
      tr("cancel"),
    );
    const go = el(
      "button",
      { type: danger ? "button" : "submit", class: danger ? "textbtn" : "btn", onclick: danger ? accept : null },
      ok,
    );
    const d = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        onclose: () => {
          d.remove();
          done(answer);
        },
      },
      el(
        "div",
        { class: "bar" },
        el("h1", { class: "cut" }, title),
        el("span", { class: "grow" }),
        iconBtn("close", tr("close"), () => d.close()),
      ),
      el(
        "form",
        {
          onsubmit: (e) => {
            e.preventDefault();
            danger ? d.close() : accept();
          },
        },
        body,
        el("div", { class: "opt" }, danger ? [go, stop] : [stop, go]),
      ),
    );
    document.body.append(d);
    d.showModal();
    (danger ? stop : (d.querySelector("input.field") ?? go)).focus();
  });
}
const nameField = (value = "") => {
  const i = el("input", {
    class: "field",
    id: "folder-name",
    required: true,
    maxlength: 60,
    autocomplete: "off",
    "aria-label": tr("folder-name"),
  });
  i.value = value;
  return i;
};
// ---- pattern editor ----

async function make(sender, subject) {
  beside();
  try {
    const p = await api("pattern/preview", { Sender: sender, Subject: subject, Account: account });
    current = null;
    $("#read").dataset.stamp = "";
    maker = { sender, words: p.words, any: p.words.map(() => false), rest: false, holes: p.holes, found: p };
    renderRead();
    renderList();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
// A rule for the spam folder: who and which subject always goes to trash.
const sweepBtn = (sender, name, subject) => iconBtn("shape", tr("sweep"), () => sweep(sender, name, subject));
const draft = (m) => ({
  Field: m.field,
  Sender: m.sender,
  Name: m.name,
  Subject: m.subject,
  Pattern: made(),
  Account: account,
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
      Account: account,
    });
    current = null;
    maker = { ...at, words: p.words, any: p.words.map(() => true), rest: true, holes: p.holes, found: p };
    $("#read").dataset.stamp = "";
    renderRead();
    renderList();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
// Words that vary at the end become "any text".
function made() {
  const w = maker.words.map((x, i) => (maker.any[i] && x !== "*" ? "?" : x));
  if (maker.rest) {
    while (w.length && (w.at(-1) === "?" || w.at(-1) === "*")) w.pop();
    w.push("**");
  }
  return w.join(" ");
}
async function preview() {
  const m = maker;
  const pat = made();
  renderMaker();
  try {
    const p = m.spam
      ? await api("sweep/preview", draft(m))
      : await api("pattern/preview", { Sender: m.sender, Pattern: pat || "?", Account: account });
    if (maker === m && made() === pat) {
      m.found = p;
      renderMaker();
    }
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
function renderMaker() {
  if (maker.rule) return renderRule();
  if ("box" in maker) return renderAccount();
  const m = maker;
  const at = document.activeElement?.dataset?.word;
  const set = (f) => () => {
    f();
    preview();
  };
  const save = (action) =>
    run("pattern/make", { Sender: m.sender, Pattern: made(), Action: action, Account: account }, (r) => {
      maker = null;
      renderRead();
      renderList();
      return action === "archive" ? archived(r) : action === "spam" && r.spam ? spammed(r) : tr("saved");
    });
  const wipe = () =>
    run("sweep/make", draft(m), (r) => {
      maker = null;
      renderRead();
      renderList();
      return deleted(r);
    });
  const domain = m.sender.split("@")[1];
  const fields = [
    domain && ["sender", tr("sweep-sender")],
    domain && ["domain", tr("sweep-domain")],
    m.name && ["name", tr("sweep-name")],
    m.words.length && ["any", tr("sweep-any")],
  ].filter(Boolean);
  // "Any sender" needs at least one word of the subject.
  const who = (v) => {
    m.field = v;
    if (v === "any" && m.any.every(Boolean)) {
      m.any = m.words.map(() => false);
      m.rest = false;
    }
    preview();
    document.querySelector(`#read [data-value="${v}"]`)?.focus();
  };
  const all = m.rest && m.any.every((x, i) => x || m.words[i] === "*");
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(m.spam ? "sweep" : "make-pattern")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => {
        maker = null;
        renderRead();
        renderList();
      }),
    ),
    el(
      "div",
      { class: "scroll maker" },
      m.spam && el("div", {}, choice(tr("col-sender"), m.field, fields, who)),
      el("div", { class: "dim cut" }, !m.spam ? m.sender : m.found.value || tr("sweep-any")),
      el(
        "div",
        { class: "words" },
        m.words.map((w, i) =>
          el(
            "button",
            {
              type: "button",
              "data-word": i,
              class: "word" + (m.any[i] || w === "*" ? " any" : ""),
              disabled: w === "*",
              "aria-pressed": String(m.any[i] || w === "*"),
              onclick: set(() => {
                m.any[i] = !m.any[i];
              }),
            },
            w === "*"
              ? hole(
                  m.holes[m.words.slice(0, i).filter((x) => x === "*").length].kind,
                  m.holes[m.words.slice(0, i).filter((x) => x === "*").length].examples,
                )
              : m.any[i]
                ? hole("word", [w])
                : w,
          ),
        ),
        m.rest && el("span", { class: "word any" }, hole("text")),
      ),
      el("div", { class: "dim" }, tr("make-click")),
      el(
        "div",
        { class: "opt" },
        toggle(
          m.rest,
          tr("make-end"),
          (v) => {
            m.rest = v;
            preview();
          },
          { "data-word": "rest" },
        ),
        tr("make-end"),
      ),
      !(m.spam && m.field === "any") &&
        el(
          "div",
          { class: "opt" },
          toggle(
            all,
            tr(m.spam ? "sweep-all" : "make-all"),
            (v) => {
              m.rest = v;
              m.any = m.words.map(() => v);
              preview();
            },
            { "data-word": "all" },
          ),
          tr(m.spam ? "sweep-all" : "make-all"),
        ),
      el("div", {}, tr("make-count", { n: m.found.count, total: m.found.total })),
      m.found.examples.map((x) => el("div", { class: "cut dim" }, x)),
      m.spam && el("div", { class: "dim" }, tr("sweep-note")),
      !m.spam &&
        m.rest &&
        m.found.count < m.found.total &&
        el(
          "div",
          { class: "note" },
          icon("protected"),
          el(
            "div",
            {},
            tr("make-stays", { n: m.found.total - m.found.count }),
            m.found.stay.map((x) => el("div", { class: "cut" }, x)),
            m.found.spam > m.found.count && el("div", {}, tr("make-spam-all", { n: m.found.spam })),
          ),
        ),
      m.spam
        ? el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !m.found.count || working, onclick: wipe },
              tr("sweep"),
            ),
          )
        : el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !m.found.count || working, onclick: () => save("archive") },
              tr("archive-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !m.found.count, onclick: () => save("keep") },
              tr("keep-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !m.found.spam, onclick: () => save("spam") },
              tr("spam-always"),
              m.found.spam > m.found.count && el("span", { class: "num" }, " ", num(m.found.spam)),
            ),
          ),
    ),
  );
  if (at) document.querySelector(`#read [data-word="${at}"]`)?.focus();
}

const mailsOf = (ids) => {
  const set = new Set(ids);
  const found = mails.items.filter((m) => set.has(m.id));
  return current && set.has(current.id) && !found.some((m) => m.id === current.id) ? [...found, current] : found;
};
const archive = (ids) => take(ids, "archive", archived);
const trash = (ids) => take(ids, "delete", deleted);
function take(ids, path, done) {
  if (current && ids.includes(current.id)) {
    const i = mails.items.findIndex((m) => m.id === current.id);
    const next = mails.items[i + 1];
    next && wide() ? open(next) : close();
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
const decision = (row, action, acc) => [
  { do: "decide", key: row.key, account: acc, action, seen: acc ? (row.counts[acc] ?? 0) : sum(row.counts) },
  { row, done: decided(action) },
];
const settle = (row, action) => {
  const acc = accsOf(row)[0];
  return [
    { do: "decide", key: row.key, account: acc, action, seen: row.counts[acc] ?? 0 },
    { move: row.key, to: "Patterns", n: sum(row.counts), done: decided(action) },
  ];
};
const accsOf = (row) =>
  Object.keys(row.counts)
    .map(Number)
    .filter((id) => !account || id === account);
function decide(row, action, anchor) {
  if (row.moving) return; // it has a new key soon
  const ids = Object.keys(row.counts)
    .map(Number)
    .filter((id) => !account || id === account);
  const send = (acc) =>
    MOVES.includes(action)
      ? enqueue(...decision(row, action, acc))
      : run("decide", () => ({ rev: state.rev, key: row.key, account: acc, action }), decided(action));
  if (["checked", "automated"].includes(action)) return enqueue(...settle(row, action));
  if (ids.length < 2) return send(ids[0]);
  menu(anchor, [
    ...ids.map((id) => [accName(id), num(row.counts[id]), () => send(id)]),
    [tr("all-accounts"), num(sum(row.counts)), () => send(0)],
  ]);
}
// All mail of a sender goes to spam, now and later. It asks first if that is more than the row shows.
const ALL = "**";
async function ban(sender, row) {
  const rows = state.rows.filter(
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
const spamRule = (sender, pat, n, row) => [
  { do: "rule", account, seen: n, rule: { Sender: sender, Pattern: pat, Spam: true, Account: account } },
  { row, done: (x) => (x.spam ? spammed(x) : tr("saved")) },
];
const banBtn = (sender, row) =>
  sender.includes("@") &&
  !ownAddr(sender) &&
  !row?.pattern?.startsWith(ALL) &&
  iconBtn("spam", tr("ban"), () => ban(sender, row));
// A lit button is a rule. A second click removes the rule.
const rowActions = (r, only) =>
  ACTIONS[r.group]
    .filter(([a]) => !only || only.includes(a))
    .map(([action, name, tip]) => {
      const ids = Object.keys(r.counts)
        .map(Number)
        .filter((id) => !account || id === account);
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
                  run("rule/make", { Sender: r.sender, Pattern: r.pattern, Days: n, Account: account }, (x) =>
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
const holesOf = (sender, pat) => state.rows.find((r) => r.sender === sender && r.pattern === pat)?.holes;
// A row shows only the usual actions. An open group shows all.
const rowTools = (r, open) => {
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

let asking = null;
// The other mails of the conversation. They come after the text, and a failure shows nothing.
async function loadThread(m) {
  asking?.abort();
  if (m.thread || m.error || [GROUP.SUSPICIOUS, GROUP.SPAM].includes(m.group)) return;
  asking = new AbortController();
  try {
    m.thread = await api(`mail/${m.id}/thread`, undefined, asking.signal);
  } catch {
    return;
  }
  if (current === m) $("#read .thread")?.replaceWith(threadView(m));
}
function threadView(m) {
  const all = m.thread ?? [];
  return el(
    "div",
    { class: "thread", hidden: !all.length, role: "list", "aria-label": tr("thread") },
    all.map((x) =>
      el(
        "button",
        {
          type: "button",
          role: "listitem",
          class: x.seen || x.mine ? "" : "new",
          "aria-current": x.id === m.id ? "true" : null,
          onclick: () => {
            if (x.id !== m.id) {
              x.thread = all;
              open(x);
            }
          },
        },
        icon(x.mine ? "send" : "read"),
        el("span", { class: "cut" }, x.mine ? tr("thread-to", { name: x.name }) : x.name || x.addr),
        el("span", { class: "dim num" }, when(x.date)),
      ),
    ),
  );
}
async function open(m) {
  // Only another draft needs the editor. All other mail opens next to it.
  if (compose && m.group === GROUP.OTHER && inDrafts()) {
    if (compose.draft === m.id) {
      compose.small = false;
      arrange();
      return $("#draft form").text.focus();
    }
    if (!(await leaveCompose())) return;
  }
  beside();
  current = m;
  images = false;
  cursor = mails.items.findIndex((x) => x.id === m.id);
  if (!m.body) {
    renderRead();
    renderList();
    try {
      m.body = await api("mail/" + m.id);
    } catch (e) {
      m.error = e.message;
    }
    if (current !== m) return;
  }
  // A draft opens for writing.
  if (m.group === GROUP.OTHER && !m.error && inDrafts()) {
    const b = m.body;
    const line = (l) => l.join(", ");
    try {
      const d = {
        account: m.account,
        draft: m.id,
        to: line(b.to),
        cc: line(b.cc),
        bcc: line(b.bcc),
        subject: m.subject,
        ...(await sourceOf(m)),
        files: b.files.map((f, keep) => ({ keep, name: f.name, size: f.size })),
      };
      if (current !== m) return;
      current = null;
      return write(d);
    } catch (e) {
      m.error = e.message;
    }
  }
  renderRead();
  renderList();
  loadThread(m);
  if (!m.seen && m.group !== GROUP.SPAM && !m.error && !m.warn) flag([m.id], true, true);
}
function close() {
  current = null;
  renderRead();
}

// ---- write ----

// The mail as text. If it is not the same as at the start, there is something to save.
const stampOf = (d) => JSON.stringify([d.to, d.cc, d.bcc, d.subject, d.text, d.files.map((f) => f.name + f.size)]);
const has = (d) => stampOf(d) !== d.start;
const written = (d) => {
  const { start, files, copied, lost, noFiles, sign, quoted, sending, saving, savedAt, alone, small, ...mail } = d;
  const f = new FormData();
  const old = (k) => files.map((x) => x[k]).filter((n) => n !== undefined);
  f.append("mail", JSON.stringify({ ...mail, keep: old("keep"), take: old("take") }));
  for (const x of files) if (x.file) f.append("file", x.file, x.name);
  return f;
};
const endCompose = () => {
  compose = null;
  $("#draft").dataset.stamp = "";
};
const inDrafts = () => roleIn(folder()) === "drafts";
// Saves and goes on writing. The next save replaces this draft.
async function saveDraft() {
  const d = compose;
  if (!d || d.sending || d.saving || leaving || !has(d) || blank(d)) return;
  const files = d.files;
  const stamp = stampOf(d);
  d.saving = api("draft/save", written(d));
  showSave();
  try {
    const r = await d.saving;
    if (r.note) toast(srv(r.note), { bad: true });
    if (compose !== d) return;
    // Without the new draft, a second save would make a copy.
    if (!r.draft) {
      toast(tr("draft-saved"));
      endCompose();
      renderList();
      return renderRead();
    }
    d.draft = r.draft;
    d.start = stamp;
    d.savedAt = Date.now();
    files.forEach((f, keep) => {
      delete f.file;
      delete f.take;
      f.keep = keep;
    });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    d.saving = null;
    showSave();
  }
  if (inDrafts()) await refresh();
}
function showSave() {
  const d = compose;
  const form = $("#draft form.compose");
  if (!d || !form) return;
  $("#draft .keep").disabled = !!d.saving || !has(d) || blank(d);
  $("#draft .writer").disabled = !!(d.replyTo || d.draft || d.saving);
  $("#draft .saved").textContent = d.saving
    ? tr("draft-saving")
    : d.savedAt
      ? tr("draft-saved-at", {
          time: new Date(d.savedAt).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" }),
        })
      : "";
}
let leaving = null;
// The answer is "save", "drop", or "" to go on writing. The account of the mail gets the draft.
function askSave(d, error) {
  return new Promise((done) => {
    let answer = "";
    const a = state.accounts.find((x) => x.id === d.account);
    const title = tr(d.draft ? "leave-changes" : "leave-draft");
    const pick = (v) => () => {
      answer = v;
      box.close();
    };
    const save = el("button", { type: "button", class: "btn", onclick: pick("save") }, tr("leave-save"));
    const box = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        onclose: () => {
          box.remove();
          done(answer);
        },
      },
      el(
        "div",
        { class: "bar" },
        el("h1", { class: "cut" }, title),
        el("span", { class: "grow" }),
        iconBtn("close", tr("leave-stay"), pick("")),
      ),
      el(
        "div",
        { class: "busybox" },
        error && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, error)),
        el("div", {}, tr("leave-where", { account: a?.fromAddr || a?.name || "" })),
        el("div", { class: "dim" }, tr(d.draft ? "leave-old" : "leave-gone")),
        el(
          "div",
          { class: "opt" },
          el("button", { type: "button", class: "textbtn", onclick: pick("drop") }, tr("leave-drop")),
          el("button", { type: "button", class: "btn quiet", onclick: pick("") }, tr("leave-stay")),
          save,
        ),
      ),
    );
    document.body.append(box);
    box.showModal();
    save.focus();
  });
}
const blank = (d) => !d.draft && !d.files.length && ![d.to, d.cc, d.bcc, d.subject, d.text].some((x) => x?.trim());
// Leaving asks before it saves. If saving fails, it asks again and shows why.
function leaveCompose() {
  return (leaving ??= (async () => {
    const d = compose;
    if (!d) return true;
    if (d.sending) return false;
    await d.saving?.catch(() => {});
    await null; // the save above ends first
    if (compose !== d) return !compose;
    for (let error = ""; has(d) && !blank(d);) {
      const answer = await askSave(d, error);
      if (!answer) return false;
      if (answer === "drop") break;
      $("#draft form").inert = true;
      try {
        const r = await api("draft/save", written(d));
        toast(srv(r.note) || tr("draft-saved"), { bad: !!r.note });
        break;
      } catch (e) {
        error = srv(e.message);
        $("#draft form").inert = false;
      }
    }
    endCompose();
    if (inDrafts()) await refresh();
    return true;
  })().finally(() => {
    leaving = null;
  }));
}
async function dropCompose() {
  const d = compose;
  if (d.saving) return;
  if (
    ((has(d) && !blank(d)) || d.draft) &&
    !(await ask(
      tr("discard-ask"),
      [el("div", {}, tr(d.draft ? "discard-trash" : "leave-gone"))],
      tr("discard"),
      () => true,
      true,
    ))
  )
    return;
  if (toastBox.className === "bad") toast("");
  try {
    if (d.draft) {
      await api("draft/drop", { ID: d.draft });
      toast(tr("done-deleted", { n: 1 }));
    }
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  endCompose();
  inDrafts() ? await refresh() : render();
}
addEventListener("beforeunload", (e) => {
  if (compose && has(compose)) e.preventDefault();
});
async function write(d = {}) {
  if (!state.accounts.length || !(await leaveCompose())) return false;
  const again = d.start !== undefined;
  // The editor takes all the space at first. A mail that opens later goes next to it.
  compose = {
    account: account || state.accounts[0].id,
    to: "",
    cc: "",
    bcc: "",
    subject: "",
    text: "",
    replyTo: 0,
    draft: 0,
    forward: 0,
    files: [],
    sign: "",
    ...d,
    alone: true,
    small: false,
  };
  if (!again && !d.draft && !d.copied) {
    compose.sign = signOf(compose.account);
    compose.text = compose.sign + compose.text;
  }
  if (!again) compose.start = stampOf(compose);
  loadContacts();
  $("#draft").dataset.stamp = "";
  renderList();
  renderRead();
  const f = $("#draft form");
  if (!d.draft && !d.copied) {
    f.text.setSelectionRange(0, 0);
    f.text.scrollTop = 0;
  }
  (d.replyTo || compose.to ? f.text : f.to).focus();
  return true;
}
// The signature is a normal part of the text, so the user can change it in each mail.
const signOf = (id) => {
  const s = (state.prefs["sign:" + id] ?? "").trim();
  return s && "\n\n-- \n" + s;
};
// Another account brings its own signature, if the old one is still as it was.
function signAgain(d, id) {
  const next = signOf(id);
  const old = d.sign;
  const clean = !has(d);
  const at = old ? d.text.lastIndexOf(old) : d.quoted ? d.text.lastIndexOf(d.quoted) : d.text.length;
  d.account = id;
  if (at < 0 || next === old || d.copied) return;
  d.text = d.text.slice(0, at) + next + d.text.slice(at + old.length);
  d.sign = next;
  if (clean) d.start = stampOf(d);
  const t = $("#draft form").text;
  t.value = d.text;
  t.setSelectionRange(0, 0);
  showSave();
}
const bare = (a) => (a.match(/<([^>]+)>/)?.[1] ?? a).toLowerCase();
function reply(all) {
  const m = current;
  const b = m?.body;
  if (!b || unsafeMail(m)) return;
  const me = state.accounts.find((a) => a.id === m.account);
  const mine = [me.fromAddr, me.username].map((x) => x.toLowerCase());
  const own = mine.includes(m.addr.toLowerCase());
  const to = own ? b.to : b.replyTo;
  const seen = new Set([...mine, ...to.map(bare)]);
  const cc = all ? [...(own ? [] : b.to), ...b.cc].filter((x) => !seen.has(bare(x)) && seen.add(bare(x))) : [];
  const day = new Date(m.date * 1000).toLocaleString(locale(), {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
  write({
    account: m.account,
    to: to.join(", "),
    cc: cc.join(", "),
    subject: /^(re|aw|odp)\s*:/i.test(m.subject) ? m.subject : "Re: " + m.subject,
    replyTo: m.id,
    text:
      `\n\n${day}, ${own ? me.fromAddr : m.name || m.addr}:\n` +
      b.text
        .trim()
        .split(/\r?\n/)
        .map((l) => ">" + (l.startsWith(">") ? "" : " ") + l)
        .join("\n"),
  });
}
async function forward() {
  const m = current;
  const b = m?.body;
  if (!b || copying || unsafeMail(m)) return;
  copying = true;
  try {
    const { text, lost } = await sourceOf(m);
    const line = (k, v) => v && `${k === "Cc" ? k : tr(k)}: ${v}`;
    const from = m.name && m.name !== m.addr && !isMine(m) ? `${m.name} <${m.addr}>` : m.addr;
    const quoted =
      [
        "",
        "",
        `---------- ${tr("forwarded")} ----------`,
        line("col-from", from),
        line("col-date", new Date(m.date * 1000).toLocaleString(locale(), { dateStyle: "long", timeStyle: "short" })),
        line("col-subject", m.subject),
        line("to", b.to.join(", ")),
        line("Cc", b.cc.join(", ")),
      ]
        .filter((x, i) => i < 2 || x)
        .join("\n") +
      "\n\n" +
      text;
    if (current === m)
      await write({
        account: m.account,
        subject: /^(fwd?|wg|pd)\s*:/i.test(m.subject) ? m.subject : "Fwd: " + m.subject,
        text: quoted,
        quoted,
        lost,
        forward: m.id,
        files: b.files.map((f, take) => ({ take, name: f.name, size: f.size })),
      });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    copying = false;
  }
}
// The window of Sheaf has no tabs and no downloads. The program opens links in the browser and saves files.
const inBrowser = (url) => api("window/open", { URL: url }).catch((e) => toast(srv(e.message), { bad: true }));
const openOut = (url) => (state?.window ? inBrowser(url) : window.open(url, "_blank", "noopener,noreferrer"));
addEventListener("click", (e) => {
  const a = state?.window && e.target.closest?.("a[href]");
  if (!a) return;
  if (a.target === "_blank" || /^mailto:/.test(a.href)) {
    e.preventDefault();
    inBrowser(a.href);
  }
  const file = a.hasAttribute("download") && a.getAttribute("href").match(/^api\/mail\/(\d+)\/file\/(\d+)$/);
  if (file) {
    e.preventDefault();
    api(`window/save/${file[1]}/${file[2]}`, {}).then(
      (name) => toast(tr("saved-file", { name })),
      (x) => toast(srv(x.message), { bad: true }),
    );
  }
});
function printMail() {
  const m = current;
  if (m?.body && !unsafeMail(m) && state.window)
    return api(`window/print/${m.id}?lang=${locale()}${images ? "&images" : ""}`, {}).catch((e) =>
      toast(srv(e.message), { bad: true }),
    );
  if (m?.body && !unsafeMail(m))
    window.open(`api/mail/${m.id}/print?lang=${locale()}${images ? "&images" : ""}`, "_blank", "noopener");
}
// A mail of the user can start a new one, with the same people and text, but without the files.
const isMine = (m) =>
  !unsafeMail(m) && (ownAddr(m.addr) || (m.group === GROUP.OTHER && roleIn(folder(), m.account) === "sent"));
// The text for the editor, with its formatting. "lost": the mail has pictures or tables that do not come along.
async function sourceOf(m) {
  if (!m.body.html) return { text: tidy(m.body.text) };
  const { text, lost } = await api(`mail/${m.id}/source`);
  return { text: tidy(text), lost };
}
const tidy = (t) => t.replace(/\r\n/g, "\n").trimEnd();
let copying = false;
async function similar() {
  const m = current;
  const b = m?.body;
  const line = (l) => l.join(", ");
  if (!b || copying || !isMine(m)) return;
  copying = true;
  const slow = setTimeout(() => toast(tr("copy-wait")), 400);
  try {
    await write({
      account: m.account,
      copied: m.date,
      to: line(b.to),
      cc: line(b.cc),
      bcc: line(b.bcc),
      subject: m.subject,
      ...(await sourceOf(m)),
      noFiles: b.files.length > 0,
    });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    clearTimeout(slow);
    copying = false;
  }
}
// The server keeps the mail for some seconds, so the user can still stop it. It also goes out if the page is closed.
async function send() {
  const d = compose;
  const btn = $("#draft .send");
  if (!d || d.sending || d.saving || leaving) return;
  btn.disabled = d.sending = true;
  let r;
  try {
    r = await api("send", written(d));
  } catch (e) {
    toast(srv(e.message), { bad: true });
    btn.disabled = d.sending = false;
    return;
  }
  d.sending = false;
  endCompose();
  renderList();
  renderRead();
  let stopped = false;
  toast(tr("sending-now"), {
    stay: true,
    time: r.ms,
    undo: async () => {
      try {
        stopped = await api("send/stop", { ID: r.id });
      } catch (e) {
        return toast(srv(e.message), { bad: true });
      }
      stopped ? reopen(d, tr("send-stopped")) : toast(tr("send-late"), { bad: true });
    },
  });
  try {
    const done = await api("send/wait?id=" + r.id);
    if (stopped) return;
    contacts = null;
    toast(srv(done.note) || tr("sent"), { bad: !!done.note });
    if ((d.draft && inDrafts()) || roleIn(folder()) === "sent") await refresh();
  } catch (e) {
    if (!stopped) reopen(d, srv(e.message), true);
  }
}
// Brings a mail back to the editor. If another mail is open there, the message keeps a way back.
async function reopen(d, text, bad) {
  if (await write(d)) toast(text, { bad });
  else toast(text, { bad: true, act: [tr("write-on"), () => reopen(d, text, bad)] });
}
// People for the "To" field. The list comes once, and again after each sent mail.
let contacts = null;
const loadContacts = () => {
  contacts ??= api("contacts").catch(() => {
    contacts = null;
    return [];
  });
};
const named = (c) => {
  const n = (c.name ?? "").replace(/["\\;]/g, "").trim();
  return !n || n === c.addr ? c.addr : `${/[^\p{L}\p{N} .'-]/u.test(n) ? `"${n}"` : n} <${c.addr}>`;
};
function addressInput(d, name, label) {
  let list = [];
  let at = -1;
  let asked = 0;
  const box = el("div", {
    class: "people-list",
    role: "listbox",
    id: "people-" + name,
    "aria-label": label,
    hidden: true,
  });
  const hide = () => {
    asked++;
    box.hidden = true;
    list = [];
    at = -1;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  };
  const mark = (n) => {
    at = n;
    [...box.children].forEach((o, i) => {
      o.setAttribute("aria-selected", String(i === n));
      if (i === n) {
        input.setAttribute("aria-activedescendant", o.id);
        o.scrollIntoView({ block: "nearest" });
      }
    });
  };
  // A comma in quotes is a part of a name.
  const cut = (v) => {
    let q = false;
    let i = 0;
    for (let k = 0; k < v.length; k++) {
      if (v[k] === '"') q = !q;
      else if (!q && (v[k] === "," || v[k] === ";")) i = k + 1;
    }
    return i;
  };
  const pick = (c) => {
    const i = cut(input.value);
    input.value = d[name] = input.value.slice(0, i).trimEnd() + (i ? " " : "") + named(c) + ", ";
    hide();
    showSave();
    input.focus();
    input.scrollLeft = input.scrollWidth;
  };
  const show = async () => {
    const mine = ++asked;
    const i = cut(input.value);
    const words = wordsOf(input.value.slice(i));
    if (!words.length || input.selectionStart < i) return hide();
    const all = (await contacts) ?? [];
    if (mine !== asked || document.activeElement !== input) return;
    const used = input.value.slice(0, i).toLowerCase();
    const score = (c) => {
      const n = wordsOf(c.name || "");
      const a = c.addr.toLowerCase();
      if (!words.every((w) => a.includes(w) || n.some((x) => x.includes(w)))) return 0;
      return words.every((w) => a.startsWith(w) || n.some((x) => x.startsWith(w))) ? 2 : 1;
    };
    list = all
      .map((c) => [score(c), c])
      .filter(([s, c]) => s && !used.includes(c.addr.toLowerCase()))
      .sort((x, y) => y[0] - x[0])
      .slice(0, 6)
      .map(([, c]) => c);
    if (!list.length || (list.length === 1 && input.value.slice(i).trim().toLowerCase() === list[0].addr.toLowerCase()))
      return hide();
    box.replaceChildren(
      ...list.map((c, k) =>
        el(
          "div",
          {
            class: "opt",
            role: "option",
            id: `people-${name}-${k}`,
            "aria-selected": "false",
            onpointerdown: (e) => {
              e.preventDefault();
              pick(c);
            },
            onpointermove: () => at !== k && mark(k),
          },
          avatar(c.name || c.addr, c.addr),
          el("div", { class: "cut" }, lit(c.name || c.addr, words)),
          c.name && c.name !== c.addr && el("div", { class: "cut dim" }, lit(c.addr, words)),
        ),
      ),
    );
    box.hidden = false;
    input.setAttribute("aria-expanded", "true");
    mark(0);
  };
  const input = el("input", {
    name,
    value: d[name],
    autocomplete: "off",
    spellcheck: "false",
    role: "combobox",
    "aria-expanded": "false",
    "aria-autocomplete": "list",
    "aria-controls": box.id,
    oninput: (e) => {
      d[name] = e.target.value;
      show();
    },
    onblur: hide,
    onkeydown: (e) => {
      if (box.hidden || e.isComposing || e.ctrlKey || e.metaKey) return;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        mark((at + (e.key === "ArrowDown" ? 1 : list.length - 1)) % list.length);
      } else if (e.key === "Enter" || (e.key === "Tab" && !e.shiftKey)) {
        e.preventDefault();
        pick(list[at]);
      } else if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        hide();
      }
    },
  });
  return el("label", { class: "to" }, el("span", {}, label), input, box);
}
const MAX_FILES = 20 * 1024 * 1024; // the same limit as on the server
function addFiles(list) {
  const d = compose;
  const all = [...d.files, ...[...list].map((file) => ({ file, name: file.name, size: file.size }))];
  if (all.reduce((n, f) => n + f.size, 0) > MAX_FILES) return toast(tr("files-big"), { bad: true });
  d.files = all;
  renderFiles();
}
function renderFiles() {
  const d = compose;
  const box = $("#draft .attached");
  box.hidden = !d.files.length;
  box.replaceChildren(
    ...d.files.map((f) =>
      el(
        "span",
        { class: "file" },
        icon("file"),
        el("span", { class: "cut" }, f.name),
        el("span", { class: "dim num" }, size(f.size)),
        iconBtn("close", tr("remove-item", { item: f.name }), () => {
          d.files = d.files.filter((x) => x !== f);
          renderFiles();
        }),
      ),
    ),
  );
  showSave();
}
// Formatting in the editor. insertText keeps Ctrl + Z.
function put(t, from, to, s, a = from + s.length, z = a) {
  t.focus();
  t.setSelectionRange(from, to);
  if (!document.execCommand(s ? "insertText" : "delete", false, s)) {
    t.setRangeText(s, from, to);
    t.dispatchEvent(new Event("input"));
  }
  t.setSelectionRange(a, z);
}
// The same button also removes the mark.
function wrap(t, sign) {
  let a = t.selectionStart;
  let z = t.selectionEnd;
  const v = t.value;
  const n = sign.length;
  while (a < z && /\s/.test(v[a])) a++;
  while (z > a && /\s/.test(v[z - 1])) z--;
  const x = v.slice(a, z);
  const before = v.slice(0, a).match(/\**$/)[0].length;
  const after = v.slice(z).match(/^\**/)[0].length;
  const all = Math.min(before, after);
  if (n === 2 ? all >= 2 : all % 2) return put(t, a - n, z + n, x, a - n, z - n);
  // Each line gets its own marks, because a mark ends with the line.
  const s = x.includes("\n")
    ? x.replace(/^(\s*(?:[-*>] |\d+\. )?)(\S.*?)(\s*)$/gm, `$1${sign}$2${sign}$3`)
    : sign + x + sign;
  x.includes("\n") ? put(t, a, z, s, a, a + s.length) : put(t, a, z, s, a + n, z + n);
}
const LINES = { "# ": /^#{1,3} /, "- ": /^[-*] /, "1. ": /^\d+\. /, "> ": /^> ?/ };
function lineMark(t, sign) {
  const v = t.value;
  const a = v.lastIndexOf("\n", t.selectionStart - 1) + 1;
  const end = v.indexOf(
    "\n",
    Math.max(a, t.selectionEnd - (t.selectionEnd > t.selectionStart && v[t.selectionEnd - 1] === "\n")),
  );
  const z = end < 0 ? v.length : end;
  const lines = v.slice(a, z).split("\n");
  const full = lines.filter((l) => l.trim());
  const off = full.length && full.every((l) => LINES[sign].test(l));
  let n = 0;
  const s = lines
    .map((l) => {
      if (!l.trim() && lines.length > 1) return l;
      if (off) return l.replace(LINES[sign], "");
      if (sign !== "> ") for (const [k, re] of Object.entries(LINES)) if (k !== "> ") l = l.replace(re, "");
      return (sign === "1. " ? `${++n}. ` : sign) + l;
    })
    .join("\n");
  put(t, a, z, s, lines.length > 1 ? a : a + s.length, a + s.length);
}
function addLink(t) {
  const a = t.selectionStart;
  const x = t.value.slice(a, t.selectionEnd).trim();
  const url = /^https?:\/\/\S+$/.test(x);
  const s = url ? `[](${x})` : `[${x}](https://)`;
  url || !x ? put(t, a, t.selectionEnd, s, a + 1) : put(t, a, t.selectionEnd, s, a + x.length + 3, a + s.length - 1);
}
// Enter goes on with a list. Enter on an empty item ends it.
function nextItem(e) {
  const t = e.target;
  const at = t.selectionStart;
  const from = t.value.lastIndexOf("\n", at - 1) + 1;
  const m = t.value.slice(from, at).match(/^(\s*)(?:([-*])|(\d+)\.) (.*)$/);
  if (!m || e.isComposing || e.shiftKey || at !== t.selectionEnd) return;
  if (
    m[3] &&
    m[4] &&
    m[3] !== "1" &&
    !/^\s*\d+\. /.test(
      t.value
        .slice(0, Math.max(0, from - 1))
        .split("\n")
        .pop(),
    )
  )
    return; // a date, such as "30. grudnia"
  e.preventDefault();
  m[4].trim() ? put(t, at, at, `\n${m[1]}${m[2] ?? +m[3] + 1 + "."} `) : put(t, from, at, "");
}
const FORMAT = {
  bold: ["Ctrl + B", (t) => wrap(t, "**")],
  italic: ["Ctrl + I", (t) => wrap(t, "*")],
  chain: ["Ctrl + K", addLink],
  heading: ["", (t) => lineMark(t, "# ")],
  bullets: ["", (t) => lineMark(t, "- ")],
  numbers: ["", (t) => lineMark(t, "1. ")],
  quote: ["", (t) => lineMark(t, "> ")],
};
function formatBar(d, text) {
  const page = el("div", { class: "preview text", hidden: true, tabindex: 0, "aria-label": tr("preview") });
  const btn = ([k, [keys, f]]) => iconBtn(k, tr("fmt-" + k) + (keys && `, ${keys}`), () => f(text));
  const btns = Object.entries(FORMAT).map(btn);
  const eye = iconBtn(
    "eye",
    tr("preview"),
    async () => {
      const on = page.hidden;
      if (on) {
        try {
          page.innerHTML = await api("preview", { Text: d.text });
        } catch (e) {
          return toast(srv(e.message), { bad: true });
        }
        for (const a of page.querySelectorAll("a")) {
          a.target = "_blank";
          a.rel = "noopener noreferrer";
        }
      }
      page.hidden = !on;
      text.hidden = on;
      eye.classList.toggle("lit", on);
      eye.setAttribute("aria-pressed", String(on));
      for (const b of btns) b.disabled = on;
      if (!on) text.focus();
    },
    "",
    { "aria-pressed": "false" },
  );
  text.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) return nextItem(e);
    const f =
      (e.ctrlKey || e.metaKey) &&
      !e.altKey &&
      !e.shiftKey &&
      { b: "bold", i: "italic", k: "chain" }[e.key.toLowerCase()];
    if (f) {
      e.preventDefault();
      FORMAT[f][1](text);
    }
  });
  return [
    el(
      "div",
      { class: "fmt", role: "toolbar", "aria-label": tr("formatting") },
      parts(btns.slice(0, 3), btns.slice(3)),
      el("span", { class: "grow" }),
      eye,
    ),
    page,
  ];
}
function composeView() {
  const d = compose;
  const input = (label, name) =>
    el(
      "label",
      { class: "to" },
      el("span", {}, label),
      el("input", {
        name,
        value: d[name],
        autocomplete: "off",
        spellcheck: "false",
        oninput: (e) => {
          d[name] = e.target.value;
        },
      }),
    );
  const more = d.cc || d.bcc;
  const extra = el("div", { hidden: !more }, addressInput(d, "cc", "Cc"), addressInput(d, "bcc", "Bcc"));
  const from = select({
    label: tr("col-from"),
    cls: "flat writer",
    value: d.account,
    disabled: !!d.replyTo || !!d.draft,
    onchange: (id) => signAgain(d, id),
    options: state.accounts.map((a) => ({ value: a.id, text: a.fromAddr || a.name, mark: avatar(a.name, a.name) })),
  });
  const text = el("textarea", {
    name: "text",
    "aria-label": tr("text"),
    oninput: (e) => {
      d.text = e.target.value;
    },
  });
  text.value = d.text;
  const [format, page] = formatBar(d, text);
  const pickFiles = el("input", {
    type: "file",
    multiple: true,
    hidden: true,
    onchange: (e) => {
      addFiles(e.target.files);
      e.target.value = "";
    },
  });
  const dropped = (e) => e.dataTransfer?.types.includes("Files");
  const form = el(
    "form",
    {
      class: "compose",
      onsubmit: (e) => {
        e.preventDefault();
      },
      oninput: showSave,
      ondragover: (e) => {
        if (dropped(e)) {
          e.preventDefault();
          form.classList.add("drop");
        }
      },
      ondragleave: (e) => {
        if (!form.contains(e.relatedTarget)) form.classList.remove("drop");
      },
      ondrop: (e) => {
        form.classList.remove("drop");
        if (dropped(e)) {
          e.preventDefault();
          addFiles(e.dataTransfer.files);
        }
      },
      onpaste: (e) => {
        if (e.clipboardData.files.length) {
          e.preventDefault();
          addFiles(e.clipboardData.files);
        }
      },
    },
    el(
      "div",
      { class: "to-row" },
      addressInput(d, "to", tr("to")),
      !more &&
        el(
          "button",
          {
            type: "button",
            class: "dim",
            onclick: (e) => {
              extra.hidden = false;
              e.target.remove();
              extra.querySelector("input").focus();
            },
          },
          "Cc",
        ),
    ),
    extra,
    input(tr("col-subject"), "subject"),
    el("div", { class: "files attached", hidden: true }),
    format,
    text,
    page,
    pickFiles,
  );
  queueMicrotask(renderFiles);
  return [
    el(
      "div",
      { class: "bar" },
      from,
      el("span", { class: "grow" }),
      parts([iconBtn("clip", tr("attach"), () => pickFiles.click())], [iconBtn("remove", tr("discard"), dropCompose)]),
      el(
        "button",
        {
          type: "button",
          class: "btn quiet keep",
          onclick: saveDraft,
          "aria-label": tr("leave-save"),
          "data-tip": `${tr("leave-save")}, Ctrl + S`,
        },
        icon("drafts"),
        el("span", {}, tr("leave-save")),
      ),
      el("button", { type: "button", class: "btn send", onclick: send, "data-tip": "Ctrl + Enter" }, tr("send")),
      iconBtn(
        "down",
        tr("draft-shrink"),
        () => {
          d.small = true;
          arrange();
          renderList();
        },
        "shrink",
      ),
      iconBtn("close", tr("close"), async () => {
        if (await leaveCompose()) {
          renderList();
          renderRead();
        }
      }),
    ),
    el(
      "div",
      { class: "state" },
      chip(tr("draft-mark"), "amber"),
      d.copied &&
        el(
          "span",
          { class: "copied" },
          tr("copy-of", {
            date: new Date(d.copied * 1000).toLocaleDateString(locale(), {
              day: "numeric",
              month: "long",
              year: "numeric",
            }),
          }),
        ),
      d.lost && chip(tr("copy-lost"), "amber"),
      d.noFiles && chip(tr("copy-files"), "amber"),
      el("span", { class: "saved", role: "status" }),
    ),
    form,
  ];
}

// ---- unsubscribe ----

function unsubscribe(id, u, who, last) {
  if (u.risky && !confirm(tr("unsub-ask", { who }))) return;
  // Open the page inside the click, or the browser blocks it.
  // The page can fail, so the sender stays in the list and its last mail opens too.
  if (u.method === "link") {
    openOut(u.url);
    toast(tr("unsub-finish"));
    return last && open(last);
  }
  return left(id);
}
const left = (id) => run("unsub", { ID: id, Risk: true }, () => tr("unsub-done"));
const METHOD = { post: ["leave", "unsubscribe"], mail: ["leave", "unsub-mail"], link: ["link", "unsub-page"] };
const unsubBtn = (id, u, who, last) =>
  iconBtn(
    METHOD[u.method][0],
    `${tr(METHOD[u.method][1])}, ${u.host}`,
    () => unsubscribe(id, u, who, last),
    u.risky ? "risk" : "",
  );
const unsafeMail = (m) => m.group === GROUP.SUSPICIOUS || m.group === GROUP.SPAM || !!m.warn || m.body?.bad?.length > 0;
function unsubList() {
  const ls = leaves.filter(
    (l) =>
      (sum(l.inbox) || sum(l.spam)) &&
      wordsOf(query).every((w) =>
        wordsOf(l.name + " " + l.sender)
          .join(" ")
          .includes(w),
      ),
  );
  const mine = (l) => (account ? (l.ids[account] ?? []) : Object.values(l.ids).flat());
  const box = (l) => mine(l).filter((id) => id > 0); // spam has negative numbers
  const mailOf = (l) => (account && l.mails[account]) || l.mail;
  const total = (l) => sum(l.inbox) + sum(l.spam);
  const ids = (l) => [...new Set([...Object.keys(l.inbox), ...Object.keys(l.spam)])].map(Number);
  return [
    bar(tr("unsubscribe"), el("span", { class: "dim num" }, num(ls.length))),
    scroll(
      ls.length
        ? dataTable("unsub", {
            label: tr("senders"),
            rows: ls,
            cls: () => "group",
            onrow: (l) => open(mailOf(l)),
            cols: [
              { at: "lead", w: "34px", cell: (l) => avatar(l.name, l.sender) },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (l) => l.name || l.sender,
                cell: (l) => twoLines(l.name || shown(l), l.name && shown(l)),
              },
              {
                at: "sub",
                w: "minmax(0, 1.6fr)",
                key: "last",
                text: tr("col-last"),
                up: true,
                by: (l) => mailOf(l).subject,
                cell: (l) =>
                  el(
                    "span",
                    { class: "end" },
                    l.unsub.risky && chip(tr("risky"), "red"),
                    sum(l.spam) > 0 && chip(tr("group-spam"), "grey"),
                    l.still && chip(tr("still-writes"), "amber"),
                    el("span", { class: "cut" }, mailOf(l).subject || tr("no-subject")),
                  ),
              },
              {
                w: "auto",
                cell: (l) =>
                  el(
                    "span",
                    { class: "end" },
                    !account && state.accounts.length > 1 && ids(l).map((id) => chip(accName(id), "grey")),
                  ),
              },
              {
                w: "64px",
                right: true,
                key: "latest",
                text: tr("col-latest"),
                by: (l) => mailOf(l).date,
                cell: (l) => el("span", { class: "when num" }, when(mailOf(l).date)),
              },
              {
                at: "side",
                w: "64px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: total,
                cell: (l) => count1(total(l)),
              },
              {
                at: "acts",
                w: "144px",
                cell: (l) =>
                  el(
                    "div",
                    { class: "acts" },
                    l.unsub.method === "link" && iconBtn("ok", tr("unsub-left"), () => left(l.id)),
                    unsubBtn(l.id, l.unsub, l.name || l.sender, mailOf(l)),
                    box(l).length > 0
                      ? iconBtn("archive", tr("leave-archive"), () => archive(box(l)))
                      : el("span", { class: "ib" }),
                    mine(l).length > 0
                      ? iconBtn("remove", tr("leave-delete"), () => trash(mine(l)))
                      : el("span", { class: "ib" }),
                  ),
              },
            ],
          })
        : nothing(),
    ),
  ];
}

// ---- new mail in a group ----

// The marks of the open group stay on its rows until the user goes to another group.
const arrived = new Map();
const before = new Map(); // before: the newest mail of the last visit, per row and account
let arrivedIn = "";
const freshOf = (r) => sum(state.fresh[r.key] ?? {});
const freshIn = (rows) => rows.reduce((n, r) => n + freshOf(r), 0);
const arrow = (n) =>
  n > 0 && el("span", { class: "arrived num", title: tr("arrived", { n }) }, icon("arrived"), el("span", {}, num(n)));
const cameNow = (m) => m.id > (before.get(m.key)?.[m.account] ?? Infinity);
// A new mail that the user reads is not new anymore, so its row loses the mark too.
const newIn = (r) => Math.min(arrived.get(r.key) ?? 0, sum(r.unread));
// The open group is seen. A page in the background is not.
function visit() {
  const { kind, arg, sub, h } = parse();
  const here = kind === "g" ? h : kind === "key" ? arrivedIn : "";
  if (here !== arrivedIn) {
    arrived.clear();
    before.clear();
    arrivedIn = here;
  }
  if (kind !== "g" || arg === "7" || query || document.hidden) return;
  const rows = (sub ? ofKind(sub) : state.rows.filter(inGroup(Number(arg)))).filter((r) => freshOf(r));
  if (!rows.length) return;
  const places = new Set();
  for (const r of rows) {
    before.set(r.key, { ...state.since[r.key], ...before.get(r.key) });
    arrived.set(r.key, (arrived.get(r.key) ?? 0) + freshOf(r));
    for (const id of account ? [account] : Object.keys(state.fresh[r.key])) {
      places.add(`${r.group === GROUP.PROTECTED ? "2/" + r.reasons[0] : r.group}@${id}`);
      delete state.fresh[r.key][id];
    }
  }
  api("visit", { Places: [...places], Newest: state.newest }).catch(() => {}); // the next visit tries again
}
document.addEventListener("visibilitychange", () => {
  if (state && !document.hidden && arrivedIn) {
    visit();
    renderSide();
    if (!current && !maker) renderList();
  }
});

// ---- empty pages ----

// The first name of the user, if all accounts in view agree about it.
function firstName() {
  const names = new Set(
    state.accounts
      .filter((a) => !account || a.id === account)
      .map((a) => (a.fromName ?? "").trim().split(/\s+/)[0])
      .filter(Boolean),
  );
  return names.size === 1 ? [...names][0] : "";
}
const goTo = (h) => () => {
  location.hash = encodeURIComponent(h);
};
function nothing() {
  const { kind, arg, sub } = parse();
  const box = folder();
  const role = roleIn(box);
  const say = (id, name, args, ...acts) => empty(name, tr("blank-" + id, args), tr(`blank-${id}-about`, args), ...acts);
  const mine = state.accounts.filter((a) => !account || a.id === account);
  const dead = mine.filter((a) => !a.lastScan && a.lastError);
  if (mine.length && dead.length === mine.length)
    return empty("suspicious", tr("no-answer", { n: dead.length, name: dead[0].name }), srv(dead[0].lastError), [
      tr("try-again"),
      () => scan(),
    ]);
  if (query) {
    if (query && inside.wait && inside.at === insideAt()) return say("looking", "search", { q: query });
    const spam = kind === "g" && arg === "7";
    return say(
      spam ? "search-spam" : "search",
      "search",
      { q: query },
      [
        tr("search-clear"),
        () => {
          q.value = "";
          search();
        },
      ],
      !spam && !box && kind !== "unsub" && [tr("blank-in-spam"), goTo(pageOf(GROUP.SPAM))],
    );
  }
  const all = account &&
    state.accounts.length > 1 && [
      tr("blank-all"),
      () => {
        account = 0;
        go();
      },
    ];
  const name = firstName();
  if (kind === "key")
    return say("done", "ok", {}, [
      tr("back"),
      () => {
        location.hash = cameFrom || "inbox";
      },
    ]);
  if (box) return PLACES.includes(role) ? say(role, ROLES[role], {}, box.role && all) : say("folder", "folder");
  if (kind === "unread") return say("unread", "read", {}, all);
  if (kind === "starred") return say("starred", "star", {}, all);
  if (kind === "unsub") return say("unsub", "leave", {}, all);
  if (sub)
    return say("kind", kindIcon(sub), { name: kindName(sub) }, [tr("group-words"), () => groupItems(sub)[1].run()]);
  if (kind === "g") return say("g" + arg, GROUPS[arg], {}, all);
  return empty("ok", tr(name ? "blank-inbox-name" : "blank-inbox", { name }), tr("blank-inbox-about"), all);
}

// ---- views ----

function render() {
  visit();
  renderSide();
  renderTop();
  renderList();
  renderRead();
  dragged?.mark();
}

// Lines of the menu that the user can switch off. The groups always stay.
const MENU = () => [
  ["inbox", "inbox", tr("whole-inbox")],
  ["unread", "unread", tr("unread")],
  ["starred", "star", tr("starred")],
  ...PLACES.map((p) => [p, ROLES[p], roleName(p)]),
  ["unsub", "leave", tr("unsubscribe")],
  ["folders", "folder", tr("folders")],
];
const off = (line) => look().off.includes(line);
const hasPlace = (role) =>
  state.accounts.some((a) => (!account || a.id === account) && a.folders.some((f) => f.role === role));
function renderSide() {
  hintSoon();
  const { h } = parse();
  const inbox = state.rows.filter((r) => r.group !== GROUP.SPAM);
  // Protected and its groups stay in the menu with a 0.
  const link = (to, mark, text, n, fresh, came = 0) =>
    el(
      "a",
      {
        class: "nav",
        oncontextmenu: (e) => context(e, () => viewMenu(to)),
        href: "#" + encodeURIComponent(to),
        "aria-current": h === to ? "page" : null,
        "aria-label": came ? `${text}, ${tr("arrived", { n: came })}` : text,
        title: text,
      },
      typeof mark === "string" ? icon(mark) : mark,
      el("span", { class: "name" }, text),
      arrow(came) || null,
      n || to.startsWith(pageOf(GROUP.PROTECTED)) ? el("span", { class: "num" + (fresh ? " new" : "") }, num(n)) : null,
    );
  const size = (id) =>
    num(inbox.reduce((t, r) => t + (id ? (r.counts[id] ?? 0) : Object.values(r.counts).reduce((x, y) => x + y, 0)), 0));
  const top = $("#side").scrollTop;
  $("#side").replaceChildren(
    ...groupOrder()
      .map((g) => {
        const n = count(state.rows.filter(inGroup(g)), "counts");
        const to = link(
          pageOf(g),
          GROUPS[g],
          groupName(g),
          n,
          false,
          g === GROUP.SPAM ? 0 : freshIn(state.rows.filter(inGroup(g))),
        );
        return n || g === GROUP.PATTERNS || g === GROUP.PROTECTED || (g === GROUP.SPAM && ourSpam())
          ? [
              g === GROUP.PROTECTED && (n || guarded().some((k) => !ruleOf(k).off)) ? foldRow(to) : to,
              g === GROUP.PROTECTED &&
                kindsOpen() &&
                guarded().map((k) => {
                  const n = count(ofKind(k), "counts");
                  return (
                    (n > 0 || !ruleOf(k).off) &&
                    el(
                      "div",
                      { class: "kind" },
                      link(pageOf(GROUP.PROTECTED, k), kindIcon(k), kindName(k), n, false, freshIn(ofKind(k))),
                    )
                  );
                }),
            ]
          : "";
      })
      .flat(2)
      .filter(Boolean),
    el("div", { class: "sep" }),
    ...[
      !off("inbox") && link("inbox", "inbox", tr("whole-inbox"), count(inbox, "counts")),
      !off("unread") && link("unread", "unread", tr("unread"), count(inbox, "unread"), true),
      !off("starred") && link("starred", "star", tr("starred"), count(inbox, "starred")),
      ...PLACES.map((p) => !off(p) && hasPlace(p) && link(p, ROLES[p], roleName(p))),
      !off("unsub") && state.unsubs > 0 && link("unsub", "leave", tr("unsubscribe"), account ? 0 : state.unsubs),
    ].filter(Boolean),
    folderTree(link),
  );
  $("#side").scrollTop = top;
  renderMe(size);
}
// The button in the top bar: when the last scan was, what the app does now, or what went wrong. A click scans.
let doing = "";
const status = el("button", { type: "button", id: "status", onclick: () => scan() });
const renewal = el("span", { id: "renewal" });
const signal = el("div", { id: "signal" }, toastBox, renewal, status); // messages cover the buttons
// The button for a new version of Sheaf. It shows only if there is one.
function tellNew() {
  const u = state.window?.update;
  const step = u?.step ?? "";
  const key = step + u?.version;
  if (renewal.dataset.key === key) return;
  renewal.dataset.key = key;
  const tip = step && tr(step === "new" && u.byHand ? "update-page" : "update-" + step, { version: u.version });
  renewal.replaceChildren(
    ...(!step
      ? []
      : step === "loading"
        ? [el("span", { class: "ib", role: "status", "aria-label": tip, "data-tip": tip }, iconSpin())]
        : [iconBtn("update", tip, step === "ready" ? restart : getNew, "lit")]),
  );
}
// A scan can replace the state during the wait, so the answer goes into the newest one.
const renew = async (Do) => {
  const u = await api("window/update", { Do });
  state.window.update = u;
  tellNew();
  return u;
};
async function getNew() {
  const u = state.window.update;
  if (!u.byHand) {
    state.window.update = { ...u, step: "loading" };
    tellNew();
  }
  try {
    const now = await renew("get");
    if (now.step === "ready")
      toast(tr("update-ready", { version: now.version }), { stay: true, act: [tr("restart"), restart] });
  } catch (e) {
    state.window.update = u;
    tellNew();
    toast(srv(e.message), { bad: true });
  }
}
// Nothing gets lost: an open mail asks first, and moves in the queue go out before the restart.
async function restart() {
  if (compose && !(await leaveCompose())) return;
  toast(tr("update-restart"), { stay: true });
  if (queue.length) await drain();
  while (queuing() || busy || scanning) await sleep(200);
  try {
    await renew("restart");
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
function tell(text) {
  doing = text;
  tellFresh();
}
function tellFresh() {
  tellNew();
  const mine = state.accounts.filter((a) => !account || a.id === account);
  const on = scanning || busy > 0;
  const set = (cls, text, tip) => {
    status.className = cls;
    status.dataset.tip = tip;
    status.setAttribute("aria-label", on ? text : `${text}. ${tr("scan")}`);
  };
  status.hidden = !state.accounts.length;
  status.disabled = on;
  if (on) {
    const text = srv(doing) || tr(scanning ? "scan-start" : "working");
    const [, n, all] = /(\d+) of (\d+)/.exec(doing) ?? [];
    if (!status.classList.contains("on")) status.replaceChildren(iconSpin(), el("span", { class: "cut" }), el("i"));
    set("on" + (all > 0 ? "" : " blind"), text, text);
    status.children[1].textContent = text;
    status.children[2].style.setProperty("--done", all > 0 ? Math.max(0.04, n / all) : 0);
    return;
  }
  // The note about a failed scan stays until a scan works.
  const failed = mine.filter((a) => a.lastError);
  const last = Math.min(...mine.map((a) => a.lastScan));
  const text = failed.length
    ? tr("no-answer", { n: failed.length, name: failed[0].name })
    : last
      ? tr("checked", { at: when(last) })
      : tr("scan");
  set(
    failed.length ? "bad" : "",
    text,
    failed.length ? failed.map((a) => `${a.name}: ${srv(a.lastError)}`).join("\n") : `${tr("scan")} (.)`,
  );
  status.replaceChildren(
    icon(failed.length ? "suspicious" : "ok", "now"),
    icon("scan", "again"),
    el("span", { class: "cut" }, text),
  );
}
// The card of the account.
const info = el("span", { id: "info", class: "cut dim" });
function renderMe(size) {
  const face = (id) => (id ? avatar(accName(id), accName(id)) : el("span", { class: "av c-violet" }, icon("inbox")));
  const pick = select({
    label: tr("account"),
    cls: "who",
    value: account,
    mark: face(account),
    onchange: (id) => {
      account = id;
      go();
    },
    options: [
      ...[0, ...state.accounts.map((a) => a.id)].map((id) => ({
        value: id,
        text: accName(id),
        side: size(id),
        mark: face(id),
      })),
      {
        value: "add",
        text: tr("add-account"),
        line: true,
        mark: el("span", { class: "av c-grey" }, icon("plus")),
        action: () => {
          location.hash = "settings%2Faccounts";
        },
      },
    ],
  });
  info.textContent = account
    ? (state.accounts.find((a) => a.id === account)?.username ?? "")
    : state.accounts.map((a) => a.name).join(", ");
  pick.querySelector(".name").after(info);
  tellFresh();
  $("#me").replaceChildren(...[pick, tool("settings/accounts", "accounts", "settings")].filter(Boolean));
}
const tool = (to, mark, tip, text) =>
  el(
    "a",
    {
      class: text ? "tool" : "ib",
      href: "#" + encodeURIComponent(to),
      "aria-label": tr(tip),
      "data-tip": text ? null : tr(tip),
      "aria-current": parse().h.split("/")[0] === to.split("/")[0] ? "page" : null,
    },
    icon(mark),
    text && el("span", {}, tr(tip)),
  );

// The kinds below "Protected" fold away. The page of a kind keeps them open.
const kindsOpen = () => state.prefs.kinds !== "0" || !!parse().sub;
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
    open ? "down" : "",
    { "aria-expanded": String(open) },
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
function folderTree(link) {
  if (off("folders")) return "";
  const mine = state.accounts
    .filter((a) => !account || a.id === account)
    .map((a) => tree(a, link))
    .filter(Boolean);
  if (!mine.length) return "";
  const open = state.prefs.folders === "1";
  const t = el(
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
  t.open = open || !!folder()?.name;
  t.querySelector("summary").addEventListener("click", () => pref("folders", t.open ? "" : "1")); // the click comes before the change
  t.addEventListener("toggle", () => {
    if (t.open && t.contains(document.activeElement))
      (mine[0].querySelector(".nav") ?? t).scrollIntoView({ block: "center" });
  });
  return t;
}
// Folders only show how the mail server looks. All work happens in groups.
function tree(a, link) {
  const links = a.folders
    .filter((f) => f.name && !PLACES.includes(f.role))
    .sort((x, y) => (y.role === "spam") - (x.role === "spam") || x.name.localeCompare(y.name))
    .map((f) => el("div", { class: "own" }, link(`f/${a.id}/${f.name}`, ROLES[f.role] ?? "folder", f.name)));
  if (!links.length) return null;
  if (account || state.accounts.length === 1) return el("div", { class: "tree" }, links);
  const t = el(
    "details",
    {
      class: "tree",
      ontoggle: () => {
        t.open ? openTrees.add(a.id) : openTrees.delete(a.id);
      },
    },
    el(
      "summary",
      { class: "nav", title: a.name },
      avatar(a.name, a.name),
      el("span", { class: "name" }, a.name),
      icon("go", "turn"),
    ),
    links,
  );
  t.open = openTrees.has(a.id) || folder()?.account === a.id;
  return t;
}
function renderTop() {
  $("#new").replaceChildren(
    brand(),
    el(
      "button",
      {
        type: "button",
        class: "btn",
        "aria-label": tr("write"),
        title: `${tr("write")} (c)`,
        disabled: !state?.accounts.length,
        onclick: () => write(),
      },
      icon("write"),
      el("span", {}, tr("write")),
    ),
  );
  $("#foot").replaceChildren(tool("rules", "rules", "rules", true), tool("log", "log", "undo-log", true));
  if (!busy && !scanning) doing = "";
  if (signal.parentNode !== $("#scan")) $("#scan").replaceChildren(signal);
  if (state) tellFresh();
}

// Two bubbles, one time each: what "Whole inbox" is, then a review of the starred mail.
const hintBox = el("div", { id: "hint", role: "status", hidden: true });
document.body.append(hintBox);
const STEPS = { inbox: "1", starred: "2" };
const hintStep = () =>
  !state.accounts.length || firstScan()
    ? ""
    : !state.prefs.intro && !off("inbox")
      ? "inbox"
      : state.prefs.intro !== "2" &&
          !off("starred") &&
          count(
            state.rows.filter((r) => r.group !== GROUP.SPAM),
            "starred",
          ) > 0
        ? "starred"
        : "";
const hintDone = (step = hintStep()) => {
  if (step) {
    pref("intro", STEPS[step]);
    placeHint();
  }
};
function fillHint(step) {
  const n = count(
    state.rows.filter((r) => r.group !== GROUP.SPAM),
    "starred",
  );
  const btn = (text, onclick, cls = "") => el("button", { type: "button", class: "btn " + cls, onclick }, tr(text));
  hintBox.replaceChildren(
    ...(step === "inbox"
      ? [el("b", {}, tr("whole-inbox")), el("div", {}, tr("hint-text")), btn("hint-ok", () => hintDone(step))]
      : [
          el("b", {}, tr("hint-stars", { n })),
          el("div", {}, tr("hint-stars-text")),
          el(
            "div",
            { class: "opt" },
            btn("hint-review", () => {
              hintDone(step);
              location.hash = "starred";
            }),
            btn("hint-later", () => hintDone(step), "quiet"),
          ),
        ]),
  );
}
// The bubble takes its place after the whole page is drawn, and again when the menu moves.
let hintFrame = 0;
const hintSoon = () => {
  cancelAnimationFrame(hintFrame);
  hintFrame = requestAnimationFrame(() => state && placeHint());
};
function placeHint() {
  const step = hintStep();
  const at = step && $(`#side a[href="#${step}"]`);
  hintBox.hidden = !at;
  if (!at) return;
  if (placeHint.step !== step) {
    placeHint.step = step;
    placeHint.y = -1;
    fillHint(step);
  }
  if (placeHint.y !== at.offsetTop) {
    placeHint.y = at.offsetTop;
    at.scrollIntoView({ block: "nearest" });
  } // the menu got longer or shorter
  const r = at.getBoundingClientRect();
  const box = $("#side").getBoundingClientRect();
  if (r.bottom > box.bottom + 1 || r.top < box.top - 1) {
    hintBox.hidden = true;
    return;
  } // the line is scrolled away
  const top = Math.max(8, Math.min(innerHeight - hintBox.offsetHeight - 8, r.top + r.height / 2 - 28));
  hintBox.style.left = r.right + 14 + "px";
  hintBox.style.top = top + "px";
  hintBox.style.setProperty("--tip", r.top + r.height / 2 - top - 6 + "px");
}
new ResizeObserver(() => {
  placeHint.step = "";
  hintSoon();
}).observe($("#side"));
$("#side").addEventListener("scroll", hintSoon);
$("#side").addEventListener("click", (e) => {
  const step = hintStep();
  if (step && e.target.closest(`a[href="#${step}"]`)) hintDone(step);
});

function renderList() {
  const { kind, arg } = parse();
  const list = $("#list");
  const focus = document.activeElement;
  const held = focus?.closest?.(".grip")?.closest(".unit")?.dataset;
  const top = $("#list .scroll")?.scrollTop ?? 0;
  const place = $("#list .table")?.place?.();
  arrange();
  if (!state.accounts.length && kind !== "settings") list.replaceChildren(...settings("accounts"));
  else if (kind === "settings") list.replaceChildren(...settings(arg));
  else if (kind === "rules") list.replaceChildren(...rules(arg));
  else if (kind === "unsub") list.replaceChildren(...unsubList());
  else if (kind === "log") list.replaceChildren(...log());
  else if (!showsMails()) list.replaceChildren(...groupList(Number(arg)));
  else if (seeking() === "groups")
    list.replaceChildren(
      picked(mails.wait ? [] : hits()) ?? el("div", { class: "bar" }, seekTabs(), looking()),
      ...nearNote(),
      scroll(mails.wait ? skeleton() : groupTable(0, hits())),
    );
  else list.replaceChildren(...mailList(kind, arg));
  const s = $("#list .scroll");
  const t = $("#list .table");
  t?.fit?.();
  if (t?.goto && place !== undefined) t.goto(place);
  else if (s) s.scrollTop = top;
  if (focus !== document.activeElement && list.contains(focus)) focus.focus({ preventScroll: true });
  if (held) focusGrip(held.unit, held.id);
}

const bar = (title, ...rest) =>
  el("div", { class: "bar" }, el("h1", { class: "cut" }, title), el("span", { class: "grow" }), rest);
const scroll = (...kids) => el("div", { class: "scroll" }, kids);
// Scam signs of several mails make one sentence. Protected mail tells the word that decided.
function why(r) {
  if (r.group === GROUP.PROTECTED)
    return (
      r.reasons.map((x) => (guarded().includes(x) ? kindName(x) : srv(x))).join(", ") +
      (r.because?.length ? ": " + r.because.map(srv).join(", ") : "")
    );
  const scam = "Looks like a scam: ";
  const signs = new Set(r.reasons.filter((x) => x.startsWith(scam)).flatMap((x) => x.slice(scam.length).split(", ")));
  return [...r.reasons.filter((x) => !x.startsWith(scam)), ...(signs.size ? [scam + [...signs].join(", ")] : [])]
    .map(srv)
    .join(". ");
}

// Why a rule does not move this mail.
const lockText = (r) =>
  tr("locked", { n: here(r).locked, kinds: r.locks.map(kindName).join(", ") }) +
  (r.lockedBy?.length ? ` (${r.lockedBy.map(srv).join(", ")})` : "");
const lockOf = (r) =>
  here(r).locked > 0 &&
  el("span", { class: "lock", role: "img", "aria-label": lockText(r), "data-tip": lockText(r) }, icon("protected"));
// Spam that a rule or the user put there stays out of sight until the switch is on.
const ourSpam = () =>
  count(
    state.rows.filter((r) => r.group === GROUP.SPAM && r.ours),
    "counts",
  );
const oursSwitch = () =>
  el(
    "label",
    { class: "with ours" },
    el("span", { class: "dim" }, tr("spam-ours", { n: ourSpam() })),
    toggle(
      look().ours,
      tr("spam-ours", { n: ourSpam() }),
      (on) => {
        chosen.clear();
        pref("look", JSON.stringify({ ...look(), ours: on }));
        render();
        document.querySelector('#list [data-word="ours"]')?.focus();
      },
      { "data-word": "ours", title: tr("spam-ours-about") },
    ),
  );
// The real address, if Apple hides it.
const shown = (x) => (x.real ? tr("via-hidden", { addr: x.real }) : (x.addr ?? x.sender));
function groupList(g) {
  const { sub } = parse();
  const rows = sub ? ofKind(sub) : state.rows.filter((r) => inGroup(g)(r) && sum(r.counts));
  return [
    picked(rows) ??
      bar(
        sub ? kindName(sub) : groupName(g),
        g !== GROUP.SPAM && !sub && count(rows, "unread") > 0 && readBtn({ Group: g }),
        g === GROUP.SUSPICIOUS &&
          rows.length > 0 && [
            wait(iconBtn("spam", tr("all-to-spam"), () => allAway("spam", "all-to-spam-ask", spammed))),
            iconBtn("remove", tr("all-to-trash"), () => allAway("delete", "all-to-trash-ask", deleted)),
          ],
        g === GROUP.SPAM && (ourSpam() > 0 || look().ours) && oursSwitch(),
        el("span", { class: "dim num" }, num(count(rows, "counts")), " "),
      ),
    scroll(groupTable(g, rows)),
  ];
}
// The bar over a group list while rows are selected.
function picked(rows) {
  const now = rows.filter((r) => chosen.has(r.key) && !r.moving);
  const keys = new Set(now.map((r) => r.key));
  for (const k of chosen) if (!keys.has(k)) chosen.delete(k);
  return now.length
    ? el(
        "div",
        { class: "bar" },
        el("h1", { class: "num cut" }, tr("selected", { n: now.length })),
        el("span", { class: "grow" }),
        parts(...bulk(now)),
      )
    : null;
}
// The actions for several rows. An action shows only if it fits the rows.
function bulk(rows) {
  const all = (...g) => rows.every((r) => g.includes(r.group));
  const send = (list) => {
    chosen.clear();
    enqueueAll(list);
  };
  const one = (r, action) => {
    const ids = accsOf(r);
    return decision(r, action, ids.length < 2 ? ids[0] : 0);
  };
  const each = (action) => () => send(rows.map((r) => one(r, action)));
  const off = new Set(state.builtins.filter((b) => b.off).map((b) => b.name));
  const can = (t) =>
    rows.filter((r) => r.group < GROUP.SPAM && r.sender.includes("@") && !(t === "Suspicious" && r.pattern));
  const targets = targetsOf().filter(
    (t) =>
      !off.has(t) &&
      !(t === "Patterns" && all(GROUP.PATTERNS)) &&
      !(t === "People" && all(GROUP.PEOPLE)) &&
      !(t === "Suspicious" && all(GROUP.SUSPICIOUS)) &&
      can(t).length,
  );
  const spam = rows.filter(
    (r) =>
      [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(r.group) ||
      ([GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE].includes(r.group) && r.sender.includes("@") && !ownAddr(r.sender)),
  );
  const whole = spam.filter((r) => r.group > GROUP.PATTERNS);
  const toSpam = async () => {
    if (
      whole.length &&
      look().ask &&
      !(await ask(
        tr("ban"),
        el(
          "div",
          {},
          tr("ban-many", { n: new Set(whole.map((r) => r.sender)).size }),
          el("div", { class: "dim" }, tr("ban-note")),
        ),
        tr("spam-always"),
        () => true,
      ))
    )
      return;
    send(
      spam.map((r) =>
        r.group === GROUP.SUSPICIOUS
          ? one(r, "spam")
          : spamRule(r.sender, r.group === GROUP.PATTERNS ? r.pattern : ALL, sum(r.counts), r),
      ),
    );
  };
  return [
    [
      targets.length > 0 &&
        iconBtn("tag", tr("change-group"), (e) =>
          menu(
            e.currentTarget ?? e.target.closest("button"),
            targets.map((t) => [
              kindName(t),
              guarded().includes(t) ? tr("group-protected") : "",
              () => send(can(t).map((r) => grouping(t, r.sender, r.pattern, r))),
            ]),
          ),
        ),
      all(GROUP.SUSPICIOUS) && iconBtn("ok", tr("sender-ok"), () => send(rows.map((r) => settle(r, "checked")))),
    ],
    [
      spam.length > 0 &&
        iconBtn("spam", tr(all(GROUP.SUSPICIOUS) ? "spam-once" : whole.length ? "ban" : "spam-always"), toSpam),
      all(GROUP.PATTERNS) && iconBtn("always", tr("archive-always"), each("always")),
      all(GROUP.PROTECTED, GROUP.PATTERNS, GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE) &&
        iconBtn("archive", tr("archive-once"), each("once")),
      all(GROUP.SPAM) && iconBtn("toinbox", tr("not-spam"), each("inbox")),
      all(GROUP.SUSPICIOUS, GROUP.SPAM) && iconBtn("remove", tr("delete"), each("trash")),
    ],
  ];
}
// Group 0 is a search, with rows of all groups.
function groupTable(g, rows) {
  const to = (r) => {
    location.hash = encodeURIComponent("key/" + r.key);
  };
  const fresh = (r) => g === GROUP.PEOPLE && sum(r.unread);
  const latest = g === GROUP.PROTECTED || g === GROUP.PEOPLE;
  const what = (r) =>
    r.pattern
      ? [r.group === GROUP.PROTECTED && [why(r), ": "], pattern(r.pattern, r.holes)]
      : why(r) || here(r).examples[0] || "";
  const free = rows.filter((r) => !r.moving);
  const full = free.length > 0 && chosen.size === free.length;
  const every = tick(full, tr("select-all"), () => {
    const some = chosen.size > 0;
    chosen.clear();
    if (!some) free.forEach((r) => chosen.add(r.key));
    renderList();
  });
  every.indeterminate = chosen.size > 0 && !full;
  const wide = Math.max(TOOL, ...rows.slice(0, 50).map((r) => widthOf(rowTools(r))));
  return rows.length
    ? dataTable({ [GROUP.PROTECTED]: "protected", [GROUP.PEOPLE]: "people", [GROUP.SPAM]: "spam" }[g] ?? "group", {
        label: g ? groupName(g) : tr("groups"),
        long: true,
        rows,
        above: g && arrived.size ? (r) => newIn(r) > 0 : null,
        pin: true,
        cls: (r) =>
          "group" +
          (chosen.has(r.key) ? " sel" : "") +
          (fresh(r) ? " fresh" : "") +
          (backAt?.key === r.key ? " was-open" : ""),
        onrow: to,
        onmenu: rowMenu,
        cols: [
          {
            at: "lead",
            w: "18px",
            text: every,
            cell: (r) => {
              const t = tick(chosen.has(r.key), tr("select"), (e) => {
                e.target.checked ? chosen.add(r.key) : chosen.delete(r.key);
                renderList();
              });
              t.disabled = !!r.moving;
              return t;
            },
          },
          { at: "lead", w: "34px", cell: (r) => avatar(r.name, r.sender) },
          {
            at: "main",
            key: "sender",
            text: tr("col-sender"),
            up: true,
            by: (r) => r.name || r.sender,
            cell: (r) =>
              el(
                "div",
                { class: "with-new" },
                el(
                  "button",
                  {
                    type: "button",
                    class: "cut",
                    onclick: (e) => {
                      e.stopPropagation();
                      to(r);
                    },
                  },
                  twoLines(
                    g ? r.name || shown(r) || tr("no-sender") : glow(r.name || shown(r)) || tr("no-sender"),
                    r.name && (g ? shown(r) : glow(shown(r))),
                  ),
                ),
                arrow(newIn(r)),
              ),
          },
          {
            at: "sub",
            w: "minmax(0, 1.9fr)",
            key: "what",
            text: tr(
              { 0: "col-pattern", 2: "col-last", 3: "col-pattern", 4: "col-example", 6: "col-last" }[g] ?? "col-reason",
            ),
            up: true,
            by: (r) => (latest ? here(r).last : r.pattern || why(r) || here(r).examples[0] || ""),
            cell: (r) =>
              here(r).folder && g !== GROUP.SPAM
                ? el(
                    "div",
                    { class: "folder" },
                    el(
                      "div",
                      { class: "cut dim pat", title: g === GROUP.PROTECTED ? why(r) : null },
                      latest ? here(r).last || tr("no-subject") : what(r),
                    ),
                    el(
                      "span",
                      { title: tr("all-in-folder", { name: here(r).folder }) },
                      chip(here(r).folder.split(/[/.]/).pop(), "grey"),
                    ),
                  )
                : el(
                    "div",
                    { class: "cut dim pat", title: g === GROUP.PROTECTED ? why(r) : null },
                    latest ? here(r).last || tr("no-subject") : what(r),
                  ),
          },
          !g && {
            w: "104px",
            key: "in",
            text: tr("group"),
            up: true,
            by: placeName,
            cell: (r) => chip(placeName(r), r.group === GROUP.SUSPICIOUS ? "red" : "grey"),
          },
          g === GROUP.PEOPLE && {
            w: "84px",
            right: true,
            key: "unread",
            text: tr("unread"),
            by: (r) => sum(r.unread),
            cell: (r) => fresh(r) > 0 && el("span", { class: "num fresh-n" }, num(fresh(r))),
          },
          g === GROUP.PATTERNS &&
            rows.some((r) => here(r).locked) && { w: "34px", key: "locked", text: "", cell: lockOf },
          g === GROUP.SPAM && {
            w: "92px",
            key: "good",
            text: tr("col-check"),
            by: (r) => Number(r.good),
            cell: (r) => (r.good ? chip(tr("maybe-good"), "green") : r.ours && chip(tr("spam-our"), "grey")),
          },
          {
            w: "60px",
            right: true,
            key: "latest",
            text: tr("col-latest"),
            by: (r) => here(r).latest,
            cell: (r) => el("span", { class: "when num" }, when(here(r).latest)),
          },
          {
            at: "side",
            w: "60px",
            right: true,
            key: "count",
            text: tr("col-mails"),
            by: (r) => sum(r.counts),
            cell: (r) => count1(sum(r.counts)),
          },
          { at: "acts", w: wide + "px", cell: (r) => el("div", { class: "acts" }, rowTools(r)) },
        ].filter(Boolean),
      })
    : firstScan()
      ? skeleton()
      : nothing();
}

function mailList(kind, arg) {
  const row = kind === "key" ? rowOf(arg) : null;
  const box = folder();
  const live = box && !box.local;
  const role = roleIn(box);
  const spam = (row?.group ?? (kind === "g" ? Number(arg) : 0)) === GROUP.SPAM;
  const away = live && !["sent", "drafts"].includes(role);
  const title = box
    ? roleName(role) || box.name
    : row
      ? row.name || shown(row)
      : { unread: tr("unread"), starred: tr("starred"), g: (!query || spam) && groupName(arg), key: tr("group") }[
          kind
        ] || tr("whole-inbox");
  const ids = [...selected];
  const picked = mails.items.filter((m) => selected.has(m.id));
  const all = tick(mails.items.length > 0 && ids.length === mails.items.length, tr("select-all"), (e) => {
    const some = selected.size > 0;
    selected.clear();
    if (e.target.checked && !some) mails.items.forEach((m) => selected.add(m.id));
    renderList();
  });
  all.indeterminate = ids.length > 0 && ids.length < mails.items.length;
  const head = el(
    "div",
    { class: "bar" },
    row &&
      iconBtn("back", tr("back"), () => {
        location.hash =
          cameFrom ||
          encodeURIComponent(`g/${row.group}` + (row.group === GROUP.PROTECTED ? "/" + row.reasons[0] : ""));
      }),
    ids.length
      ? el("h1", { class: "num cut" }, tr("selected", { n: ids.length }))
      : seeking()
        ? [seekTabs(), looking()]
        : el("h1", { class: "cut pat" }, row?.pattern ? pattern(row.pattern, row.holes) : title),
    el("span", { class: "grow" }),
    ids.length
      ? spam
        ? [iconBtn("toinbox", tr("not-spam"), () => toInbox(ids)), iconBtn("remove", tr("delete"), () => trash(ids))]
        : [
            parts(
              [
                starBtn(picked),
                picked.some((m) => !m.seen)
                  ? iconBtn("read", tr("mark-read"), () => flag(ids, true, true))
                  : iconBtn("unread", tr("mark-unread"), () => flag(ids, true, false)),
              ],
              live
                ? away && iconBtn("toinbox", tr("move-to-inbox"), () => toInbox(ids))
                : [
                    !picked.every((m) => m.group === GROUP.SUSPICIOUS) &&
                      iconBtn("archive", tr("archive"), () => archive(ids)),
                    canSpam(picked) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
                    iconBtn("remove", tr("delete"), () => trash(ids)),
                  ],
            ),
          ]
      : [
          el("span", { class: "dim num" }, mails.wait ? "" : seeking() ? "" : num(mails.total)),
          row && !query
            ? rowTools(row, true)
            : !live &&
              !spam &&
              !mails.near &&
              seeking() !== "groups" &&
              mails.items.some((m) => !m.seen) &&
              readBtn(viewOf(box)),
        ],
  ); // tools act on the whole group, not on the found part
  const body = scroll(
    mails.items.length ? mailTable(title, spam, live, all) : mails.wait || firstScan() ? skeleton() : nothing(),
  );
  if (mails.items.length < mails.total)
    body.append(
      moreMails(body, () => {
        all.checked = selected.size === mails.items.length;
        all.indeterminate = selected.size > 0 && !all.checked;
      }),
    );
  return [head, ...nearNote(), body];
}
// The next mails load before the end comes into view. The button also works after a failed load.
function moreMails(body, grown) {
  const box = el("div", { class: "more" });
  const idle = () =>
    box.replaceChildren(
      el("button", { type: "button", class: "btn quiet", onclick: next }, tr("show-more")),
      el("span", { class: "dim num" }, tr("shown", { n: mails.items.length, total: mails.total })),
    );
  const watch = () =>
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        if (!box.isConnected) return;
        pager?.disconnect();
        pager = new IntersectionObserver((e) => e.at(-1).isIntersecting && next(), {
          root: body,
          rootMargin: "1500px",
        });
        pager.observe(box);
      }),
    );
  async function next() {
    let ok = true;
    pager?.disconnect();
    box.replaceChildren(skeleton(3));
    try {
      await loadMails(true);
    } catch (e) {
      ok = false;
      toast(srv(e.message), { bad: true });
    }
    if (!box.isConnected) return;
    body.querySelector(".table").grow(mails.items);
    grown();
    if (mails.items.length >= mails.total) return box.remove();
    idle();
    if (ok) watch();
  }
  idle();
  watch();
  return box;
}
// The server sorts mail, because the page holds only a part. Other folders have a fixed order.
function mailTable(label, spam, live, all) {
  const single = parse().kind === "g" && parse().arg === "5" && !query;
  // Single shows the same actions as the lists of groups. Each row is one mail.
  const tools = (m) => {
    const r = rowOf(m.key);
    return [
      ...(r ? rowTools(r).filter((b) => b.item.icon !== "archive") : []),
      iconBtn("archive", tr("archive"), () => archive([m.id])),
      iconBtn("remove", tr("delete"), () => trash([m.id])),
    ];
  };
  const mark = (m) =>
    m.group === GROUP.SUSPICIOUS || m.warn
      ? icon("suspicious")
      : m.group === GROUP.PROTECTED
        ? icon("protected")
        : null;
  const props = {
    label,
    long: true,
    rows: mails.items,
    onrow: (m) => open(m),
    onmenu: mailMenu,
    cls: (m, i) => `mail${m.seen ? "" : " new"}${selected.has(m.id) ? " sel" : ""}${i === cursor ? " at" : ""}`,
    cols: [
      {
        at: "lead",
        w: "18px",
        text: all,
        cell: (m) =>
          tick(selected.has(m.id), tr("select"), (e) => {
            e.target.checked ? selected.add(m.id) : selected.delete(m.id);
            renderList();
          }),
      },
      { at: "lead", w: "34px", cell: (m) => avatar(m.name, m.addr) },
      {
        at: "main",
        w: "minmax(90px, 180px)",
        key: "from",
        text: tr("col-from"),
        up: true,
        cell: (m) => el("span", { class: "from cut" }, glow(m.name || shown(m)) || tr("no-sender")),
      },
      {
        at: "sub",
        key: "subject",
        text: tr("col-subject"),
        up: true,
        cell: (m) =>
          el(
            "button",
            {
              type: "button",
              class: "subj cut",
              onclick: (e) => {
                e.stopPropagation();
                open(m);
              },
            },
            glow(m.subject) || tr("no-subject"),
          ),
      },
      {
        w: "auto",
        cell: (m) =>
          el(
            "span",
            { class: "end" },
            m.hit && chip(tr("hit-" + m.hit), "grey"),
            m.flagged && icon("star", "starred"),
            mark(m),
            m.folder && m.group !== GROUP.SPAM && chip(m.folder.split(/[/.]/).pop(), "grey"),
            !account &&
              (m.group !== GROUP.OTHER || folder()?.role) &&
              state.accounts.length > 1 &&
              chip(accName(m.account), "grey"),
          ),
      },
      {
        at: "side",
        w: single ? "60px" : "112px",
        right: true,
        key: "date",
        text: tr("col-date"),
        cell: (m) => [
          el("span", { class: "when num" }, when(m.date)),
          !single &&
            el(
              "span",
              { class: "acts over" },
              !spam && [
                starBtn([m], true),
                m.group !== GROUP.SUSPICIOUS &&
                  m.group !== GROUP.OTHER &&
                  iconBtn("archive", tr("archive"), () => archive([m.id])),
                m.group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([m.id])),
              ],
            ),
        ],
      },
      single && {
        at: "acts",
        w: Math.max(TOOL, ...mails.items.slice(0, 50).map((m) => widthOf(tools(m)))) + "px",
        cell: (m) => el("div", { class: "acts" }, tools(m)),
      },
    ].filter(Boolean),
  };
  const by = sortOf("mail");
  if (parse().kind === "key" && by.key === "date" && !by.asc && !query) {
    props.above = cameNow;
    props.done = (m) => m.seen;
  }
  return live ? table(props) : dataTable("mail", props);
}
const toInbox = (ids) =>
  enqueue({ do: "toinbox", ids }, { mails: mailsOf(ids), done: (r) => tr("done-inbox", { n: r.restored }) });

// ---- head of a mail ----

const nameOf = (a) => (ownAddr(bare(a)) ? tr("me") : a.replace(/\s*<[^>]*>$/, "").replace(/^"|"$/g, "") || bare(a));
function ago(t) {
  const s = t - Date.now() / 1000;
  const f = new Intl.RelativeTimeFormat(locale(), { numeric: "auto", style: "short" });
  for (const [unit, n] of [
    ["year", 31557600],
    ["month", 2629800],
    ["day", 86400],
    ["hour", 3600],
  ])
    if (Math.abs(s) >= n) return f.format(Math.trunc(s / n), unit);
  return f.format(Math.trunc(s / 60), "minute");
}
// The sent folder lists the people that got the mail, so its name is not the writer.
const writer = (m) => (m.group === GROUP.OTHER && isMine(m) ? tr("me") : m.name);
function senderView(m, b) {
  const all = b ? [...b.to, ...b.cc] : [];
  const [before, after] = tr("to-names", { names: "|" }).split("|");
  const open = state.prefs.details === "1";
  const d = new Date(m.date * 1000);
  const more =
    b &&
    el(
      "button",
      {
        type: "button",
        class: "unfold",
        "aria-expanded": String(open),
        "aria-controls": "facts",
        title: tr("details"),
        onclick: () => {
          const on = $("#facts").hidden;
          $("#facts").hidden = !on;
          more.setAttribute("aria-expanded", String(on));
          pref("details", on ? "1" : ""); // no new render: the mail text keeps its place
        },
      },
      all.length > 3 ? `+${all.length - 3}` : all.length ? "" : tr("details"),
      icon("down"),
    );
  const line =
    more &&
    el(
      "div",
      { class: "tos" },
      all.length > 0 &&
        el(
          "span",
          { class: "cut" },
          before,
          all.slice(0, 3).map((x, i) => [i > 0 && ", ", address(x, m, nameOf(x))]),
          after,
        ),
      more,
    );
  const name = writer(m);
  return el(
    "div",
    { class: "sender" },
    avatar(name, m.addr),
    el(
      "div",
      {},
      address(
        m.addr,
        m,
        [el("b", { class: "cut" }, name || shown(m)), name && el("span", { class: "cut dim" }, shown(m))],
        "whom",
      ),
      line || el("div", { class: "dim" }, "\u00a0"),
    ),
    el(
      "div",
      { class: "date" },
      el(
        "div",
        {},
        d.toLocaleString(locale(), {
          weekday: "short",
          day: "numeric",
          month: "short",
          ...(d.getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
          hour: "2-digit",
          minute: "2-digit",
        }),
      ),
      el("div", { class: "dim" }, ago(m.date)),
    ),
  );
}
const placeOf = (m, box) => m.folder || box?.name || tr("place-inbox");
function factsView(m, row, box) {
  const n = row ? sum(row.counts) : 0;
  const files = m.body?.files.length;
  const all = [
    row &&
      GROUPS[m.group] &&
      el(
        "button",
        {
          type: "button",
          class: "chip c-grey",
          title: tr("show-group"),
          onclick: () => {
            location.hash = encodeURIComponent("key/" + m.key);
          },
        },
        icon(row.mine ? "send" : GROUPS[m.group]),
        placeName(row),
        n > 1 && el("span", { class: "num" }, num(n)),
      ),
    (m.folder || box) && m.group !== GROUP.SPAM && chip(placeOf(m, box), "grey"),
    state.accounts.length > 1 && chip(accName(m.account), "grey"),
    files > 0 && chip(tr("n-files", { n: files }), "grey"),
  ].filter(Boolean);
  return all.length > 0 && el("div", { class: "facts" }, all);
}
// Everything that the mail says about itself. A server wrote the checks, so its name is there.
function detailsView(m, b, row, box) {
  const o = b.origin;
  const lines = (l) => l.length > 0 && l.map((x) => el("div", {}, address(x, m)));
  const from = state.rows.filter((r) => r.sender === m.addr);
  const n = count(from, "counts");
  const fresh = count(from, "unread");
  const copy = (text, tip) =>
    iconBtn("copy", tr(tip), () =>
      navigator.clipboard.writeText(text).then(
        () => toast(tr("copied")),
        () => toast(text),
      ),
    );
  const list = [
    ["col-from", [address(m.addr, m, writer(m) ? `${writer(m)} <${m.addr}>` : m.addr), copy(m.addr, "ctx-copy")]],
    ["real-sender", m.real && [m.real, copy(m.real, "ctx-copy")]],
    ["to", lines(b.to)],
    ["cc", lines(b.cc)],
    ["bcc", lines(b.bcc)],
    ["reply-to", b.replyTo.some((x) => bare(x) !== m.addr.toLowerCase()) && lines(b.replyTo)],
    ["col-date", new Date(m.date * 1000).toLocaleString(locale(), { dateStyle: "full", timeStyle: "medium" })],
    ["place", `${accName(m.account)}, ${placeOf(m, box)}`],
    [
      "this-sender",
      n > 0 &&
        el(
          "button",
          {
            type: "button",
            class: "link",
            onclick: () => {
              q.value = m.addr;
              search("groups");
            },
          },
          tr("sender-mails", { n, fresh }),
        ),
    ],
    ["mail-size", b.size > 0 && size(b.size)],
    ["mail-list", o.list],
    ["sent-by", o.sentBy],
    ["signed-by", o.signedBy.join(", ")],
    [
      "checks",
      o.checks.length > 0 && [
        o.checks.map((c) => chip(`${c.name} ${c.result}`, /fail/.test(c.result) ? "red" : "grey")),
        el("span", { class: "dim" }, o.checkedBy),
      ],
    ],
    [
      "mail-id",
      o.messageId && [el("span", { class: "cut", title: o.messageId }, o.messageId), copy(o.messageId, "copy-id")],
    ],
  ];
  return el(
    "dl",
    { id: "facts", hidden: state.prefs.details !== "1", tabindex: 0, "aria-label": tr("details") },
    list
      .filter(([, v]) => v)
      .map(([k, v]) => [
        el("dt", {}, tr(k)),
        el("dd", { class: k === "to" || k === "cc" || k === "bcc" || k === "reply-to" ? "list" : "" }, v),
      ]),
  );
}

function renderRead() {
  const p = $("#read");
  const m = current;
  if (current) maker = null;
  if (compose && $("#draft").dataset.stamp !== "compose") {
    $("#draft").dataset.stamp = "compose";
    $("#draft").replaceChildren(...composeView());
    showSave();
  }
  if (!compose) $("#draft").replaceChildren();
  arrange();
  if (maker) {
    if (p.dataset.stamp !== "maker") {
      p.dataset.stamp = "maker";
      renderMaker();
    }
    return;
  }
  if (!m) return p.replaceChildren();
  const row = rowOf(m.key);
  const unsafe = unsafeMail(m);
  const b = m.body;
  const u = m.unsub ?? b?.unsub;
  const box = m.group === GROUP.OTHER && folder();
  const role = roleIn(box, m.account);
  const kind = m.error ? "error" : !b ? "wait" : b.html ? "html" : "text";
  const stamp = [m.id, kind, images, m.flagged, m.seen, m.group, state.rev, look().stars].join();
  if (p.dataset.stamp === stamp && p.firstChild) return; // keeps the scroll position
  p.dataset.stamp = stamp;
  // The same order everywhere: answer, state, sort, move. Delete is always last.
  const plain = m.group !== GROUP.SPAM && m.group !== GROUP.OTHER;
  const sent = ["sent", "drafts"].includes(role);
  const tools = el(
    "div",
    { class: "bar tools" },
    el(
      "div",
      { class: "acts-all" },
      parts(
        b &&
          !unsafe && [
            isMine(m) && iconBtn("copy", tr("send-similar"), similar),
            iconBtn("reply", tr("reply"), () => reply(false)),
            b.to.length + b.cc.length > 1 && iconBtn("replyall", tr("reply-all"), () => reply(true)),
            iconBtn("forward", tr("forward"), forward),
          ],
        [
          m.group !== GROUP.SPAM && [
            starBtn([m], true),
            iconBtn("unread", tr("mark-unread"), () => {
              const id = m.id;
              close();
              flag([id], true, false);
            }),
          ],
          b?.html &&
            !unsafe &&
            iconBtn(
              "images",
              tr("load-images"),
              () => {
                images = !images;
                renderRead();
              },
              images ? "lit" : "",
            ),
          b && !unsafe && iconBtn("print", tr("print"), printMail),
        ],
        [
          row &&
            GROUPS[m.group] &&
            m.group !== GROUP.SINGLE &&
            iconBtn(GROUPS[m.group], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + m.key);
            }),
          m.group === GROUP.PEOPLE &&
            !row?.mine &&
            iconBtn("bot", tr("not-person"), (e) => decide(row, "automated", e.target)),
          m.group === GROUP.SUSPICIOUS &&
            row &&
            iconBtn("ok", tr("sender-ok"), (e) => decide(row, "checked", e.target)),
          plain && sortBtns(m.addr, m.subject, m.group, row?.reasons, row?.pattern),
          m.group === GROUP.PATTERNS && row && rowActions(row, ["always", "later", "keep"]),
        ],
        [
          u && !b?.bad.length && unsubBtn(m.id, u, m.name || m.addr),
          (m.group === GROUP.SPAM || (m.group === GROUP.OTHER && !sent)) &&
            iconBtn("toinbox", tr(m.group === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox([m.id])),
          m.group === GROUP.SPAM && sweepBtn(m.addr, m.name, m.subject),
          plain && m.group !== GROUP.SUSPICIOUS && iconBtn("archive", tr("archive"), () => archive([m.id])),
          plain && m.group !== GROUP.PROTECTED && iconBtn("spam", tr("group-spam"), () => toSpam([m.id])),
          m.group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([m.id])),
        ],
      ),
    ),
    iconBtn("close", tr("close"), () => {
      close();
      renderList();
    }),
  );
  const good = m.group === GROUP.SPAM && row?.good;
  const head = el(
    "div",
    { class: "head" },
    el("h2", {}, m.subject || tr("no-subject")),
    senderView(m, b),
    factsView(m, row, box),
    b && detailsView(m, b, row, box),
    b?.away.length > 0 && note("reply", tr("answers-away", { list: b.away.join(", ") }), unsafe ? "warn" : ""),
    [GROUP.SUSPICIOUS, GROUP.PROTECTED, GROUP.SPAM].includes(m.group) &&
      row?.reasons.length > 0 &&
      note(
        good ? "ok" : m.group === GROUP.PROTECTED ? "protected" : "suspicious",
        why(row),
        good ? "good" : m.group === GROUP.PROTECTED ? "" : "warn",
      ),
    b?.bad.length > 0 && note("suspicious", tr("site-bad", listed(b.bad)), "warn"),
    b?.odd.length > 0 && note("suspicious", tr("site-odd", listed(b.odd))),
    m.warn && note("suspicious", srv(m.warn), "warn"),
    threadView(m),
    b?.files.length > 0 &&
      el(
        "div",
        { class: "files" },
        b.files.map((f, i) => {
          const inner = [
            icon("file"),
            el("span", { class: "cut" }, f.name),
            el("span", { class: "dim num" }, size(f.size)),
          ];
          return unsafe
            ? el("span", { class: "file dim" }, inner)
            : el("a", { class: "file", href: `api/mail/${m.id}/file/${i}`, download: f.name }, inner);
        }),
      ),
  );
  const body =
    kind === "error"
      ? empty("suspicious", tr("blank-read"), srv(m.error), [tr("try-again"), () => open(m)])
      : kind === "wait"
        ? skeleton(4)
        : kind === "html"
          ? el("iframe", {
              title: tr("mail-content"),
              sandbox: unsafe ? "" : "allow-popups allow-popups-to-escape-sandbox",
              src: `api/mail/${m.id}/html${images ? "?images" : ""}`,
            })
          : scroll(el("div", { class: "text" }, unsafe ? b.text : links(b.text, m)));
  p.replaceChildren(tools, head, body);
}
const size = (n) =>
  n < 1024 ? n + " B" : n < 1048576 ? Math.round(n / 1024) + " KB" : (n / 1048576).toFixed(1) + " MB";
const links = (t, m) =>
  t
    .split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]]|\b[\w.+-]{1,64}@[\w-]+(?:\.[\w-]+)+)/)
    .map((x, i) =>
      i % 2
        ? !/^https?:/.test(x)
          ? address(x, m)
          : el("a", { href: x, target: "_blank", rel: "noopener noreferrer" }, x)
        : x,
    );

const BUILTIN = {
  People: "people",
  Security: "key",
  HR: "hr",
  Bank: "bank",
  Health: "health",
  Government: "gov",
  School: "school",
  Suspicious: "suspicious",
};
let builtinEdit = "";
const unfolded = new Set(); // the term lists that show everything
function terms(label, items, key) {
  if (!items?.length) return null;
  const open = unfolded.has(key) || items.length < 20;
  const shown = open ? items : items.slice(0, 16);
  return el(
    "div",
    { class: "lab" },
    label,
    el(
      "div",
      { class: "terms" },
      shown.map((t) => el("span", { class: "term" }, t)),
      !open &&
        el(
          "button",
          {
            type: "button",
            class: "plus",
            onclick: () => {
              unfolded.add(key);
              renderList();
            },
          },
          tr("terms-more", { n: items.length - shown.length }),
        ),
    ),
  );
}
const CHECKS = { People: 2, Suspicious: 8 };
// ---- the order of the groups ----

let dragged = null; // the list, the id, and where it goes: before the id "at", or last
const unitsOf = (list) => [...document.querySelectorAll(`#list [data-unit="${list}"]`)];
function setOrder(list, id, at) {
  const now = list === "kinds" ? guarded() : groupOrder().slice(1);
  const next = now.filter((x) => String(x) !== id);
  next.splice(
    at === null ? next.length : next.findIndex((x) => String(x) === at),
    0,
    now.find((x) => String(x) === id),
  );
  if (next.join() === now.join()) return;
  let all = {};
  try {
    all = JSON.parse(state.prefs.order ?? "{}");
  } catch {
    /* starts new */
  }
  pref("order", JSON.stringify({ ...all, [list]: next }));
  render();
}
function grip(list, id, name) {
  id = String(id);
  const drop = () => unitsOf(list).forEach((u) => u.classList.remove("lifted", "drop-before", "drop-after"));
  const mark = () => {
    drop();
    if (dragged.at === undefined) return;
    const all = unitsOf(list);
    const rest = all.filter((u) => u.dataset.id !== id);
    const next = rest.find((u) => u.dataset.id === dragged.at);
    all.find((u) => u.dataset.id === id)?.classList.add("lifted");
    next ? next.classList.add("drop-before") : rest.at(-1)?.classList.add("drop-after");
  };
  const down = (e) => {
    if (e.button) return;
    e.preventDefault();
    e.currentTarget.focus();
    dragged = { list, id, at: undefined, mark };
    const stop = new AbortController();
    const on = (type, f) => window.addEventListener(type, f, { signal: stop.signal, capture: true });
    const end = (save) => {
      const d = dragged;
      dragged = null;
      stop.abort();
      drop();
      document.body.classList.remove("dragging");
      if (save && d.at !== undefined) {
        setOrder(list, id, d.at);
        focusGrip(list, id);
      }
    };
    on("pointermove", (m) => {
      const box = $("#list .scroll")?.getBoundingClientRect();
      if (!box) return end(false);
      document.body.classList.add("dragging");
      if (m.clientY < box.top + 40) $("#list .scroll").scrollTop -= 12;
      else if (m.clientY > box.bottom - 40) $("#list .scroll").scrollTop += 12;
      const next = unitsOf(list)
        .filter((u) => u.dataset.id !== id)
        .find((u) => {
          const r = u.getBoundingClientRect();
          return m.clientY < r.top + r.height / 2;
        });
      dragged.at = next ? next.dataset.id : null;
      mark();
    });
    on("pointerup", () => end(true));
    on("pointercancel", () => end(false));
    on("blur", (x) => x.target === window && end(false)); // a redraw also blurs the handle
    on("keydown", (k) => {
      if (k.key === "Escape") {
        k.preventDefault();
        k.stopPropagation();
        end(false);
      }
    });
  };
  const key = (e) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    e.stopPropagation();
    const ids = unitsOf(list).map((u) => u.dataset.id);
    const i = ids.indexOf(id);
    const up = e.key === "ArrowUp";
    if (up ? i > 0 : i < ids.length - 1) {
      setOrder(list, id, up ? ids[i - 1] : (ids[i + 2] ?? null));
      focusGrip(list, id);
    }
  };
  return el(
    "button",
    {
      type: "button",
      class: "grip",
      "aria-label": tr("order-move", { name }),
      title: tr("order-tip"),
      onpointerdown: down,
      onkeydown: key,
    },
    icon("grip"),
  );
}
const focusGrip = (list, id) =>
  unitsOf(list)
    .find((u) => u.dataset.id === id)
    ?.querySelector(".grip")
    ?.focus({ preventScroll: true });
const unit = (list, id, name, line, inner) => {
  line.prepend(grip(list, id, name));
  line.classList.add("moves");
  return el("div", { class: "unit", "data-unit": list, "data-id": String(id) }, line, inner);
};
// All groups in the order of the menu. The protected groups are inside "Protected".
function groupUnits() {
  const fixed = (g, about) =>
    el(
      "div",
      { class: "line" },
      icon(GROUPS[g]),
      el("div", { class: "cut" }, el("div", {}, groupName(g)), el("div", { class: "cut dim" }, tr(about))),
      el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock")),
    );
  const lines = {
    [GROUP.SUSPICIOUS]: () => builtin(ruleOf("Suspicious")),
    [GROUP.PROTECTED]: () => fixed(GROUP.PROTECTED, "about-Protected"),
    [GROUP.PATTERNS]: () => fixed(GROUP.PATTERNS, "about-Patterns"),
    [GROUP.MIXED]: () => fixed(GROUP.MIXED, "about-Mixed"),
    [GROUP.SINGLE]: () => fixed(GROUP.SINGLE, "about-Single"),
    [GROUP.PEOPLE]: () => builtin(ruleOf("People")),
    [GROUP.SPAM]: () => fixed(GROUP.SPAM, "about-Spam"),
  };
  return groupOrder().map((g) =>
    g === GROUP.PATTERNS
      ? el("div", { class: "pinned" }, lines[GROUP.PATTERNS]())
      : unit(
          "groups",
          g,
          groupName(g),
          lines[g](),
          g === GROUP.PROTECTED &&
            el(
              "div",
              { class: "inside" },
              guarded().map((k) => unit("kinds", k, kindName(k), builtin(ruleOf(k)))),
            ),
        ),
  );
}
function builtin(b) {
  const senders = b.name === "People" || b.name === "Suspicious";
  const own = senders ? `rule-${b.name.toLowerCase()}-` : "rule-";
  const name = kindName(b.name);
  const open = builtinEdit === b.name;
  const save = async (change, key) => {
    await run(
      "builtin",
      { Name: b.name, off: b.off, auto: b.auto, also: b.also, except: b.except, ...change },
      () => "",
    );
    if (key) document.querySelector(`[data-key="${key}"]`)?.focus();
  };
  const changes = [
    b.off && tr("rule-off"),
    b.also.length && tr("rule-added", { n: b.also.length }),
    b.except.length && tr("rule-excluded", { n: b.except.length }),
    b.auto && tr("rule-auto-on"),
  ]
    .filter(Boolean)
    .join(", ");
  const hint = tr(senders ? "rule-hint-sender" : "rule-hint-any");
  const t = b.terms;
  const k = (x) => b.name + ":" + x;
  const text = el(
    "button",
    {
      type: "button",
      class: "cut",
      "aria-expanded": String(open),
      onclick: () => {
        builtinEdit = open ? "" : b.name;
        renderList();
        document.querySelector(`[data-rule="${b.name}"] button.cut`)?.focus();
      },
    },
    el("div", {}, name, icon("down", open ? "fold up" : "fold"), changes && el("span", { class: "changed" }, changes)),
    el("div", { class: "cut dim" }, isOwn(b.name) ? b.also.join(", ") || tr("about-own") : tr("about-" + b.name)),
  );
  return el(
    "div",
    { class: "line rule" + (b.off ? " off" : "") + (open ? " open" : ""), "data-rule": b.name },
    icon(kindIcon(b.name)),
    text,
    el(
      "div",
      { class: "end" },
      guarded().includes(b.name) && iconBtn("edit", tr("group-edit"), () => editGroup(b.name)),
      isOwn(b.name) && iconBtn("remove", tr("group-remove"), () => removeGroup(b.name)),
      !b.default &&
        !isOwn(b.name) &&
        iconBtn("reset", tr("rule-reset"), () =>
          run("builtin/reset", { Name: b.name }, () => tr("rule-reset-done", { name })),
        ),
      b.name === "Suspicious"
        ? el("span", { class: "ib still", "data-tip": tr("always-on") }, icon("lock"))
        : toggle(!b.off, name, (on) => save({ off: !on })),
    ),
    open &&
      el(
        "div",
        { class: "edit" },
        guarded().includes(b.name) &&
          !isOwn(b.name) &&
          !b.off &&
          el(
            "div",
            { class: "auto" },
            el("div", {}, el("div", {}, tr("rule-auto")), el("div", { class: "dim" }, tr("rule-auto-about"))),
            toggle(!!b.auto, tr("rule-auto"), (on) => save({ auto: on })),
          ),
        CHECKS[b.name] &&
          el(
            "div",
            { class: "lab" },
            tr("terms-checks"),
            el(
              "ul",
              {},
              Array.from({ length: CHECKS[b.name] }, (_, i) =>
                el("li", {}, tr(`check-${b.name.toLowerCase()}-${i + 1}`)),
              ),
            ),
          ),
        terms(tr("terms-subject"), t.subject, k("s")),
        terms(tr(senders ? "terms-brands" : "terms-domains"), t.domains, k("d")),
        terms(tr(senders ? "terms-robots" : "terms-names"), t.names, k("n")),
        tokens(tr(own + "also"), k("also"), b.also, hint, (v) => save({ also: v }, k("also"))),
        tokens(tr(own + "except"), k("except"), b.except, hint, (v) => save({ except: v }, k("except"))),
      ),
  );
}

const daysOf = (action) => Number(action?.match(/^after:(\d+)$/)?.[1] ?? 0);
const KINDS = ["archive", "later", "spam", "delete", "group", "keep", "sender", "left", "folder"];
let ruleKind = "";
// All that the user decided, in one list: what it is, what it does, and how to remove it.
function myRules() {
  // These words belong to a built-in rule, so they open there.
  const words = (b) => () => {
    builtinEdit = b.name;
    location.hash = encodeURIComponent("rules/built");
  };
  const all = tr("all");
  const own = (id) => (id ? accName(id) : all);
  const gone = () => tr("removed");
  const off = (id) => waiting().some((q) => q.rule === id);
  const forget = (id, what) => ({ id, off: () => enqueue({ do: "forget", forget: what }, { rule: id, done: gone }) });
  const word = (b, e, Except) => forget(`w${b.name} ${Except} ${e}`, { Word: { Name: b.name, Word: e, Except } });
  return [
    ...state.rules.map((r) => {
      const days = daysOf(r.action);
      const group = r.action.startsWith("group:") && r.action.slice(6);
      const kind = days ? "later" : group ? "group" : r.action;
      return {
        kind,
        used: ["keep", "group"].includes(kind) ? null : (state.used["r" + r.id] ?? 0),
        account: r.account,
        icon: { spam: "spam", archive: "always", later: "clock", group: "tag", keep: "keep" }[kind],
        who: r.sender,
        text: r.pattern,
        pat: true,
        does: days
          ? tr("after-days", { n: days })
          : group
            ? kindName(group)
            : tr({ archive: "archive-always", spam: "spam-always" }[r.action] ?? "keep-always"),
        scope: own(r.account),
        edit: () =>
          newRule({
            edit: true,
            does: "rule",
            id: r.id,
            account: r.account,
            sender: r.sender,
            text: r.pattern,
            act: days ? "archive" : group ? "group" : r.action,
            days,
            group: group || "Bank",
          }),
        wide: r.account > 0 && state.accounts.length > 1 && (() => run("rule/all", { ID: r.id }, () => tr("saved"))),
        ...forget("r" + r.id, { rule: r.id }),
      };
    }),
    ...state.sweeps.map((w) => ({
      kind: "delete",
      used: state.used["s" + w.id] ?? 0,
      account: w.account,
      icon: "remove",
      who: w.field === "any" ? tr("sweep-any") : w.value,
      text: w.pattern === "**" ? tr("sweep-all") : w.pattern,
      pat: w.pattern !== "**",
      does: tr("sweep"),
      scope: own(w.account),
      edit: () =>
        newRule({
          edit: true,
          does: "delete",
          id: w.id,
          account: w.account,
          field: w.field,
          value: w.value,
          text: w.pattern,
        }),
      ...forget("s" + w.id, { sweep: w.id }),
    })),
    ...state.builtins.flatMap((b) => [
      ...b.also.map((e) => ({
        kind: "group",
        icon: "tag",
        who: e,
        text: tr("rule-word"),
        does: kindName(b.name),
        scope: all,
        edit: words(b),
        ...word(b, e, false),
      })),
      ...b.except.map((e) => ({
        kind: "group",
        icon: "tag",
        who: e,
        text: tr("rule-word"),
        does: tr("rule-not", { name: kindName(b.name) }),
        scope: all,
        edit: words(b),
        ...word(b, e, true),
      })),
    ]),
    ...state.marks
      .filter(
        (m, i, list) => list.findIndex((x) => x.kind === m.kind && x.sender === m.sender && x.mark === m.mark) === i,
      )
      .map((m) => ({
        kind: "sender",
        icon: m.mark === "checked" ? "ok" : "bot",
        who: m.sender,
        text: "",
        does: tr(m.mark === "checked" ? "sender-ok" : "not-person"),
        scope: tr(m.kind === "work" ? "work" : "private"),
        ...forget(`m${m.kind} ${m.sender} ${m.mark}`, { mark: m }),
      })),
    ...state.left.map((l) => ({
      kind: "left",
      icon: "leave",
      who: l.sender,
      text: when(l.at),
      does: tr("rule-left"),
      scope: tr(l.kind === "work" ? "work" : "private"),
      ...forget(`l${l.kind} ${l.sender}`, { Left: { Kind: l.kind, Sender: l.sender } }),
    })),
    ...state.accounts.flatMap((a) =>
      (a.rulesOff || "")
        .split("\n")
        .filter(Boolean)
        .map((name) => ({
          kind: "folder",
          account: a.id,
          icon: "folder",
          who: name,
          text: "",
          does: tr("rule-folder"),
          scope: a.name,
          off: async () => {
            try {
              const f = await api(`account/${a.id}/folders`);
              await run("account/folders", { ...f, rulesOff: f.rulesOff.filter((x) => x !== name) }, gone);
              scan(true);
            } catch (e) {
              toast(srv(e.message), { bad: true });
            }
          },
        })),
    ),
  ].filter((r) => !off(r.id) && (!account || !r.account || r.account === account));
}
function rules(arg) {
  const built = arg === "built";
  const rs = built ? [] : myRules();
  const n = Object.groupBy(rs, (r) => r.kind);
  if (!n[ruleKind]) ruleKind = "";
  const rows = ruleKind ? n[ruleKind] : rs;
  const line = (x) => [x[0], " ", el("span", { class: "dim num" }, num(x[1]))];
  const head = [
    bar(
      tr("rules"),
      el(
        "button",
        { type: "button", class: "btn", onclick: () => (built ? editGroup() : newRule()) },
        icon("plus"),
        tr(built ? "group-new" : "rule-new"),
      ),
    ),
    tabs(tr("rules"), [
      ["rules", tr("rules-own"), !built],
      ["rules/built", tr("rules-built"), built],
    ]),
  ];
  if (built)
    return [
      ...head,
      scroll([
        el(
          "div",
          { class: "cap with" },
          tr("rules-built-note"),
          groupRules().some((b) => !b.default && !isOwn(b.name)) &&
            el(
              "button",
              {
                type: "button",
                onclick: () =>
                  confirm(tr("rules-reset-ask")) && run("builtin/reset", { Name: "" }, () => tr("rules-reset-done")),
              },
              tr("rules-reset"),
            ),
        ),
        groupUnits(),
      ]),
    ];
  return [
    ...head,
    scroll(
      !rs.length
        ? empty("rules", tr("rules-none"), tr("blank-rules-about"))
        : [
            Object.keys(n).length > 1 &&
              el(
                "div",
                { class: "filters" },
                choice(
                  tr("col-action"),
                  ruleKind,
                  [
                    ["", line([tr("all"), rs.length])],
                    ...KINDS.filter((k) => n[k]).map((k) => [k, line([tr("rules-" + k), n[k].length])]),
                  ],
                  (v) => {
                    ruleKind = v;
                    renderList();
                    document.querySelector(`#list .filters [data-value="${v}"]`)?.focus();
                  },
                ),
              ),
            dataTable("rules", {
              label: tr("rules-own"),
              rows,
              cols: [
                { at: "lead", w: "18px", cell: (r) => icon(r.icon) },
                {
                  at: "main",
                  key: "sender",
                  text: tr("col-for"),
                  up: true,
                  by: (r) => r.who,
                  cell: (r) => el("div", { class: "cut" }, r.who),
                },
                {
                  at: "sub",
                  w: "minmax(0, 1.2fr)",
                  key: "pattern",
                  text: tr("col-rule"),
                  up: true,
                  by: (r) => r.text,
                  cell: (r) =>
                    el(
                      "div",
                      { class: "cut dim" + (r.pat ? " pat" : "") },
                      r.pat ? pattern(r.text, holesOf(r.who, r.text)) : r.text,
                    ),
                },
                {
                  at: "side",
                  w: "150px",
                  key: "action",
                  text: tr("col-action"),
                  up: true,
                  by: (r) => r.does,
                  cell: (r) =>
                    chip(
                      r.does,
                      {
                        spam: "red",
                        delete: "red",
                        group: "green",
                        keep: "green",
                        later: "amber",
                        archive: "blue",
                        move: "blue",
                      }[r.kind] ?? "grey",
                    ),
                },
                // Only rules that move mail have a last use.
                {
                  w: "84px",
                  right: true,
                  key: "used",
                  text: tr("col-used"),
                  by: (r) => r.used?.at ?? (r.used === 0 ? 0 : -1),
                  cell: (r) =>
                    r.used
                      ? el(
                          "span",
                          {
                            class: "when num",
                            title: tr("used-tip", {
                              n: r.used.count,
                              date: new Date(r.used.at * 1000).toLocaleString(locale(), {
                                dateStyle: "medium",
                                timeStyle: "short",
                              }),
                            }),
                          },
                          when(r.used.at),
                        )
                      : r.used === 0 && el("span", { class: "dim" }, tr("used-never")),
                },
                {
                  w: "110px",
                  key: "account",
                  text: tr("account"),
                  up: true,
                  by: (r) => r.scope,
                  cell: (r) => el("span", { class: "dim cut" }, r.scope),
                },
                {
                  at: "acts",
                  w: "108px",
                  cell: (r) =>
                    el(
                      "div",
                      { class: "acts" },
                      r.edit && iconBtn("edit", tr("edit"), r.edit),
                      r.wide && iconBtn("all", tr("rule-all"), r.wide),
                      iconBtn("remove", tr("remove"), r.off),
                    ),
                },
              ],
            }),
          ],
    ),
  ];
}

// ---- new rule ----

const DAYS = [7, 14, 30, 90, 180, 365];
// One form for new and edited rules. "rule" is a rule for a pattern, with the action in "act".
async function newRule(start = {}) {
  beside();
  current = null;
  maker = {
    rule: true,
    does: "rule",
    act: "archive",
    days: 0,
    account,
    sender: "",
    text: "**",
    field: "sender",
    value: "",
    group: "Bank",
    was: start,
    ...start,
  };
  $("#read").dataset.stamp = "";
  renderRead();
  renderList();
  countRule();
}
const same = (m) => m.edit && m.does === m.was.does; // another type gets a new entry, and the old one goes away
const wiped = (m) => ({
  ID: same(m) ? m.id : 0,
  Field: m.field,
  Sender: m.field === "domain" ? "x@" + m.value.replace(/^@/, "") : m.value,
  Name: m.value,
  Subject: "",
  Pattern: m.text,
  Typed: true,
  Account: m.account,
});
const changed = (m) => ({
  ID: same(m) ? m.id : 0,
  Sender: m.sender,
  Account: m.account,
  Pattern: m.text,
  Action:
    m.act === "archive" ? (m.days ? "after:" + m.days : "archive") : m.act === "group" ? "group:" + m.group : m.act,
});
let countAt = 0;
// An empty form is not a mistake yet, so it shows no error.
const filled = (m) => (m.does === "rule" ? m.sender.includes("@") : m.field === "any" || m.value.trim().length > 2);
async function countRule() {
  const m = maker;
  const id = ++countAt;
  let v = null;
  let bad = "";
  if (filled(m) && m.does !== "group")
    try {
      v = m.does === "rule" ? await api("rule/edit/preview", changed(m)) : await api("sweep/preview", wiped(m));
    } catch (e) {
      bad = srv(e.message);
    }
  if (maker !== m || id !== countAt) return;
  const seen = v?.pattern ?? v?.words?.join(" ");
  const says = { archive: "rule-now", spam: "rule-to-spam", delete: "rule-now-spam" }[
    m.does === "rule" ? m.act : m.does
  ];
  m.bad = !!bad;
  document.querySelector("#read .seen")?.replaceChildren(seen ? pattern(seen) : "");
  document.querySelector("#read .count")?.replaceChildren(bad || (v && says ? tr(says, { n: v.count }) : ""));
  document.querySelector("#read .opt .btn")?.toggleAttribute("disabled", m.bad || !filled(m) || working);
}
// The addresses of a domain that wrote, the one with the most mail first.
const sendersAt = (domain) => {
  const n = {};
  for (const r of state.rows) {
    const at = r.sender.split("@")[1] ?? "";
    if (r.group !== GROUP.SPAM && domain && (at === domain || at.endsWith("." + domain)))
      n[r.sender] = (n[r.sender] ?? 0) + sum(r.counts);
  }
  return Object.keys(n).sort((x, y) => n[y] - n[x]);
};
// The protected group that mail of this address or domain is in now.
const kindOf = (from) =>
  state.rows
    .find(
      (r) =>
        r.group === GROUP.PROTECTED &&
        from &&
        (r.sender === from || r.sender.endsWith("@" + from) || r.sender.endsWith("." + from)),
    )
    ?.reasons.find((x) => guarded().includes(x));
// Another action keeps the sender and the subject. The old values come back if the user returns to the first type.
function become(m, v) {
  const from = (m.does === "rule" ? m.sender : m.value).trim().replace(/^@/, "");
  const one = m.does === "rule" || m.field === "sender" ? from.includes("@") : false;
  const site = !one && m.field === "domain";
  // A group can take a whole domain or a word, but a pattern belongs to one sender.
  const does = v === "delete" ? v : v === "group" && (!m.edit || !one) ? "group" : "rule";
  const act = does === "rule" ? { act: v } : {};
  if (does === m.does)
    return {
      ...act,
      ...(v === "group" && { group: kindOf(from) ?? "HR" }),
      ...(v !== "archive" && !m.edit && { by: "sender" }),
    };
  if (m.edit && does === m.was.does) return { ...m.was, does, ...act };
  const known = site ? sendersAt(from) : [];
  const group = v === "group" && { group: kindOf(from) ?? "HR" };
  return {
    does,
    ...act,
    ...group,
    ...(does === "rule"
      ? { sender: one ? from : (known[0] ?? ""), known: known.length > 1 ? known : null }
      : {
          value: from || m.value,
          field:
            m.does === "rule" || !["sender", "domain", ...(does === "delete" ? ["name", "any"] : [])].includes(m.field)
              ? "sender"
              : m.field,
        }),
  };
}
function renderRule() {
  const m = maker;
  const set = (change, focus) => {
    Object.assign(m, change);
    renderRule();
    countRule();
    if (focus) document.querySelector(`#read [data-value="${focus}"]`)?.focus();
  };
  const shut = () => {
    maker = null;
    renderRead();
    renderList();
  };
  const field = (label, ...kids) => el("div", { class: "lab" }, label, ...kids);
  const done = (r) => {
    shut();
    return r.archived ? archived(r) : r.spam ? spammed(r) : r.deleted ? deleted(r) : tr("saved");
  };
  const save = async () => {
    if (m.edit && !same(m))
      return run(
        "rule/swap",
        {
          Old: { rule: "r", delete: "s" }[m.was.does] + m.id,
          ...{
            rule: { Rule: changed(m) },
            delete: { Sweep: wiped(m) },
            group: { Group: m.group, Word: m.value.trim() },
          }[m.does],
        },
        done,
      );
    if (m.does === "rule") return run("rule/edit", changed(m), done);
    if (m.does === "delete") return run("sweep/make", wiped(m), done);
    const b = state.builtins.find((x) => x.name === m.group);
    return run(
      "builtin",
      { Name: b.name, off: b.off, auto: b.auto, also: [...b.also, m.value.trim()], except: b.except },
      done,
    );
  };
  const btn = wait(el("button", { type: "button", class: "btn", onclick: save }, tr("save")));
  const text = (label, key, props, after = () => {}) => {
    const i = el("input", {
      class: "field",
      autocomplete: "off",
      spellcheck: "false",
      "aria-label": label,
      ...props,
      oninput: (e) => {
        m[key] = e.target.value;
        after();
        btn.disabled = !filled(m);
        countRule();
      },
    });
    i.value = m[key];
    return i;
  };
  const off = new Set(state.builtins.filter((b) => b.off).map((b) => b.name));
  const where = () =>
    state.accounts.length > 1 &&
    field(
      tr("account"),
      select({
        label: tr("account"),
        value: m.account,
        options: [
          { value: 0, text: tr("all") },
          ...state.accounts.map((a) => ({ value: a.id, text: a.name, mark: avatar(a.name, a.name) })),
        ],
        onchange: (v) => {
          m.account = v;
          countRule();
        },
      }),
    );
  const pick = (on, run, ...kids) =>
    el("button", { type: "button", class: "pick pat", "aria-pressed": String(on), onclick: run }, ...kids);
  // The patterns that the app found for this sender. One click takes one.
  const pats = el("div", { class: "pats" });
  const drawPats = () => {
    const s = m.sender.trim().toLowerCase();
    pats.replaceChildren(
      ...state.rows
        .filter((r) => r.group === GROUP.PATTERNS && r.sender === s && sum(r.counts))
        .slice(0, 8)
        .map((r) =>
          pick(
            m.text === r.pattern,
            () => set({ text: r.pattern }),
            el("span", { class: "cut" }, pattern(r.pattern, r.holes)),
            el("span", { class: "dim num" }, num(sum(r.counts))),
          ),
        ),
    );
  };
  drawPats();
  const who = () => {
    if (same(m)) return field(tr("col-for"), el("div", { class: "who" }, m.sender));
    const senders = [
      ...new Set(state.rows.filter((r) => r.group !== GROUP.SPAM && r.sender.includes("@")).map((r) => r.sender)),
    ].sort();
    return field(
      tr("col-sender"),
      text(tr("col-sender"), "sender", { list: "senders", placeholder: "news@shop.example" }, drawPats),
      el(
        "datalist",
        { id: "senders" },
        senders.map((s) => el("option", { value: s })),
      ),
      m.known && [
        el("div", {}, tr("rule-one-only")),
        el(
          "div",
          { class: "pats" },
          m.known
            .slice(0, 8)
            .map((s) => pick(m.sender === s, () => set({ sender: s }), el("span", { class: "cut" }, s))),
        ),
      ],
    );
  };
  // The saved form of a pattern as text, and below it how the app reads it.
  const words = () => {
    const i = text(tr("col-pattern"), "text", {}, drawPats);
    i.classList.add("mono");
    const put = (w) => {
      const at = i.selectionStart;
      const end = i.selectionEnd;
      i.value = (i.value.slice(0, at).trimEnd() + ` ${w} ` + i.value.slice(end).trimStart()).trim();
      m.text = i.value;
      i.focus();
      countRule();
    };
    return field(
      tr("col-pattern"),
      i,
      el("div", { class: "seen" }),
      el(
        "div",
        { class: "puts" },
        tr("pattern-put"),
        [
          ["?", "hole-word"],
          ["*", "hole-value"],
          ["**", "hole-text"],
        ].map(([w, t]) =>
          el(
            "button",
            { type: "button", class: "plus", onclick: () => put(w) },
            icon("plus"),
            tr(t),
            el("code", {}, w),
          ),
        ),
      ),
      m.does === "rule" && pats,
    );
  };
  const groups = (skip) =>
    field(
      tr("group"),
      select({
        label: tr("group"),
        value: m.group,
        options: targetsOf()
          .filter((t) => !skip.includes(t) && (t === m.group || !off.has(t)))
          .map((t) => ({ value: t, text: kindName(t) })),
        onchange: (v) => set({ group: v }),
      }),
    );
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(m.edit ? "rule-edit" : "rule-new")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), shut),
    ),
    el(
      "div",
      { class: "scroll maker" },
      field(
        tr("col-action"),
        choice(
          tr("col-action"),
          m.does === "rule" ? m.act : m.does,
          [
            ["archive", tr("archive")],
            ["spam", tr("spam-always")],
            ["delete", tr("sweep")],
            ["keep", tr("keep-always")],
            ["group", tr("change-group")],
          ],
          (v) => set(become(m, v), v),
        ),
      ),
      m.does === "rule" && [
        who(),
        words(),
        m.act === "archive" &&
          field(
            tr("rule-when"),
            select({
              label: tr("rule-when"),
              value: m.days,
              options: [
                { value: 0, text: tr("rule-at-once") },
                ...[...new Set([...DAYS, m.days])]
                  .filter(Boolean)
                  .sort((a, b) => a - b)
                  .map((n) => ({ value: n, text: tr("after-days", { n }) })),
              ],
              onchange: (v) => {
                m.days = Number(v);
                countRule();
              },
            }),
          ),
        m.act === "group" ? groups(["Patterns", "Suspicious"]) : where(),
        el("div", { class: "dim" }, tr(m.edit ? "rule-edit-note" : "rule-safe")),
      ],
      m.does === "delete" && [
        m.field !== "any" &&
          field(
            tr("col-sender"),
            choice(
              tr("col-sender"),
              m.field,
              [
                ["sender", tr("sweep-sender")],
                ["domain", tr("sweep-domain")],
                ["name", tr("sweep-name")],
              ],
              (v) => set({ field: v }, v),
            ),
            text(tr("col-sender"), "value", {
              placeholder: { sender: "win@prize.example", domain: "prize.example", name: "Prize Team" }[m.field],
            }),
          ),
        words(),
        where(),
        el("div", { class: "dim" }, tr("sweep-note")),
      ],
      m.does === "group" && [
        field(
          tr("col-for"),
          text(tr("col-for"), "value", {
            placeholder: tr(["People", "Suspicious"].includes(m.group) ? "rule-hint-sender" : "rule-hint-any"),
          }),
        ),
        groups(["Patterns"]),
      ],
      el("div", { class: "count num" }),
      el("div", { class: "opt" }, btn),
    ),
  );
  btn.disabled ||= !filled(m);
}

async function cleanLog() {
  let days = 30;
  let turn = 0;
  const picks = el("div");
  const about = el("b", { class: "num" });
  const go = () => document.querySelector("dialog.box .textbtn");
  const name = account && accName(account);
  const show = async () => {
    const mine = ++turn;
    go()?.setAttribute("disabled", "");
    picks.replaceChildren(
      choice(tr("log-clean"), days, [...[30, 7].map((n) => [n, tr("log-older", { n })]), [0, tr("log-all")]], (v) => {
        days = v;
        show().then(() => picks.querySelector("[aria-pressed=true]")?.focus());
      }),
    );
    try {
      const r = await api("log/count", { account, days });
      if (mine !== turn) return;
      about.textContent = tr("log-count", { entries: r.entries, n: r.mails });
      go()?.toggleAttribute("disabled", !r.entries);
    } catch (e) {
      about.textContent = srv(e.message);
    }
  };
  const asked = ask(
    tr("log-clean") + (name ? ": " + name : ""),
    [picks, about, el("div", {}, tr("log-clean-note"))],
    tr("log-clean-do"),
    () => true,
    true,
  );
  show();
  if (await asked) return run("log/clean", { account, days }, (r) => tr("log-cleaned", { n: r.entries }));
}
function log() {
  const bs = state.batches.filter((b) => !account || b.account === account);
  const part = (b) => {
    const at = b.title.indexOf(": ");
    return at < 0 ? [srv(b.title), ""] : [srv(b.title.slice(0, at)), b.title.slice(at + 2)];
  };
  // One mail moved by hand has its real subject here.
  const isPattern = (b) => part(b)[1] && (b.automatic || /(^| )(\*\*?|\?)( |$)/.test(part(b)[1]));
  const did = (b) => (b.to === 3 ? b.folder : tr(["did-archived", "did-deleted", "did-spam"][b.to]));
  return [
    bar(
      tr("undo-log"),
      bs.length > 0 && [
        el(
          "span",
          {
            class: "dim num",
            "aria-label": tr("log-size", { size: size(sum(state.logSize)) }),
            title: tr("log-size", { size: size(sum(state.logSize)) }),
          },
          size(sum(state.logSize)),
        ),
        wait(iconBtn("remove", tr("log-clean"), cleanLog)),
      ],
    ),
    scroll(
      !bs.length
        ? empty("log", tr("log-empty"), tr("blank-log-about"))
        : dataTable("log", {
            label: tr("undo-log"),
            rows: bs,
            cols: [
              {
                at: "lead",
                w: "18px",
                cell: (b) => icon(["", "remove", "spam", "move"][b.to] || (b.automatic ? "always" : "archive")),
              },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (b) => part(b)[0],
                cell: (b) => el("div", { class: "cut" }, part(b)[0]),
              },
              {
                at: "sub",
                w: "minmax(0, 1.3fr)",
                key: "what",
                text: tr("col-pattern"),
                up: true,
                by: (b) => part(b)[1],
                cell: (b) =>
                  el(
                    "div",
                    { class: "cut dim pat" },
                    isPattern(b) ? pattern(part(b)[1], holesOf(...part(b))) : part(b)[1],
                  ),
              },
              {
                w: "96px",
                key: "did",
                text: tr("col-action"),
                up: true,
                by: did,
                cell: (b) => el("span", { class: "cut", title: did(b) }, did(b)),
              },
              {
                w: "auto",
                key: "account",
                text: tr("account"),
                up: true,
                by: (b) => accName(b.account),
                cell: (b) => chip(accName(b.account), "grey"),
              },
              {
                w: "60px",
                right: true,
                key: "when",
                text: tr("col-when"),
                by: (b) => b.id,
                cell: (b) => el("span", { class: "when num" }, when(b.at)),
              },
              {
                at: "side",
                w: "60px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: (b) => b.moved - b.undone,
                cell: (b) => count1(b.moved - b.undone),
              },
              {
                at: "acts",
                w: "36px",
                cell: (b) =>
                  el(
                    "div",
                    { class: "acts" },
                    wait(iconBtn("undo", tr("undo"), () => undo([b.id]), "", { disabled: b.moved === b.undone })),
                  ),
              },
            ],
          }),
    ),
  ];
}

// ---- settings ----

const TABS = {
  accounts: () => accounts(),
  layout: () => layout(),
  language: () => language(),
  transfer: () => transfer(),
};
function settings(tab) {
  if (!(tab in TABS)) tab = "accounts";
  return [
    bar(
      tr("settings"),
      tab === "accounts" &&
        state.accounts.length > 0 &&
        el("button", { type: "button", class: "btn", onclick: () => openAccount(0) }, icon("plus"), tr("add-account")),
    ),
    tabs(
      tr("settings"),
      Object.keys(TABS).map((k) => [`settings/${k}`, tr("tab-" + k), k === tab]),
    ),
    scroll(TABS[tab]()),
  ];
}
// One setting: name on the left, control on the right.
const option = (name, control, about) =>
  el(
    "div",
    { class: "line option" },
    el("div", {}, el("div", {}, name), about && el("div", { class: "dim" }, about)),
    control,
  );
const section = (title, ...rows) =>
  el("section", { class: "sect" }, el("h3", {}, title), el("div", { class: "set" }, rows));
function layout() {
  const now = look();
  const set = (key) => (v) => {
    pref("look", JSON.stringify({ ...look(), [key]: v }));
    applyLook();
    render();
    document.querySelector(`#list [data-key="${key}"] [data-value="${v}"]`)?.focus();
  };
  const pick = (key, values, about) => {
    const c = choice(
      tr(key),
      now[key],
      values.map((v) => [v, tr(`${key}-${v}`)]),
      set(key),
    );
    c.dataset.key = key;
    return option(tr(key), c, about);
  };
  const pages = [
    [pageOf(GROUP.PATTERNS), groupName(GROUP.PATTERNS)],
    [pageOf(GROUP.PEOPLE), groupName(GROUP.PEOPLE)],
    ["inbox", tr("whole-inbox")],
    ["unread", tr("unread")],
  ];
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("look"),
      pick("theme", ["dark", "light", "system"]),
      pick("density", ["normal", "compact"]),
      pick("size", ["normal", "large"]),
    ),
    section(
      tr("menu-lines"),
      ...MENU().map(([line, mark, text]) => {
        const row = option(
          el("span", { class: "with" }, icon(mark), text),
          toggle(
            !off(line),
            text,
            (on) => {
              set("off")(on ? look().off.filter((x) => x !== line) : [...look().off, line]);
              document.querySelector(`#list [data-line="${line}"]`)?.focus();
            },
            { "data-line": line },
          ),
          line === "folders" ? tr("tree-about") : null,
        );
        if (line === "starred") {
          row.classList.add("many");
          row.append(...stars());
        }
        return row;
      }),
    ),
    section(
      tr("reading"),
      pick("reader", ["beside", "full"]),
      option(
        tr("quick"),
        toggle(
          now.quick,
          tr("quick"),
          (on) => {
            set("quick")(on);
            document.querySelector('#list [data-word="quick"]')?.focus();
          },
          { "data-word": "quick" },
        ),
        tr("quick-about"),
      ),
      option(
        tr("ask-spam"),
        toggle(
          now.ask,
          tr("ask-spam"),
          (on) => {
            set("ask")(on);
            document.querySelector('#list [data-word="ask"]')?.focus();
          },
          { "data-word": "ask" },
        ),
        tr("ask-spam-about"),
      ),
      option(
        tr("start"),
        select({
          label: tr("start"),
          value: now.start,
          options: pages.map(([value, text]) => ({ value, text })),
          onchange: set("start"),
        }),
      ),
    ),
    state.window &&
      section(
        tr("window"),
        state.window.canStart &&
          option(
            tr("window-start"),
            toggle(state.window.start, tr("window-start"), startSwitch, { "data-word": "window-start" }),
            tr("window-start-about"),
          ),
        option(
          tr("window-keep"),
          toggle(
            state.prefs.keep === "1",
            tr("window-keep"),
            (on) => {
              pref("keep", on ? "1" : "");
              render();
              document.querySelector('#list [data-word="window-keep"]')?.focus();
            },
            { "data-word": "window-keep" },
          ),
          tr("window-keep-about"),
        ),
      ),
    state.window?.update &&
      section(
        tr("updates"),
        option(
          tr("update-auto"),
          toggle(state.prefs.update === "1", tr("update-auto"), updateSwitch, {
            "data-word": "update",
            disabled: state.window.update.byHand,
          }),
          [
            el("div", {}, tr(state.window.update.byHand ? "update-by-hand" : "update-about")),
            el("div", {}, tr("update-now", { version: state.window.update.now })),
          ],
        ),
      ),
    section(
      tr("safety"),
      option(tr("sites"), toggle(state.sites.on, tr("sites"), sitesSwitch, { "data-word": "sites" }), sitesAbout()),
    ),
    section(
      tr("keyboard"),
      option(
        tr("shortcuts"),
        el("button", { type: "button", class: "btn quiet", onclick: showKeys }, el("kbd", {}, "?"), " ", tr("show")),
      ),
    ),
  );
}
async function startSwitch(on) {
  try {
    await api("window/start", { On: on });
    state.window.start = on;
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
  renderList();
  document.querySelector('#list [data-word="window-start"]')?.focus();
}
// The switch also starts the download of a version that waits.
async function updateSwitch(on) {
  state.prefs.update = on ? "1" : "";
  renderList();
  document.querySelector('#list [data-word="update"]')?.focus();
  try {
    await api("pref", { Name: "update", Value: state.prefs.update });
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  if (on && state.window.update.step === "new") getNew();
}
// The list of dangerous websites comes to this computer. Links are never sent anywhere.
async function sitesSwitch(on) {
  state.sites = { ...state.sites, on, wait: on };
  renderList();
  try {
    state.sites = await api("sites", { On: on });
  } catch (e) {
    state.sites = { ...state.sites, on: !on, wait: false };
    toast(srv(e.message), { bad: true });
  }
  if (parse().kind === "settings") {
    renderList();
    document.querySelector('#list [data-word="sites"]')?.focus();
  }
}
function sitesAbout() {
  const s = state.sites;
  return [
    el("div", {}, tr("sites-about")),
    s.on &&
      (s.wait
        ? el("div", {}, tr("sites-wait"))
        : s.lists.map((l) =>
            el(
              "div",
              {},
              l.name,
              ": ",
              l.count > 0 && tr("sites-now", { n: l.count, when: when(l.at) }),
              l.error && " " + tr("sites-old"),
            ),
          )),
  ];
}
const listed = (hits) => ({
  list: hits.map((h) => h.host).join(", "),
  by: [...new Set(hits.map((h) => h.list))].join(", "),
});
// The two switches for stars are in the row of "Starred".
function stars() {
  const keep = ruleOf("Starred");
  const sub = (key, on, change) =>
    el(
      "div",
      { class: "sub" },
      el("div", {}, el("div", {}, tr(`stars-${key}`)), el("div", { class: "dim" }, tr(`stars-${key}-about`))),
      toggle(
        on,
        tr(`stars-${key}`),
        async (v) => {
          await change(v);
          document.querySelector(`#list [data-word="stars-${key}"]`)?.focus();
        },
        { "data-word": `stars-${key}` },
      ),
    );
  return [
    sub("new", look().stars, (on) => {
      pref("look", JSON.stringify({ ...look(), stars: on }));
      render();
    }),
    sub("keep", !keep.off, (on) => run("builtin", { Name: "Starred", off: !on, also: [], except: [] }, () => "")),
  ];
}
function language() {
  const set = async (v) => {
    pref("lang", v);
    await applyLang();
    render();
    document.querySelector(`#list [data-value="${v}"]`)?.focus();
  };
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("language"),
      option(
        tr("language"),
        choice(tr("language"), state.prefs.lang ?? "", [["", tr("language-auto")], ...Object.entries(LANGS)], set),
        tr("language-about"),
      ),
    ),
  );
}

// ---- export and import ----

function transfer() {
  const pick = el("input", {
    type: "file",
    accept: ".sheaf",
    hidden: true,
    onchange: async (e) => {
      const f = e.target.files[0];
      e.target.value = "";
      if (f) importFile(f.size > 3e6 ? "" : await f.text());
    },
  });
  if (state.window)
    api("window/given", {}).then(
      (text) => text && importFile(text),
      () => {},
    );
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("tab-transfer"),
      option(
        tr("export"),
        el("button", { type: "button", class: "btn", onclick: exportFile }, tr("export-do")),
        tr("export-about"),
      ),
      option(
        tr("import"),
        el("button", { type: "button", class: "btn", onclick: () => pick.click() }, tr("import-do")),
        tr("import-about"),
      ),
    ),
    pick,
  );
}
function exportFile() {
  if (!state.window) return el("a", { href: "api/export", download: "" }).click();
  api("window/export", {}).then(
    (name) => toast(tr("saved-file", { name })),
    (e) => toast(srv(e.message), { bad: true }),
  );
}
// Shows what the file changes, before it changes anything.
async function importFile(File) {
  const parts = { Settings: true, Groups: true, Rules: true };
  const found = el("ul", {});
  const safe = el("div", { class: "alarm", hidden: true });
  let round = 0;
  let some = false;
  const show = async () => {
    const mine = ++round;
    const v = await api("import", { File, ...parts });
    if (mine !== round) return;
    some = v.settings + v.groups.length + v.changed + v.rules + v.other > 0;
    found.replaceChildren(
      ...[
        v.settings && tr("import-settings", { n: v.settings }),
        v.groups.length && tr("import-groups", { list: v.groups.join(", ") }),
        v.changed && tr("import-changed", { n: v.changed }),
        v.rules && tr("import-rules", { n: v.rules }),
        v.other && tr("import-other", { n: v.other }),
        v.spam && tr("import-spam", { n: v.spam }),
        v.skipped && tr("import-skipped", { n: v.skipped }),
        !some && tr("import-same"),
      ]
        .filter(Boolean)
        .map((t) => el("li", {}, t)),
    );
    safe.hidden = !v.safe.length;
    safe.replaceChildren(icon("suspicious"), el("div", {}, tr("import-safe", { list: v.safe.join(", ") })));
  };
  try {
    await show();
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  const line = (key, text) =>
    el(
      "label",
      { class: "sure" },
      el("input", {
        type: "checkbox",
        class: "tick",
        checked: true,
        "data-part": key,
        onchange: (e) => {
          parts[key] = e.target.checked;
          show().catch((x) => toast(srv(x.message), { bad: true }));
        },
      }),
      el("span", {}, text),
    );
  if (
    !(await ask(
      tr("import"),
      [
        line("Settings", tr("import-part-settings")),
        line("Groups", tr("import-part-groups")),
        line("Rules", tr("import-part-rules")),
        found,
        safe,
        el("div", { class: "dim" }, tr("import-next")),
      ],
      tr("import-go"),
      () => some || undefined,
    ))
  )
    return;
  try {
    await api("import", { File, ...parts, Do: true });
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  sorts = null;
  await loadState();
  await applyLang();
  applyLook();
  render();
  toast(tr("import-done"));
}

// ---- accounts ----

// The form stays the same element, so a redraw keeps the typed text.
let addForm = null;
const newAccount = () =>
  state.demo ? el("div", { class: "sheet" }, note("plus", tr("add-demo"))) : (addForm ??= accountForm());
// A part of the option above: it needs the folders first, so it is dim until "Set up" ran one time.
const fileOption = () => {
  const ready = Object.keys(state.prefs).some((k) => k.startsWith("shelf:"));
  const line = option(
    tr("same-file"),
    toggle(
      ready && state.prefs.file === "1",
      tr("same-file"),
      (v) => {
        pref("file", v ? "1" : "");
        renderList();
      },
      { disabled: !ready },
    ),
    tr(ready ? "same-file-about" : "same-file-first"),
  );
  line.classList.add("part");
  line.classList.toggle("shut", !ready);
  return line;
};
const accounts = () =>
  state.accounts.length
    ? [
        ...state.accounts.map(accountRow),
        el(
          "div",
          { class: "sheet" },
          section(
            tr("folders"),
            option(
              tr("same"),
              el("button", { type: "button", class: "btn", onclick: () => shelveAll() }, tr("same-start")),
              tr("same-about"),
            ),
            fileOption(),
          ),
        ),
      ]
    : [el("div", { class: "cap" }, tr("add-account")), newAccount()];
function accountForm() {
  const field = (label, name, props = {}) =>
    el("label", {}, label, el("input", { class: "field", name, required: true, autocomplete: "off", ...props }));
  const pick = (label, name, opts, onchange) =>
    el(
      "div",
      { class: "lab" },
      label,
      select({ label, name, value: opts[0][0], onchange, options: opts.map(([value, text]) => ({ value, text })) }),
    );
  const server = (title, host, sec, port, tls, start, user) =>
    el(
      "fieldset",
      { class: "wide" },
      el("legend", {}, title),
      host,
      pick(
        tr("security"),
        sec,
        [
          ["tls", "TLS"],
          ["starttls", "STARTTLS"],
        ],
        (v) => {
          form[port].value = v === "tls" ? tls : start;
        },
      ),
      field(tr("port"), port, { value: tls, type: "number", min: 1, max: 65535 }),
      user,
    );
  // The result is visible in the form. Nothing logs in before "Add".
  const hint = el("div", { class: "wide dim" }, help());
  let asked = "";
  const discover = async () => {
    const address = form.fromAddr.value.trim();
    if (!address.includes("@") || address === asked) return;
    asked = address;
    for (const k of ["host", "smtpHost"]) form[k].value = "";
    form.username.value = address;
    if (closed(address)) return hint.replaceChildren(closed(address));
    hint.replaceChildren(tr("looking"));
    try {
      const c = await api("discover?" + new URLSearchParams({ address }));
      if (asked !== address) return;
      for (const k of ["username", "host", "port", "smtpHost", "smtpPort"]) form[k].value = c[k];
      form.security.pick(c.security);
      form.smtpSecurity.pick(c.smtpSecurity);
      servers.open = c.source === "guess";
      hint.replaceChildren(
        ...(/(outlook|office365|hotmail)\./.test(c.host)
          ? [tr("no-microsoft")]
          : [tr("from-" + c.source) + " ", ...help(c.host, c.noPassword)]),
      );
    } catch (e) {
      if (asked === address) {
        hint.replaceChildren(srv(e.message) + ".");
        servers.open = true;
      }
    }
  };
  const servers = el(
    "details",
    { class: "fold" },
    el("summary", {}, icon("go", "turn"), tr("servers"), el("span", { class: "dim" }, tr("servers-auto"))),
  );
  const form = el(
    "form",
    {
      class: "sheet",
      onsubmit: async (e) => {
        e.preventDefault();
        const d = Object.fromEntries(new FormData(form));
        const b = form.querySelector(".btn");
        b.disabled = true;
        b.textContent = tr("checking");
        try {
          const r = await api("account/add", { ...d, port: Number(d.port), smtpPort: Number(d.smtpPort) });
          addForm = null;
          await refresh();
          location.hash = encodeURIComponent(home());
          toast(tr("account-added"));
          await scan("again");
          if (r.note) toast(srv(r.note), { bad: true });
        } catch (x) {
          toast(srv(x.message), { bad: true });
          b.disabled = false;
          if (/^login failed/i.test(x.message))
            hint.replaceChildren(note("suspicious", el("span", {}, help(d.host)), "warn"));
          b.textContent = tr("add-account");
        }
      },
    },
    el(
      "div",
      { class: "two" },
      field(tr("address"), "fromAddr", { type: "email", placeholder: "you@example.com", onchange: discover }),
      field(tr("password"), "password", { type: "password" }),
    ),
    hint,
    el(
      "div",
      { class: "two" },
      field(tr("name"), "name", { placeholder: tr("private") }),
      pick(tr("type"), "kind", [
        ["private", tr("private")],
        ["work", tr("work")],
      ]),
    ),
    servers,
    el("button", { class: "btn" }, tr("add-account")),
  );
  servers.append(
    server(
      tr("incoming"),
      field(tr("server"), "host", { placeholder: "imap.example.com" }),
      "security",
      "port",
      993,
      143,
      field(tr("user"), "username", { placeholder: "you@example.com" }),
    ),
    server(
      tr("outgoing"),
      field(tr("server"), "smtpHost", { placeholder: "smtp.example.com" }),
      "smtpSecurity",
      "smtpPort",
      465,
      587,
    ),
  );
  // A field that needs an answer must be in sight.
  form.addEventListener(
    "invalid",
    (e) => {
      if (servers.contains(e.target)) servers.open = true;
    },
    true,
  );
  return form;
}
// The state of the connection: a colored dot and words.
const health = (a) =>
  el(
    "span",
    { class: "health " + (a.lastError ? "bad" : a.lastScan ? "good" : "") },
    el("i"),
    el(
      "span",
      { class: "cut" },
      a.lastError ? srv(a.lastError) : a.lastScan ? tr("checked", { at: when(a.lastScan) }) : tr("not-checked"),
    ),
  );
const mailCount = (id, what = "counts") =>
  state.rows.reduce((n, r) => n + (r.group === GROUP.SPAM ? 0 : (r[what][id] ?? 0)), 0);
const accountRow = (a) =>
  el(
    "button",
    {
      type: "button",
      class: "line account",
      "aria-current": maker?.box === a.id ? "true" : null,
      onclick: () => openAccount(a.id),
    },
    avatar(a.name, a.name),
    el(
      "div",
      { class: "cut" },
      el("div", { class: "cut" }, a.name),
      el("div", { class: "cut dim" }, a.username),
      health(a),
    ),
    el("div", { class: "end" }, el("span", { class: "dim num" }, num(mailCount(a.id))), icon("go")),
  );

// One account in the right panel. 0 is a new account.
async function openAccount(id, quiet) {
  if (compose && quiet) return;
  beside();
  current = null;
  const m = (maker = { box: id, folders: null, bad: "" });
  $("#read").dataset.stamp = "";
  renderRead();
  renderList();
  if (!id) return $("#read [name=fromAddr]")?.focus();
  // The folder list comes from the mail server, so it can take a moment.
  try {
    m.folders = await api(`account/${id}/folders`);
  } catch (e) {
    m.bad = srv(e.message);
  }
  if (maker === m) renderFolders(m);
}
function renderAccount() {
  const m = maker;
  const a = state.accounts.find((x) => x.id === m.box);
  const shut = () => {
    maker = null;
    renderRead();
    renderList();
  };
  const head = el(
    "div",
    { class: "bar" },
    el("h1", { class: "cut" }, tr(m.box ? "account" : "add-account")),
    el("span", { class: "grow" }),
    iconBtn("close", tr("close"), shut),
  );
  if (!m.box) return $("#read").replaceChildren(head, scroll(newAccount()));
  if (!a) return shut();
  const top = $("#read .scroll")?.scrollTop ?? 0;
  const save = async (path, body) => {
    let ok = false;
    await run(path, body, () => {
      ok = true;
      return tr("saved");
    });
    if (maker === m && (ok || path === "account/name")) renderAccount();
  };
  const name = el("input", {
    class: "field",
    value: a.name,
    maxlength: 30,
    "aria-label": tr("name"),
    autocomplete: "off",
    onkeydown: (e) => {
      if (e.key === "Enter") e.target.blur();
    },
    onchange: (e) => {
      const v = e.target.value.trim();
      v && v !== a.name ? save("account/name", { ID: a.id, Name: v }) : (e.target.value = a.name);
    },
  });
  const fact = (k, v) => [el("dt", {}, tr(k)), el("dd", {}, v)];
  const safe = (x) => ({ tls: "TLS", starttls: "STARTTLS" })[x] ?? x;
  const remove = async () => {
    const last = state.accounts.length === 1;
    if (
      await ask(
        tr("account-remove"),
        [el("div", {}, tr(last ? "account-remove-last-ask" : "account-remove-ask", { name: a.name }))],
        tr("account-remove"),
        () => true,
        true,
      )
    ) {
      shut();
      run("account/remove", { ID: a.id }, () => tr("removed"));
    }
  };
  $("#read").replaceChildren(
    head,
    el(
      "div",
      { class: "scroll" },
      el(
        "div",
        { class: "sheet" },
        el(
          "div",
          { class: "face" },
          avatar(a.name, a.name),
          el(
            "div",
            { class: "cut" },
            el("h2", { class: "cut" }, a.name),
            el("div", { class: "cut dim" }, a.username),
            !a.lastError && health(a),
          ),
          el(
            "div",
            { class: "count2" },
            el("b", { class: "num" }, num(mailCount(a.id))),
            el("span", { class: "dim" }, tr("account-unread", { n: mailCount(a.id, "unread") })),
          ),
        ),
        a.lastError && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, srv(a.lastError))),
        section(
          tr("general"),
          option(tr("name"), name, tr("name-about")),
          option(tr("type"), el("span", { class: "dim" }, tr(a.kind === "work" ? "work" : "private"))),
        ),
        section(tr("sending"), sendForm(a, save)),
        section(tr("signature"), signForm(a)),
        section(tr("folders"), el("div", { id: "boxes" })),
        section(
          tr("incoming"),
          el(
            "dl",
            { class: "facts2" },
            fact("server", a.host),
            fact("port", String(a.port)),
            fact("security", safe(a.security)),
            fact("user", a.username),
          ),
        ),
        section(
          tr("account-remove"),
          option(
            tr("account-remove-title"),
            el("button", { type: "button", class: "textbtn", onclick: remove }, tr("remove")),
            tr("account-remove-about"),
          ),
        ),
      ),
    ),
  );
  renderFolders(m);
  $("#read .scroll").scrollTop = top;
}
// What each folder is for. The page asks by task, not by folder.
function renderFolders(m) {
  const box = $("#boxes");
  const f = m.folders;
  if (!box) return;
  if (!f)
    return box.replaceChildren(
      m.bad ? el("div", { class: "line option" }, el("span", { class: "dim" }, m.bad)) : skeleton(2),
    );
  const a = state.accounts.find((x) => x.id === m.box);
  const mine = f.all.filter(
    (n) => a.folders.find((x) => x.name === n)?.local && !f.spam.includes(n) && n !== f.archive,
  );
  const sets = mine.filter((n) => !stuck(a, n));
  const on = sets.filter((n) => !f.rulesOff.includes(n));
  // The page shows the change at once, and takes it back if the save fails.
  const save = async (change) => {
    let ok = false;
    m.folders = { ...f, ...change };
    renderFolders(m);
    await run("account/folders", m.folders, () => {
      ok = true;
      return tr("saved");
    });
    if (ok) return scan(true);
    m.folders = f;
    if (maker === m) renderFolders(m);
  };
  const role = (n) => a.folders.find((x) => x.name === n)?.role;
  const free = f.all.filter(
    (n) => n === f.archive || (n.toUpperCase() !== "INBOX" && !["sent", "drafts", "trash"].includes(role(n))),
  );
  const was = box.querySelector("details")?.open;
  const spam = el(
    "div",
    { class: "tokens" },
    f.spam.map((n) =>
      el(
        "span",
        { class: "token" },
        n,
        el(
          "button",
          {
            type: "button",
            "aria-label": tr("remove-item", { item: n }),
            onclick: () => save({ spam: f.spam.filter((x) => x !== n) }),
          },
          icon("close"),
        ),
      ),
    ),
    el(
      "button",
      {
        type: "button",
        class: "plus",
        "aria-haspopup": "menu",
        onclick: (e) =>
          menu(
            e.currentTarget,
            free
              .filter((n) => !f.spam.includes(n) && n !== f.archive)
              .map((n) => [n, "", () => save({ spam: [...f.spam, n] })]),
          ),
      },
      icon("plus"),
      tr("add"),
    ),
  );
  box.replaceChildren(
    option(
      tr("folder-archive"),
      select({
        label: tr("folder-archive"),
        value: f.archive,
        options: [
          { value: "", text: tr("folder-auto") },
          ...free.filter((n) => !f.spam.includes(n)).map((n) => ({ value: n, text: n })),
        ],
        onchange: (v) => save({ archive: v }),
      }),
      tr("folder-archive-about"),
    ),
    option(tr("folder-spam"), spam, tr("folder-spam-about")),
    ...(mine.length > sets.length
      ? [
          el(
            "div",
            { class: "line option dim" },
            tr("folder-stuck", { list: mine.filter((n) => stuck(a, n)).join(", ") }),
          ),
        ]
      : []),
    ...(sets.length
      ? [
          el(
            "details",
            { class: "fold", open: was || null },
            el(
              "summary",
              {},
              icon("go", "turn"),
              tr("folder-rules"),
              el("span", { class: "dim num" }, tr("folder-rules-on", { n: on.length, total: sets.length })),
            ),
            sets.map((n) =>
              el(
                "div",
                { class: "line option slim" },
                el("span", { class: "cut" }, n),
                toggle(on.includes(n), n, (v) =>
                  save({ rulesOff: v ? f.rulesOff.filter((x) => x !== n) : [...f.rulesOff, n] }),
                ),
              ),
            ),
          ),
        ]
      : []),
  );
}
function sendForm(a, save) {
  const field = (label, name, value, props = {}) =>
    el("label", {}, label, el("input", { class: "field", name, value, autocomplete: "off", ...props }));
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const changed = () => {
    btn.disabled = false;
  };
  const sec = select({
    label: tr("security"),
    name: "smtpSecurity",
    value: a.smtpSecurity,
    onchange: (v) => {
      f.smtpPort.value = v === "tls" ? 465 : 587;
      changed();
    },
    options: [
      { value: "tls", text: "TLS" },
      { value: "starttls", text: "STARTTLS" },
    ],
  });
  const more = el(
    "details",
    { class: "fold" },
    el("summary", {}, icon("go", "turn"), tr("outgoing"), el("span", { class: "dim cut" }, a.smtpHost)),
    el(
      "div",
      { class: "three" },
      field(tr("server"), "smtpHost", a.smtpHost, { required: true }),
      el("div", { class: "lab" }, tr("security"), sec),
      field(tr("port"), "smtpPort", a.smtpPort, { type: "number", min: 1, max: 65535, required: true }),
    ),
  );
  const f = el(
    "form",
    {
      class: "sending",
      oninput: changed,
      onsubmit: (e) => {
        e.preventDefault();
        const d = Object.fromEntries(new FormData(f));
        save("account/sending", { id: a.id, ...d, smtpPort: Number(d.smtpPort) });
      },
    },
    el(
      "div",
      { class: "two" },
      field(tr("your-name"), "fromName", a.fromName),
      field(tr("your-address"), "fromAddr", a.fromAddr, { required: true }),
    ),
    more,
    btn,
  );
  f.addEventListener(
    "invalid",
    (e) => {
      if (more.contains(e.target)) more.open = true;
    },
    true,
  );
  return f;
}

function signForm(a) {
  const key = "sign:" + a.id;
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const text = el("textarea", {
    class: "field",
    rows: 4,
    maxlength: 1000,
    "aria-label": tr("signature"),
    placeholder: a.fromName || "",
    oninput: () => {
      btn.disabled = text.value.trim() === (state.prefs[key] ?? "");
    },
  });
  text.value = state.prefs[key] ?? "";
  return el(
    "form",
    {
      class: "sending",
      onsubmit: async (e) => {
        e.preventDefault();
        const v = text.value.trim();
        try {
          await api("pref", { Name: key, Value: v });
          state.prefs[key] = v;
          btn.disabled = true;
          toast(tr("saved"));
        } catch (x) {
          toast(srv(x.message), { bad: true });
        }
      },
    },
    el("div", { class: "dim" }, tr("signature-about")),
    text,
    btn,
  );
}

// ---- input ----

addEventListener("hashchange", (e) => {
  const old = new URL(e.oldURL).hash.slice(1);
  const from = old || encodeURIComponent(home());
  const was = decodeURIComponent(old).startsWith("key/");
  const to = parse();
  if (to.kind === "key" && !was) {
    cameFrom = from;
    leftAt = { from, key: to.arg, at: $("#list .table")?.place?.() ?? 0 };
  }
  backAt = was && leftAt?.from === (location.hash.slice(1) || encodeURIComponent(home())) ? leftAt : null;
  if (state) go();
}); // the first load shows the right page itself
// The search box is a combo box. It offers groups and single mails, and Enter shows the full list.
const q = $("#q");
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
const inSpam = () => {
  const { kind, arg } = parse();
  return kind === "g" && arg === "7";
};
function search(mode) {
  const { kind } = parse();
  query = q.value.trim();
  seek = mode ?? "";
  seekSorts = {};
  remember(query);
  hideFound();
  selected.clear();
  // "All" means all: a folder, a label or a settings page is not the place for it.
  if (query && (mode ? !["g", "inbox"].includes(kind) : ["rules", "log", "settings"].includes(kind)))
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
    return JSON.parse(state.prefs.recent || "[]");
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
  if (!state?.accounts.length) return hideFound();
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
          ...(account && { account }),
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
  const rows = state.rows.filter((r) => p.keys?.[r.key] && sum(r.counts)).sort((a, b) => p.keys[a.key] - p.keys[b.key]);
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
    q.value = query = seek = "";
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
        open(m);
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
              q.value = query = seek = "";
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
    if (query) search();
    return offer();
  }
  typing = setTimeout(offer, 120);
});
q.addEventListener("focus", () => {
  if (!q.value.trim() || q.value.trim() !== query) offer();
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
addEventListener("keydown", (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && compose) {
    e.preventDefault();
    return send();
  }
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "s" && compose) {
    e.preventDefault();
    return document.querySelector("dialog.box") ? null : saveDraft();
  }
  if (document.querySelector("dialog.box")) return;
  if ((e.ctrlKey || e.metaKey) && e.key === "p" && !compose?.alone && current?.body && !unsafeMail(current)) {
    e.preventDefault();
    return printMail();
  }
  if (e.key === "Escape") {
    if (!hintBox.hidden) return hintDone();
    if (compose && e.target.closest?.("#draft form")) return e.target.blur();
    if (maker && !compose?.alone) {
      maker = null;
      renderRead();
      return renderList();
    }
    if (compose && current && !compose.alone) {
      close();
      return renderList();
    }
    if (compose)
      return leaveCompose().then((ok) => {
        if (ok) {
          renderList();
          renderRead();
        }
      });
    if (e.target.id === "q") {
      e.target.value = "";
      query = seek = "";
      e.target.blur();
      go();
    } else if (current) {
      close();
      renderList();
    } else if (selected.size || chosen.size) {
      selected.clear();
      chosen.clear();
      renderList();
    } else if (query) {
      q.value = "";
      search();
    }
    return;
  }
  if ($("#keys")) return;
  if (e.ctrlKey || e.metaKey || e.altKey || e.target.matches("input:not(.tick), textarea")) return;
  const groups = seeking() === "groups"; // no mails on the page, so no key acts on one
  const at = groups && !current ? undefined : mails.items[cursor];
  const ids = selected.size ? [...selected] : at ? [at.id] : [];
  const spam = at?.group === GROUP.SPAM;
  const move = (d) => {
    const i = Math.max(0, Math.min(mails.items.length - 1, cursor + d));
    if (!mails.items.length || groups) return;
    cursor = i;
    current ? open(mails.items[i]) : renderList();
    $("#list .table")?.show?.(cursor);
  };
  const keys = {
    "/": () => $("#q").focus(),
    j: () => move(1),
    k: () => move(-1),
    ".": () => scan(),
    c: () => write(),
    r: () => reply(false),
    a: () => reply(true),
    f: () => forward(),
    p: () => printMail(),
    o: () => at && open(at),
    x: () => {
      if (at) {
        selected.has(at.id) ? selected.delete(at.id) : selected.add(at.id);
        renderList();
      }
    },
    e: () => ids.length && !spam && at?.group !== GROUP.OTHER && archive(ids),
    "#": () => ids.length && !spam && at?.group !== GROUP.OTHER && trash(ids),
    "!": () => ids.length && !spam && at?.group !== GROUP.OTHER && toSpam(ids),
    s: () => {
      const ms = mails.items.filter((m) => ids.includes(m.id));
      const on = at && !spam && ms.length ? nextStar(ms) : null;
      if (on !== null) flag(ids, false, on);
    },
    u: () => at && !spam && flag(ids, true, !at.seen),
  };
  if (e.key === "?") {
    e.preventDefault();
    return showKeys();
  }
  if (keys[e.key]) {
    e.preventDefault();
    keys[e.key]();
  }
});
// All shortcuts on one sheet. "?" opens it.
const KEYS = [
  ["/", "search"],
  ["j", "key-next"],
  ["k", "key-prev"],
  ["o", "key-open"],
  ["Esc", "close"],
  ["x", "select"],
  ["s", "star"],
  ["u", "key-read"],
  ["e", "archive"],
  ["!", "group-spam"],
  ["#", "delete"],
  ["c", "write"],
  ["r", "reply"],
  ["a", "reply-all"],
  ["f", "forward"],
  ["p", "print"],
  ["Ctrl + S", "leave-save"],
  [".", "scan"],
  ["?", "shortcuts"],
];
function showKeys() {
  if ($("#keys")) return;
  const d = el(
    "dialog",
    {
      id: "keys",
      "aria-label": tr("shortcuts"),
      onclose: () => d.remove(),
      onclick: (e) => {
        if (e.target === d) d.close();
      },
    },
    el(
      "div",
      { class: "bar" },
      el("h1", {}, tr("shortcuts")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => d.close()),
    ),
    el(
      "div",
      { class: "keys" },
      KEYS.map(([k, t]) => el("div", {}, el("kbd", {}, k), el("span", {}, tr(t)))),
    ),
  );
  document.body.append(d);
  d.showModal();
}

$("#find").prepend(icon("search"));
const wipe = iconBtn(
  "close",
  "",
  () => {
    q.value = "";
    search();
    q.focus();
  },
  "wipe",
);
wipe.addEventListener("pointerdown", (e) => e.preventDefault());
$("#find").append(wipe, el("kbd", { class: "slash", "aria-hidden": "true" }, "/"));
$("#list").replaceChildren(skeleton());
try {
  await refresh();
  await catchUp();
  scan(true);
} catch (e) {
  toast(srv(e.message), { bad: true });
}
setInterval(
  () => {
    if (!busy && !queuing()) scan(true);
  },
  5 * 60 * 1000,
);
// The server answers when new mail comes. The short wait collects mails that come together.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
for (let n = -1; ;) {
  try {
    const now = await api("news?since=" + n);
    if (n >= 0 && now !== n) {
      await sleep(1500);
      scan("again");
    }
    n = now;
  } catch {
    await sleep(30000);
  }
}
