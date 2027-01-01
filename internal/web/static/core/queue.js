import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { rowOf } from "./groups.js";
import { marked, sendMarks, tallyAll } from "./marks.js";
import { parse } from "./route.js";
import { app, page, selected, sum } from "./state.js";
import { tell, tellWindow } from "./tell.js";

// Clicks on mail wait here, so that many of them go to the mail server together.
const GAP = 2500;
const LONGEST = 15000;
const MOST = 500; // the server takes 500 steps at once
let sending = [];
export let working = false;
export let timer = 0;
let firstAt = 0;
let carry = [];
export const waiting = () => [...sending, ...app.queue];
export const queuing = () => working || app.queue.length > 0;
export const gone = (m) =>
  waiting().some((q) =>
    q.move
      ? q.move === m.key && parse().kind === "g"
      : q.ids
        ? q.ids.has(m.id)
        : q.row && q.row === m.key && (!q.account || q.account === m.account),
  );
// Mails in the queue leave the page at once, also from the numbers.
export function drop(p) {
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
      for (const r of app.state.rows)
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
export async function loadState() {
  app.state = await api("state");
  tellWindow();
  tallyAll();
  conceal(waiting());
}
// A step says what the server does. "mails" or "row" says what leaves the page.
export const enqueue = (step, what) => enqueueAll([[step, what]]);
export function enqueueAll(list) {
  if (!list.length) return;
  const qs = list.map(([step, { mails: ms, row, done, n, move, to, rule }]) =>
    move || rule
      ? { step, done, move, to, rule, n: n ?? 1 }
      : ms
        ? { step, done, mails: ms, ids: new Set(ms.map((m) => m.id)), n: ms.length }
        : { step, done, row: row?.key, account: step.account, n: n ?? step.seen },
  );
  if (!app.queue.length) firstAt = Date.now();
  if (app.inside.items) app.inside.items = app.inside.items.filter((m) => !qs.some((q) => q.ids?.has(m.id)));
  app.queue.push(...qs);
  conceal(qs);
  app.mails = drop(app.mails);
  if (app.current && gone(app.current)) page.close();
  for (const id of selected) if (qs.some((q) => q.ids?.has(id))) selected.delete(id);
  app.cursor = app.current
    ? app.mails.items.findIndex((m) => m.id === app.current.id)
    : Math.min(app.cursor, app.mails.items.length - 1);
  clearTimeout(timer);
  timer = setTimeout(flush, Math.max(0, Math.min(GAP, firstAt + LONGEST - Date.now())));
  page.render();
  announce();
}
// Removed rules are no mails, so they have their own number.
const waits = () => {
  const mail = app.queue.filter((q) => !q.rule);
  return mail.length
    ? tr("queue-wait", { n: mail.reduce((t, q) => t + q.n, 0) })
    : tr("queue-rules", { n: app.queue.length });
};
const announce = () =>
  toast(waits(), {
    stay: true,
    time: Math.max(0, Math.min(GAP, firstAt + LONGEST - Date.now())),
    undo: async () => {
      clearTimeout(timer);
      app.queue = [];
      try {
        await page.refresh();
      } catch (e) {
        return toast(srv(e.message), { bad: true });
      }
      toast(tr("queue-off"));
    },
  });
// Buttons that need the mail server are off while the queue works.
export function wait(btn) {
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
  app.busy += on ? 1 : -1;
  for (const b of document.querySelectorAll(on ? "[data-wait]:not(:disabled)" : "[data-held]")) {
    b.disabled = on;
    on ? (b.dataset.held = "") : delete b.dataset.held;
  }
  page.renderTop();
}
let round = null;
async function flush() {
  clearTimeout(timer);
  if (round) {
    await round;
    if (!app.queue.length) return;
  }
  round ??= sendQueue().finally(() => {
    round = null;
  });
  return round;
}
export const drain = async () => {
  while (queuing()) await flush();
};
export function stepsOf(list) {
  const out = [];
  for (const { step } of list) {
    const same =
      step.ids && out.find((s) => s.ids && s.do === step.do && s.account === step.account && s.folder === step.folder);
    same ? same.ids.push(...step.ids) : out.push(step.ids ? { ...step, ids: [...step.ids] } : step);
  }
  return out;
}
async function sendQueue() {
  if (!app.queue.length) return;
  sending = app.queue;
  app.queue = [];
  const list = sending;
  const last = app.state.batches[0]?.id ?? 0;
  const at = parse();
  const was = at.kind === "key" ? rowOf(at.arg) : null;
  app.doing = tr("queue-busy", { n: list.reduce((t, q) => t + q.n, 0) });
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
    await page.refresh();
    if (was?.moving) await follow(was, at.arg);
  } catch (e) {
    err ??= e;
  }
  setWorking(false);
  const bad = err ? srv(err.message) : [...new Set(rs.flatMap((r) => r.errors).map(srv))].join(" ");
  carry.push({ list, rs, made: app.state.batches.filter((b) => b.id > last && !b.automatic).map((b) => b.id) });
  if (bad) {
    carry = [];
    return toast(bad, { bad: true });
  }
  if (app.queue.length) return announce(); // the next result also tells about this one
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
    undo: made.length ? () => page.undo(made) : null,
  });
}
// The open group has another key after the move, so the page goes there.
async function follow(was, key) {
  const now =
    !rowOf(key) &&
    parse().arg === key &&
    app.state.rows.find((r) => r.sender === was.sender && r.pattern === was.pattern && r.group !== GROUP.SPAM);
  if (!now) return;
  history.replaceState(null, "", "#" + encodeURIComponent("key/" + now.key));
  await page.loadMails();
  page.render();
}
// After a reload, the server can still work on earlier clicks. New clicks wait for it.
export async function catchUp() {
  if (round || !(await api("queued"))) return;
  setWorking(true);
  round = (async () => {
    try {
      for (let n; (n = await api("queued")); await new Promise((r) => setTimeout(r, 800)))
        tell(tr("queue-late", { n }));
      await page.refresh();
    } catch {}
    setWorking(false);
    if (!app.queue.length) toast(tr("saved"));
  })().finally(() => {
    round = null;
  });
}
// Mail with the lock stays, and the message tells how many.
export const stays = (r) => (r.locked ? tr("done-locked", { n: r.locked }) : "");
