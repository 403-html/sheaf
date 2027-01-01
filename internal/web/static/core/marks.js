import { srv, tr } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { api } from "./api.js";
import { arrived, cameNow } from "./fresh.js";
import { rowOf } from "./groups.js";
import { look } from "./look.js";
import { parse, showsMails } from "./route.js";
import { app, page } from "./state.js";

const SEND_WAIT = 400; // milliseconds, so that many clicks go out together

// New stars are off at the start: a star is a decision for later. Removing always works.
const unstarred = new Set(); // these can get their star back, because a click can be a mistake
export const nextStar = (mails) => {
  if (mails.every((mail) => mail.flagged)) return false;
  if (look().stars || mails.every((mail) => mail.flagged || unstarred.has(mail.id))) return true;
  return mails.some((mail) => mail.flagged) ? false : null;
};
export const starBtn = (mails, lit) => {
  const next = mails.length ? nextStar(mails) : null;
  return (
    next !== null &&
    iconBtn(
      "star",
      tr(next ? "star" : "star-off"),
      () =>
        flag(
          mails.map((mail) => mail.id),
          false,
          next,
        ),
      lit && !next ? "on" : "",
    )
  );
};
let marking = new Map();
let markTimer = 0;
let markRound = null;
const FLAGS = ["seen", "flagged"];
export function flagsOf(map) {
  const out = [];
  for (const what of FLAGS)
    for (const value of [true, false]) {
      const IDs = [...map].filter(([, mark]) => mark[what] === value).map(([id]) => id);
      if (IDs.length) out.push({ IDs, Seen: what === "seen", On: value });
    }
  return out;
}
const setFlags = (mark) => FLAGS.filter((what) => mark?.[what] !== undefined);
export const marked = (items) => {
  for (const mail of items)
    for (const mark of [marking.get(mail.id), app.marks.get(mail.id)])
      for (const what of setFlags(mark)) mail[what] = mark[what];
};
// The numbers of the row follow at once. "was" is what the server still counts.
function tally(mail, what, was, now) {
  const row = rowOf(mail.key);
  const box = row?.[what === "seen" ? "unread" : "starred"];
  const change = (what === "seen" ? -1 : 1) * (Number(!!now) - Number(!!was));
  if (box && change) {
    box[mail.account] = (box[mail.account] ?? 0) + change;
    if (box[mail.account] <= 0) delete box[mail.account];
  }
}
export const tallyAll = () => {
  for (const mark of [...marking.values(), ...app.marks.values()])
    if (mark.m) for (const what of setFlags(mark)) tally(mark.m, what, mark.was[what], mark[what]);
};
export async function sendMarks() {
  clearTimeout(markTimer);
  while (markRound) await markRound;
  if (!app.marks.size) return;
  markRound = (async () => {
    marking = app.marks;
    app.marks = new Map();
    let err;
    try {
      for (const change of flagsOf(marking)) await api("flag", change);
    } catch (error) {
      err = error;
    }
    marking = new Map();
    try {
      if (err) await page.refresh();
      else {
        await page.loadState();
        page.renderSide();
        if (parse().kind === "g" && !showsMails()) page.renderList();
      }
    } catch (error) {
      err ??= error;
    }
    if (err) toast(srv(err.message), { bad: true });
  })().finally(() => {
    markRound = null;
  });
  return markRound;
}
export function flag(ids, seen, value) {
  if (!seen && !value) for (const id of ids) unstarred.add(id);
  const what = seen ? "seen" : "flagged";
  const set = new Set(ids);
  const known = new Map(); // the mails on the page, as they were
  for (const mail of [...app.mails.items, app.current].filter((one) => one && set.has(one.id))) {
    if (!known.has(mail.id)) {
      if (seen && !!mail.seen !== value && cameNow(mail))
        arrived.set(mail.key, Math.max(0, (arrived.get(mail.key) ?? 0) + (value ? -1 : 1)));
      known.set(mail.id, { seen: !!mail.seen, flagged: !!mail.flagged, m: mail });
      tally(mail, what, mail[what], value);
    }
    mail[what] = value;
  }
  page.render();
  for (const id of ids) {
    const { m: mail, ...was } = known.get(id) ?? {};
    app.marks.set(id, { m: mail, was, ...app.marks.get(id), [what]: value });
  }
  clearTimeout(markTimer);
  markTimer = setTimeout(sendMarks, SEND_WAIT);
}
