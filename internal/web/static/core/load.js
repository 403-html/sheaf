import { sleep } from "../base/format.js";
import { srv } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { REMOTE, api } from "./api.js";
import { wide } from "./look.js";
import { marked } from "./marks.js";
import { applyLook } from "./panes.js";
import { drop, gone } from "./queue.js";
import { filter, folder, insideAt, parse, showsMails } from "./route.js";
import { orderOfList } from "./sorting.js";
import { $, PAGE, app, chosen, page, selected } from "./state.js";

const AFTER_ALL = 1e6; // a place behind all mails that were there before
const SHORTEST_QUERY = 3; // letters
const SKELETON_WAIT = 120; // milliseconds
const START_PAUSE = 2000; // milliseconds

export async function loadMails(more) {
  // A full load already brings the newest list.
  if (more && app.loading) return;
  if (!more) app.loading++;
  try {
    await fetchMails(more);
  } finally {
    if (!more) app.loading--;
  }
}
function pour(more) {
  if (
    app.inside.at !== insideAt() ||
    app.mails.poured ||
    !app.inside.items?.length ||
    app.mails.items.length < app.mails.total
  )
    return;
  const have = new Set(app.mails.items.map((mail) => mail.id));
  const extra = app.inside.items.filter((mail) => !have.has(mail.id) && !gone(mail));
  const isFirst = app.mails.near && !more; // exact text is better than a similar subject
  app.mails = {
    ...app.mails,
    poured: true,
    total: app.mails.total + extra.length,
    items: isFirst ? [...extra, ...app.mails.items] : [...app.mails.items, ...extra],
    keys: { ...app.mails.keys },
  };
  extra.forEach((mail, i) => {
    app.mails.keys[mail.key] ??= (isFirst ? -extra.length : AFTER_ALL) + i;
  });
}
async function look4text(query) {
  const key = insideAt();
  if (app.inside.at === key || app.query.length < SHORTEST_QUERY || parse().arg === String(GROUP.SPAM)) return;
  app.inside.stop?.abort();
  const stop = new AbortController();
  const mine = (app.inside = { at: key, stop, wait: true });
  try {
    const found = await api("inside?" + query, undefined, stop.signal);
    mine.items = found.items;
    if (found.errors) toast(found.errors.map(srv).join("\n"), { bad: true });
  } catch (error) {
    if (!stop.signal.aborted) toast(srv(error.message), { bad: true });
  }
  mine.wait = false;
  if (app.inside !== mine || insideAt() !== key || !showsMails()) return;
  marked(mine.items ?? []);
  pour();
  page.renderList();
}
async function fetchMails(more) {
  if (parse().kind === "unsub") app.leaves = await api("unsubs");
  if (!showsMails()) {
    app.mails = { items: [], total: 0 };
    return;
  }
  const id = ++app.request;
  const box = folder();
  if (!box || box.local) return fetchLocal(id, box, more);
  // Other folders come straight from the server.
  if (!more && app.mails.items.length > REMOTE) return;
  return (box.role ? fetchRole : fetchFolder)(id, box, more);
}
// One folder of all accounts, such as Sent.
async function fetchRole(id, box, more) {
  const from = {};
  if (more) for (const mail of app.mails.items) from[mail.account] = (from[mail.account] ?? 0) + 1;
  const answer = await api("place", { Role: box.role, Query: app.query, Account: app.account, From: from });
  if (id !== app.request) return;
  if (answer.errors) toast(answer.errors.map(srv).join("\n"), { bad: true });
  app.mails = drop(more ? joined(app.mails.items, answer) : answer);
}
async function fetchFolder(id, box, more) {
  const params = new URLSearchParams({
    account: box.account,
    name: box.name,
    q: app.query,
    offset: more ? app.mails.items.length : 0,
  });
  const listing = await api("folder?" + params);
  if (id === app.request) app.mails = drop(more ? joined(app.mails.items, listing) : listing);
}
async function fetchLocal(id, box, more) {
  const query = filter();
  if (box) {
    query.set("account", box.account);
    query.set("folder", box.name);
  }
  const skipped = app.mails.skip ?? 0; // mails in the queue are still on the server
  const have = app.mails.items.length + skipped;
  query.set("offset", more ? have : 0);
  const order = orderOfList("mail");
  query.set("sort", order.key);
  if (app.query) query.set("near", "");
  if (order.asc) query.set("asc", "");
  query.set("limit", more ? PAGE : Math.max(PAGE, have));
  const found = await api("mails?" + query);
  if (id !== app.request) return;
  app.mails = drop(more ? longer(found, skipped) : found);
  pour(more);
  if (app.query && !more) look4text(query);
}
// New mail moves the pages, so a mail can come twice. A page without anything new is the end of the list.
export function joined(shown, found) {
  const have = new Set(shown.map((mail) => mail.id));
  const extra = found.items.filter((mail) => !have.has(mail.id));
  return { total: extra.length ? found.total : shown.length, items: [...shown, ...extra] };
}
function longer(found, skipped) {
  const list = joined(app.mails.items, { ...found, total: found.total - skipped });
  return { ...list, keys: found.keys, near: found.near, lit: found.lit, skip: skipped };
}
// The first scan of an account can take minutes. "Empty" would be wrong then.
export const firstScan = () =>
  app.scanning &&
  app.state.accounts.some(
    (account) => !account.lastScan && !account.lastError && (!app.account || account.id === app.account),
  );
export async function refresh() {
  const first = !app.state;
  await page.loadState();
  if (first) {
    applyLook();
    await page.applyLang();
  }
  if (!app.state.accounts.some((account) => account.id === app.account)) app.account = 0;
  await loadMails();
  const here = new Set(app.mails.items.map((mail) => mail.id));
  for (const id of selected) if (!here.has(id)) selected.delete(id);
  page.render();
}
// Without the first load there is no page, so this tries until the app answers.
export async function start(pause = START_PAUSE) {
  for (let failed = false; ; failed = true)
    try {
      await page.refresh();
      if (failed) toast(""); // the error is over
      return;
    } catch (error) {
      page.renderTop(); // the message shows in the top bar
      toast(srv(error.message), { bad: true });
      await sleep(pause);
    }
}
// The page shows an account at once if there is space for it.
function showsAccount() {
  const target = parse();
  const isList = target.kind === "settings" && !["layout", "language"].includes(target.arg);
  return isList && wide() && app.state.accounts.length > 0 && !app.compose;
}
export async function showPage() {
  selected.clear();
  chosen.clear();
  app.cursor = -1;
  app.maker = null;
  if (app.compose && !wide()) app.compose.small = true;
  if (!app.compose?.alone) page.close();
  app.mails = { items: [], total: 0, wait: showsMails() };
  if (showsAccount()) page.openAccount(app.account || app.state.accounts[0].id, true);
  // Local data is fast. A skeleton for a few milliseconds would only flicker.
  const box = folder();
  const slow = setTimeout(page.render, box && !box.local ? 0 : SKELETON_WAIT);
  try {
    await loadMails();
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
  clearTimeout(slow);
  page.render();
  $("#list .scroll")?.scrollTo(0, 0);
  if (app.backAt) toPlace(app.backAt);
}
function toPlace({ key, at: position }) {
  const grid = $("#list .table");
  const i = grid?.find?.((row) => row.key === key) ?? -1;
  grid?.goto?.(position);
  if (i >= 0) grid.show(i);
}
