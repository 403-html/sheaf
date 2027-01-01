import { sleep } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { rowOf } from "./groups.js";
import { marked, sendMarks, tallyAll } from "./marks.js";
import { parse } from "./route.js";
import { app, page, selected, sum } from "./state.js";
import { tell, tellWindow } from "./tell.js";

const ASK_AGAIN = 800; // milliseconds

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
const takes = (step, mail) => {
  if (step.move) return step.move === mail.key && parse().kind === "g";
  if (step.ids) return step.ids.has(mail.id);
  return step.row && step.row === mail.key && (!step.account || step.account === mail.account);
};
export const gone = (mail) => waiting().some((step) => takes(step, mail));
// Mails in the queue leave the page at once, also from the numbers.
export function drop(found) {
  marked(found.items);
  const items = waiting().length ? found.items.filter((mail) => !gone(mail)) : found.items;
  const hidden = found.items.length - items.length;
  return { ...found, items, total: found.total - hidden, skip: (found.skip ?? 0) + hidden };
}
const less = (row, id, minus) => {
  for (const what of ["counts", "unread", "starred"])
    if (row[what][id] && (row[what][id] -= minus[what]) <= 0) delete row[what][id];
};
const ALL_OF_IT = { counts: Infinity, unread: Infinity, starred: Infinity };
function conceal(steps) {
  for (const step of steps) {
    const row = rowOf(step.move || step.row);
    if (step.ids) step.mails.forEach(concealMail);
    else if (step.move && row) regrouped(row, step.to);
    else if (row) concealRow(row, step.account);
  }
}
function concealRow(row, account) {
  for (const id of Object.keys(row.counts)) if (!account || Number(id) === account) less(row, id, ALL_OF_IT);
}
function concealMail(mail) {
  const row = rowOf(mail.key);
  if (row) less(row, mail.account, { counts: 1, unread: mail.seen ? 0 : 1, starred: mail.flagged ? 1 : 0 });
}
// A row that waits for its new group shows there at once. For "Patterns", the server decides later if it is Mixed or Single.
function regrouped(row, to) {
  const loose = sum(row.counts) > 1 ? GROUP.MIXED : GROUP.SINGLE;
  row.group =
    {
      People: GROUP.PEOPLE,
      Suspicious: GROUP.SUSPICIOUS,
      Patterns: row.pattern ? GROUP.PATTERNS : loose,
    }[to] ?? GROUP.PROTECTED;
  row.reasons = row.group === GROUP.PROTECTED ? [to] : [];
  row.because = [];
  row.moving = true;
}
export async function loadState() {
  for (const [name, pick] of app.picked) if (pick.saved) app.picked.delete(name);
  const state = await api("state");
  // What the user changed after the question is newer than the answer.
  for (const [name, pick] of app.picked) state.prefs[name] = pick.value;
  app.state = state;
  tellWindow();
  tallyAll();
  conceal(waiting());
}
// A step says what the server does. "mails" or "row" says what leaves the page.
export const enqueue = (step, what) => enqueueAll([[step, what]]);
const queued = ([step, { mails, row, done, n: size, move, to, rule }]) => {
  if (move || rule) return { step, done, move, to, rule, n: size ?? 1 };
  if (mails) return { step, done, mails, ids: new Set(step.ids), n: step.ids.length }; // not each mail is on the page
  return { step, done, row: row?.key, account: step.account, n: size ?? step.seen };
};
export function enqueueAll(list) {
  if (!list.length) return;
  const steps = list.map(queued);
  if (!app.queue.length) firstAt = Date.now();
  if (app.inside.items)
    app.inside.items = app.inside.items.filter((mail) => !steps.some((step) => step.ids?.has(mail.id)));
  app.queue.push(...steps);
  conceal(steps);
  app.mails = drop(app.mails);
  if (app.current && gone(app.current)) page.close();
  for (const id of selected) if (steps.some((step) => step.ids?.has(id))) selected.delete(id);
  app.cursor = app.current
    ? app.mails.items.findIndex((mail) => mail.id === app.current.id)
    : Math.min(app.cursor, app.mails.items.length - 1);
  clearTimeout(timer);
  timer = setTimeout(flush, Math.max(0, Math.min(GAP, firstAt + LONGEST - Date.now())));
  page.render();
  announce();
}
// Removed rules are no mails, so they have their own number.
const waits = () => {
  const mail = app.queue.filter((step) => !step.rule);
  return mail.length
    ? tr("queue-wait", { n: mail.reduce((total, step) => total + step.n, 0) })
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
      } catch (error) {
        return toast(srv(error.message), { bad: true });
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
function setWorking(isOn) {
  working = isOn;
  app.busy += isOn ? 1 : -1;
  for (const button of document.querySelectorAll(isOn ? "[data-wait]:not(:disabled)" : "[data-held]")) {
    button.disabled = isOn;
    if (isOn) button.dataset.held = "";
    else delete button.dataset.held;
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
      step.ids &&
      out.find(
        (other) => other.ids && other.do === step.do && other.account === step.account && other.folder === step.folder,
      );
    if (same) same.ids.push(...step.ids);
    else out.push(step.ids ? { ...step, ids: [...step.ids] } : step);
  }
  return out;
}
// The undo entries that this page made after the entry "last".
export const madeSince = (last) =>
  app.state.batches.filter((batch) => batch.id > last && !batch.automatic).map((batch) => batch.id);
async function sendQueue() {
  if (!app.queue.length) return;
  const list = app.queue;
  sending = list;
  app.queue = [];
  const last = app.state.batches[0]?.id ?? 0;
  const target = parse();
  const was = target.kind === "key" ? rowOf(target.arg) : null;
  app.doing = tr("queue-busy", { n: list.reduce((steps, step) => steps + step.n, 0) });
  setWorking(true);
  toast("");
  await sendMarks();
  const { results, error: failed } = await sendSteps(stepsOf(list));
  sending = [];
  let error = failed;
  try {
    await page.refresh();
    if (was?.moving) await follow(was, target.arg);
  } catch (err) {
    error ??= err;
  }
  setWorking(false);
  const bad = error ? srv(error.message) : [...new Set(results.flatMap((result) => result.errors).map(srv))].join(" ");
  carry.push({ list, results, made: madeSince(last) });
  if (!bad && app.queue.length) return announce(); // the next result also tells about this one
  const all = carry;
  carry = [];
  if (bad) toast(bad, { bad: true });
  else tellResult(all);
}
async function sendSteps(steps) {
  const results = [];
  try {
    for (let rest = steps; rest.length; rest = rest.slice(MOST))
      results.push(...(await api("batch", { steps: rest.slice(0, MOST) })));
    return { results };
  } catch (error) {
    return { results, error };
  }
}
function tellResult(rounds) {
  const made = rounds.flatMap((part) => part.made);
  const clicks = rounds.flatMap((part) => part.list);
  const total = {};
  for (const result of rounds.flatMap((part) => part.results))
    for (const [what, number] of Object.entries(result))
      if (typeof number === "number") total[what] = (total[what] ?? 0) + number;
  const text =
    clicks.length === 1 ? clicks[0].done(total) : resultOf(clicks, total) || tr(total.skipped ? "none-filed" : "saved");
  toast(text, { undo: made.length ? () => page.undo(made) : null });
}
function resultOf(clicks, total) {
  const texts = [
    ["archived", total.archived],
    ["deleted", total.deleted],
    ["spam", total.spam],
    ["grouped", clicks.filter((click) => click.move).length],
    ["rules", clicks.filter((click) => click.rule).length],
    ["inbox", total.restored],
    ["held", total.held],
  ]
    .filter(([, number]) => number)
    .map(([what, number]) => tr("done-" + what, { n: number }));
  if (total.locked) texts.push(stays(total));
  if (total.skipped > 0 && texts.length) texts.push(tr("done-kept", { n: total.skipped }));
  return texts.join(", ");
}
// The open group has another key after the move, so the page goes there.
async function follow(was, key) {
  const now =
    !rowOf(key) &&
    parse().arg === key &&
    app.state.rows.find((row) => row.sender === was.sender && row.pattern === was.pattern && row.group !== GROUP.SPAM);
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
      for (let left; (left = await api("queued")); await sleep(ASK_AGAIN)) tell(tr("queue-late", { n: left }));
      await page.refresh();
    } catch {
      // The next check tells what is wrong.
    }
    setWorking(false);
    if (!app.queue.length) toast(tr("saved"));
  })().finally(() => {
    round = null;
  });
}
// Mail with the lock stays, and the message tells how many.
export const stays = (result) => (result.locked ? tr("done-locked", { n: result.locked }) : "");
