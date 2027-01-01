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
async function loadThread(mail) {
  app.asking?.abort();
  if (mail.thread || mail.error || [GROUP.SUSPICIOUS, GROUP.SPAM].includes(mail.group)) return;
  app.asking = new AbortController();
  try {
    mail.thread = await api(`mail/${mail.id}/thread`, undefined, app.asking.signal);
  } catch {
    return;
  }
  if (app.current === mail) $("#read .thread")?.replaceWith(threadView(mail));
}
export function threadView(mail) {
  const all = mail.thread ?? [];
  return el(
    "div",
    { class: "thread", hidden: !all.length, role: "list", "aria-label": tr("thread") },
    all.map((other) =>
      el(
        "button",
        {
          type: "button",
          role: "listitem",
          class: other.seen || other.mine ? "" : "new",
          "aria-current": other.id === mail.id ? "true" : null,
          onclick: () => {
            if (other.id !== mail.id) {
              other.thread = all;
              open(other);
            }
          },
        },
        icon(other.mine ? "send" : "read"),
        el("span", { class: "cut" }, other.mine ? tr("thread-to", { name: other.name }) : other.name || other.addr),
        el("span", { class: "dim num" }, when(other.date)),
      ),
    ),
  );
}
export async function open(mail) {
  const isDraft = mail.group === GROUP.OTHER && inDrafts();
  // Only another draft needs the editor. All other mail opens next to it.
  if (app.compose && isDraft) {
    if (app.compose.draft === mail.id) return showDraft();
    if (!(await page.leaveCompose())) return;
  }
  beside();
  app.current = mail;
  app.images = false;
  app.cursor = app.mails.items.findIndex((other) => other.id === mail.id);
  if (!mail.body) await download(mail);
  if (app.current !== mail) return;
  if (isDraft && mail.body && (await writeOn(mail))) return;
  page.renderRead();
  page.renderList();
  loadThread(mail);
  if (!mail.seen && mail.group !== GROUP.SPAM && !mail.error && !mail.warn) flag([mail.id], true, true);
}
async function download(mail) {
  mail.error = "";
  page.renderRead();
  page.renderList();
  try {
    mail.body = await api("mail/" + mail.id);
  } catch (error) {
    mail.error = error.message;
  }
}
function showDraft() {
  app.compose.small = false;
  arrange();
  $("#draft form").text.focus();
}
// A draft opens for writing. This is false if it cannot, and then the mail opens to read.
async function writeOn(mail) {
  const { to, cc, bcc, files } = mail.body;
  const line = (people) => people.join(", ");
  mail.error = "";
  try {
    const draft = {
      account: mail.account,
      draft: mail.id,
      to: line(to),
      cc: line(cc),
      bcc: line(bcc),
      subject: mail.subject,
      ...(await sourceOf(mail)),
      files: files.map((file, keep) => ({ keep, name: file.name, size: file.size })),
    };
    if (app.current === mail) {
      app.current = null;
      await page.write(draft);
    }
    return true;
  } catch (error) {
    mail.error = error.message;
    return false;
  }
}
// The open group is seen. A page in the background is not.
export function visit() {
  const { kind, arg, sub, h: address } = parse();
  const here = { g: address, key: app.arrivedIn }[kind] ?? "";
  if (here !== app.arrivedIn) {
    arrived.clear();
    before.clear();
    app.arrivedIn = here;
  }
  if (kind !== "g" || arg === "7" || app.query || document.hidden) return;
  const rows = (sub ? ofKind(sub) : app.state.rows.filter(inGroup(Number(arg)))).filter((row) => freshOf(row));
  if (!rows.length) return;
  const places = new Set();
  for (const row of rows) {
    before.set(row.key, { ...app.state.since[row.key], ...before.get(row.key) });
    arrived.set(row.key, (arrived.get(row.key) ?? 0) + freshOf(row));
    for (const id of app.account ? [app.account] : Object.keys(app.state.fresh[row.key])) {
      places.add(`${row.group === GROUP.PROTECTED ? "2/" + row.reasons[0] : row.group}@${id}`);
      delete app.state.fresh[row.key][id];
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
