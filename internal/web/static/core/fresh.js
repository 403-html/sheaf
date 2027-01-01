import { num, tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { app, sum } from "./state.js";

// The marks of the open group stay on its rows until the user goes to another group.
export const arrived = new Map();
export const before = new Map(); // before: the newest mail of the last visit, per row and account
export const freshOf = (r) => sum(app.state.fresh[r.key] ?? {});
export const freshIn = (rows) => rows.reduce((n, r) => n + freshOf(r), 0);
export const arrow = (n) =>
  n > 0 && el("span", { class: "arrived num", title: tr("arrived", { n }) }, icon("arrived"), el("span", {}, num(n)));
export const cameNow = (m) => m.id > (before.get(m.key)?.[m.account] ?? Infinity);
// A new mail that the user reads is not new anymore, so its row loses the mark too.
export const newIn = (r) => Math.min(arrived.get(r.key) ?? 0, sum(r.unread));
