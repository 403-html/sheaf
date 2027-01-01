import { srv, tr } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { api } from "./api.js";
import { arrived, cameNow } from "./fresh.js";
import { rowOf } from "./groups.js";
import { look } from "./look.js";
import { parse, showsMails } from "./route.js";
import { app, page } from "./state.js";

// New stars are off at the start: a star is a decision for later. Removing always works.
const unstarred = new Set(); // these can get their star back, because a click can be a mistake
export const nextStar = (ms) =>
  ms.every((m) => m.flagged)
    ? false
    : look().stars || ms.every((m) => m.flagged || unstarred.has(m.id))
      ? true
      : ms.some((m) => m.flagged)
        ? false
        : null;
export const starBtn = (ms, lit) => {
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
let marking = new Map();
let markTimer = 0;
let markRound = null;
export function flagsOf(map) {
  const out = [];
  for (const Seen of [true, false])
    for (const On of [true, false]) {
      const IDs = [...map].filter(([, m]) => m[Seen ? "seen" : "flagged"] === On).map(([id]) => id);
      if (IDs.length) out.push({ IDs, Seen, On });
    }
  return out;
}
export const marked = (items) => {
  for (const m of items)
    for (const map of [marking, app.marks])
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
export const tallyAll = () => {
  for (const map of [marking, app.marks])
    for (const x of map.values())
      for (const k of ["seen", "flagged"]) if (x[k] !== undefined && x.m) tally(x.m, k, x.was[k], x[k]);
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
      for (const q of flagsOf(marking)) await api("flag", q);
    } catch (e) {
      err = e;
    }
    marking = new Map();
    try {
      if (err) await page.refresh();
      else {
        await page.loadState();
        page.renderSide();
        if (parse().kind === "g" && !showsMails()) page.renderList();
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
export function flag(ids, seen, on) {
  if (!seen && !on) for (const id of ids) unstarred.add(id);
  const set = new Set(ids);
  const known = new Map(); // the mails on the page, as they were
  const apply = (v) => {
    const counted = new Set();
    const k = seen ? "seen" : "flagged";
    for (const m of [...app.mails.items, app.current].filter(Boolean))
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
    page.render();
  };
  apply(on);
  for (const id of ids) {
    const old = app.marks.get(id);
    const { m, ...was } = known.get(id) ?? {};
    app.marks.set(id, { m, was, ...old, [seen ? "seen" : "flagged"]: on });
  }
  clearTimeout(markTimer);
  markTimer = setTimeout(sendMarks, 400);
}
