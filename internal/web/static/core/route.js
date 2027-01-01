import { tidy } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { choice, el, lit, note, wordsOf } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { iconSpin } from "./frames.js";
import { GROUPED, PLACES, ownAddr } from "./groups.js";
import { unsafeMail } from "./links.js";
import { home } from "./look.js";
import { $, app, page, selected, sum } from "./state.js";

export const parse = () => {
  const h = decodeURIComponent(location.hash.slice(1)) || home();
  if (h === "accounts") return { h: "settings/accounts", kind: "settings", arg: "accounts" };
  const [kind, ...rest] = h.split("/");
  // "g/2/HR" is one kind of the Protected group.
  return kind === "g" ? { h, kind, arg: rest[0], sub: rest[1] ?? "" } : { h, kind, arg: rest.join("/") };
};
export function filter() {
  const { kind, arg } = parse();
  const f = new URLSearchParams();
  const all = app.query && kind === "g" && arg !== "7"; // a search looks in all groups
  if (app.account) f.set("account", app.account);
  if (app.query) f.set("q", app.query);
  if (kind === "unread" || kind === "starred") f.set(kind, "");
  if (kind === "key") f.set(kind, arg);
  if (kind === "g" && !all) f.set("group", arg);
  return f;
}
export const folder = () => {
  const { kind, arg } = parse();
  if (PLACES.includes(kind)) return { account: app.account, name: "", role: kind, local: false };
  if (kind !== "f") return null;
  const i = arg.indexOf("/");
  const id = Number(arg.slice(0, i));
  const name = arg.slice(i + 1);
  return {
    account: id,
    name,
    local: Boolean(app.state?.accounts.find((a) => a.id === id)?.folders.find((f) => f.name === name)?.local),
  };
};
export const roleIn = (box, id = box?.account) =>
  box && (box.role ?? app.state.accounts.find((a) => a.id === id)?.folders.find((f) => f.name === box.name)?.role);
// A search finds groups and mails. It starts with what the page had before.
export const seeking = () => {
  const { kind } = parse();
  return !app.query || !showsMails() || folder() || kind === "key"
    ? ""
    : app.seek || (kind === "g" ? "groups" : "mails");
};
export const hits = () =>
  app.state.rows
    .filter((r) => app.mails.keys?.[r.key] && sum(r.counts))
    .sort((a, b) => app.mails.keys[a.key] - app.mails.keys[b.key]);
export const glow = (text) => (app.query ? lit(text, [...wordsOf(app.query), ...(app.mails.lit ?? [])]) : text);
export const looking = () =>
  app.query && app.inside.wait && app.inside.at === insideAt()
    ? el("span", { class: "looking dim cut", role: "status" }, iconSpin(), tr("search-inside"))
    : "";
export const nearNote = () =>
  app.query && app.mails.near ? [note("search", tr("search-near", { q: app.query }), "slim")] : [];
export const seekTabs = () =>
  choice(
    tr("search"),
    seeking(),
    [
      ["groups", [tr("groups"), " ", el("span", { class: "dim num" }, num(hits().length))]],
      ["mails", [tr("mails"), " ", el("span", { class: "dim num" }, num(app.mails.total))]],
    ],
    (v) => {
      app.seek = v;
      app.cursor = -1;
      selected.clear();
      page.renderList();
      $("#list .scroll").scrollTop = 0;
      document.querySelector(`#list [data-value="${v}"]`)?.focus();
    },
  );
export const showsMails = () => {
  const { kind, arg } = parse();
  return (
    !["rules", "log", "settings", "unsub"].includes(kind) &&
    !(kind === "g" && GROUPED.includes(Number(arg)) && !app.query)
  );
};
// The same view as the list, for an action on all of it.
export const viewOf = (box) => {
  const f = filter();
  return {
    Account: box?.account ?? app.account,
    Folder: box?.name ?? "",
    Group: Number(f.get("group") ?? 0),
    Key: f.get("key") ?? "",
    Query: app.query,
    Starred: f.has("starred"),
  };
};
export const insideAt = () => JSON.stringify([app.query, app.account, parse().h]);
export const inDrafts = () => roleIn(folder()) === "drafts";
// A mail of the user can start a new one, with the same people and text, but without the files.
export const isMine = (m) =>
  !unsafeMail(m) && (ownAddr(m.addr) || (m.group === GROUP.OTHER && roleIn(folder(), m.account) === "sent"));
// The text for the editor, with its formatting. "lost": the mail has pictures or tables that do not come along.
export async function sourceOf(m) {
  if (!m.body.html) return { text: tidy(m.body.text) };
  const { text, lost } = await api(`mail/${m.id}/source`);
  return { text: tidy(text), lost };
}
export const goTo = (h) => () => {
  location.hash = encodeURIComponent(h);
};
export const hasPlace = (role) =>
  app.state.accounts.some((a) => (!app.account || a.id === app.account) && a.folders.some((f) => f.role === role));
// The real address, if Apple hides it.
export const shown = (x) => (x.real ? tr("via-hidden", { addr: x.real }) : (x.addr ?? x.sender));
// The search box is a combo box. It offers groups and single mails, and Enter shows the full list.
export const q = $("#q");
export const inSpam = () => {
  const { kind, arg } = parse();
  return kind === "g" && arg === "7";
};
