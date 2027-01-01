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
  const address = decodeURIComponent(location.hash.slice(1)) || home();
  if (address === "accounts") return { h: "settings/accounts", kind: "settings", arg: "accounts" };
  const [kind, ...rest] = address.split("/");
  // "g/2/HR" is one kind of the Protected group.
  return kind === "g"
    ? { h: address, kind, arg: rest[0], sub: rest[1] ?? "" }
    : { h: address, kind, arg: rest.join("/") };
};
export function filter() {
  const { kind, arg } = parse();
  const query = new URLSearchParams();
  const all = app.query && kind === "g" && arg !== "7"; // a search looks in all groups
  if (app.account) query.set("account", app.account);
  if (app.query) query.set("q", app.query);
  if (kind === "unread" || kind === "starred") query.set(kind, "");
  if (kind === "key") query.set(kind, arg);
  if (kind === "g" && !all) query.set("group", arg);
  return query;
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
    local: Boolean(
      app.state?.accounts.find((account) => account.id === id)?.folders.find((entry) => entry.name === name)?.local,
    ),
  };
};
export const roleIn = (box, id = box?.account) =>
  box &&
  (box.role ??
    app.state.accounts.find((account) => account.id === id)?.folders.find((entry) => entry.name === box.name)?.role);
// A search finds groups and mails. It starts with what the page had before.
export const seeking = () => {
  const { kind } = parse();
  return !app.query || !showsMails() || folder() || kind === "key"
    ? ""
    : app.seek || (kind === "g" ? "groups" : "mails");
};
export const hits = () =>
  app.state.rows
    .filter((row) => row.key in (app.mails.keys ?? {}) && sum(row.counts))
    .sort((first, second) => app.mails.keys[first.key] - app.mails.keys[second.key]);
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
    (value) => {
      app.seek = value;
      app.cursor = -1;
      selected.clear();
      page.renderList();
      $("#list .scroll").scrollTop = 0;
      document.querySelector(`#list [data-value="${value}"]`)?.focus();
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
  const query = filter();
  return {
    Account: box?.account ?? app.account,
    Folder: box?.name ?? "",
    Group: Number(query.get("group") ?? 0),
    Key: query.get("key") ?? "",
    Query: app.query,
    Starred: query.has("starred"),
  };
};
export const insideAt = () => JSON.stringify([app.query, app.account, parse().h]);
export const inDrafts = () => roleIn(folder()) === "drafts";
// A mail of the user can start a new one, with the same people and text, but without the files.
export const isMine = (mail) =>
  !unsafeMail(mail) &&
  (ownAddr(mail.addr) || (mail.group === GROUP.OTHER && roleIn(folder(), mail.account) === "sent"));
// The text for the editor, with its formatting. "lost": the mail has pictures or tables that do not come along.
export async function sourceOf(mail) {
  if (!mail.body.html) return { text: tidy(mail.body.text) };
  const { text, lost } = await api(`mail/${mail.id}/source`);
  return { text: tidy(text), lost };
}
export const goTo = (address) => () => {
  location.hash = encodeURIComponent(address);
};
export const hasPlace = (role) =>
  app.state.accounts.some(
    (account) => (!app.account || account.id === app.account) && account.folders.some((entry) => entry.role === role),
  );
// The real address, if Apple hides it.
export const shown = (sender) =>
  sender.real ? tr("via-hidden", { addr: sender.real }) : (sender.addr ?? sender.sender);
// The search box is a combo box. It offers groups and single mails, and Enter shows the full list.
export const searchBox = $("#q");
export const inSpam = () => {
  const { kind, arg } = parse();
  return kind === "g" && arg === "7";
};
