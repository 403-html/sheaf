import { when } from "../base/format.js";
import { tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { arrived, before, freshOf } from "../core/fresh.js";
import { inGroup, ofKind } from "../core/groups.js";
import { flag } from "../core/marks.js";
import { arrange, beside } from "../core/panes.js";
import { inDrafts, parse, sourceOf } from "../core/route.js";
import { $, app, page } from "../core/state.js";

// The other mails of the conversation. They come after the text, and a failure shows nothing.
async function loadThread(m) {
  app.asking?.abort();
  if (m.thread || m.error || [GROUP.SUSPICIOUS, GROUP.SPAM].includes(m.group)) return;
  app.asking = new AbortController();
  try {
    m.thread = await api(`mail/${m.id}/thread`, undefined, app.asking.signal);
  } catch {
    return;
  }
  if (app.current === m) $("#read .thread")?.replaceWith(threadView(m));
}
export function threadView(m) {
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
export async function open(m) {
  // Only another draft needs the editor. All other mail opens next to it.
  if (app.compose && m.group === GROUP.OTHER && inDrafts()) {
    if (app.compose.draft === m.id) {
      app.compose.small = false;
      arrange();
      return $("#draft form").text.focus();
    }
    if (!(await page.leaveCompose())) return;
  }
  beside();
  app.current = m;
  app.images = false;
  app.cursor = app.mails.items.findIndex((x) => x.id === m.id);
  if (!m.body) {
    page.renderRead();
    page.renderList();
    try {
      m.body = await api("mail/" + m.id);
    } catch (e) {
      m.error = e.message;
    }
    if (app.current !== m) return;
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
      if (app.current !== m) return;
      app.current = null;
      return page.write(d);
    } catch (e) {
      m.error = e.message;
    }
  }
  page.renderRead();
  page.renderList();
  loadThread(m);
  if (!m.seen && m.group !== GROUP.SPAM && !m.error && !m.warn) flag([m.id], true, true);
}
// The open group is seen. A page in the background is not.
export function visit() {
  const { kind, arg, sub, h } = parse();
  const here = kind === "g" ? h : kind === "key" ? app.arrivedIn : "";
  if (here !== app.arrivedIn) {
    arrived.clear();
    before.clear();
    app.arrivedIn = here;
  }
  if (kind !== "g" || arg === "7" || app.query || document.hidden) return;
  const rows = (sub ? ofKind(sub) : app.state.rows.filter(inGroup(Number(arg)))).filter((r) => freshOf(r));
  if (!rows.length) return;
  const places = new Set();
  for (const r of rows) {
    before.set(r.key, { ...app.state.since[r.key], ...before.get(r.key) });
    arrived.set(r.key, (arrived.get(r.key) ?? 0) + freshOf(r));
    for (const id of app.account ? [app.account] : Object.keys(app.state.fresh[r.key])) {
      places.add(`${r.group === GROUP.PROTECTED ? "2/" + r.reasons[0] : r.group}@${id}`);
      delete app.state.fresh[r.key][id];
    }
  }
  api("visit", { Places: [...places], Newest: app.state.newest }).catch(() => {}); // the next visit tries again
}
document.addEventListener("visibilitychange", () => {
  if (app.state && !document.hidden && app.arrivedIn) {
    visit();
    page.renderSide();
    if (!app.current && !app.maker) page.renderList();
  }
});
