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
  const have = new Set(app.mails.items.map((m) => m.id));
  const extra = app.inside.items.filter((m) => !have.has(m.id) && !gone(m));
  app.mails = {
    ...app.mails,
    poured: true,
    total: app.mails.total + extra.length,
    items: app.mails.near && !more ? [...extra, ...app.mails.items] : [...app.mails.items, ...extra],
    keys: { ...app.mails.keys },
  };
  for (const m of extra) app.mails.keys[m.key] ??= (app.mails.near ? 0 : 1e6) + app.mails.items.indexOf(m);
}
async function look4text(f) {
  const at = insideAt();
  if (app.inside.at === at || app.query.length < 3 || parse().arg === String(GROUP.SPAM)) return;
  app.inside.stop?.abort();
  const stop = new AbortController();
  const mine = (app.inside = { at, stop, wait: true });
  try {
    const p = await api("inside?" + f, undefined, stop.signal);
    mine.items = p.items;
    if (p.errors) toast(p.errors.map(srv).join("\n"), { bad: true });
  } catch (e) {
    if (!stop.signal.aborted) toast(srv(e.message), { bad: true });
  }
  mine.wait = false;
  if (app.inside !== mine || insideAt() !== at || !showsMails()) return;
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
  const f = filter();
  const box = folder();
  if (box?.local) {
    f.set("account", box.account);
    f.set("folder", box.name);
  }
  if (box && !box.local) {
    // Other folders come straight from the server.
    if (!more && app.mails.items.length > REMOTE) return;
    if (box.role) {
      const from = {};
      if (more) for (const m of app.mails.items) from[m.account] = (from[m.account] ?? 0) + 1;
      const p = await api("place", { Role: box.role, Query: app.query, Account: app.account, From: from });
      if (id !== app.request) return;
      if (p.errors) toast(p.errors.map(srv).join("\n"), { bad: true });
      app.mails = drop(
        more
          ? { total: p.items.length ? p.total : app.mails.items.length, items: [...app.mails.items, ...p.items] }
          : p,
      );
      return;
    }
    const q = new URLSearchParams({
      account: box.account,
      name: box.name,
      q: app.query,
      offset: more ? app.mails.items.length : 0,
    });
    const p = await api("folder?" + q);
    if (id === app.request) app.mails = drop(more ? { total: p.total, items: [...app.mails.items, ...p.items] } : p);
    return;
  }
  const skipped = app.mails.skip ?? 0; // mails in the queue are still on the server
  f.set("offset", more ? app.mails.items.length + skipped : 0);
  const by = orderOfList("mail");
  f.set("sort", by.key);
  if (app.query) f.set("near", "");
  if (by.asc) f.set("asc", "");
  f.set("limit", more ? PAGE : Math.max(PAGE, app.mails.items.length + skipped));
  const p = await api("mails?" + f);
  if (id !== app.request) return;
  // New mail moves the pages, so a mail can come twice.
  const have = new Set(app.mails.items.map((m) => m.id));
  const extra = p.items.filter((m) => !have.has(m.id));
  app.mails = drop(
    !more
      ? p
      : {
          keys: p.keys,
          near: p.near,
          lit: p.lit,
          total: extra.length ? p.total - skipped : app.mails.items.length,
          items: [...app.mails.items, ...extra],
          skip: skipped,
        },
  );
  pour(more);
  if (app.query && !more) look4text(f);
}
// The first scan of an account can take minutes. "Empty" would be wrong then.
export const firstScan = () =>
  app.scanning && app.state.accounts.some((a) => !a.lastScan && !a.lastError && (!app.account || a.id === app.account));
export async function refresh() {
  const first = !app.state;
  await page.loadState();
  if (first) {
    applyLook();
    await page.applyLang();
  }
  if (!app.state.accounts.some((a) => a.id === app.account)) app.account = 0;
  await loadMails();
  const here = new Set(app.mails.items.map((m) => m.id));
  for (const id of selected) if (!here.has(id)) selected.delete(id);
  page.render();
}
export async function go() {
  selected.clear();
  chosen.clear();
  app.cursor = -1;
  app.maker = null;
  if (app.compose && !wide()) app.compose.small = true;
  if (!app.compose?.alone) page.close();
  app.mails = { items: [], total: 0, wait: showsMails() };
  // The page shows an account at once if there is space for it.
  const at = parse();
  if (
    at.kind === "settings" &&
    !["layout", "language"].includes(at.arg) &&
    wide() &&
    app.state.accounts.length &&
    !app.compose
  )
    page.openAccount(app.account || app.state.accounts[0].id, true);
  // Local data is fast. A skeleton for a few milliseconds would only flicker.
  const f = folder();
  const slow = setTimeout(page.render, f && !f.local ? 0 : 120);
  try {
    await loadMails();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
  clearTimeout(slow);
  page.render();
  $("#list .scroll")?.scrollTo(0, 0);
  if (app.backAt) toPlace(app.backAt);
}
function toPlace({ key, at }) {
  const t = $("#list .table");
  const i = t?.find?.((r) => r.key === key) ?? -1;
  t?.goto?.(at);
  if (i >= 0) t.show(i);
}
