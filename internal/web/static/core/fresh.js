import { num, tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { app, sum } from "./state.js";

// The marks of the open group stay on its rows until the user goes to another group.
export const arrived = new Map();
export const before = new Map(); // before: the newest mail of the last visit, per row and account
export const freshOf = (row) => sum(app.state.fresh[row.key] ?? {});
export const freshIn = (rows) => rows.reduce((count, row) => count + freshOf(row), 0);
export const arrow = (count) =>
  count > 0 &&
  el("span", { class: "arrived num", title: tr("arrived", { n: count }) }, icon("arrived"), el("span", {}, num(count)));
export const cameNow = (mail) => mail.id > (before.get(mail.key)?.[mail.account] ?? Infinity);
// A new mail that the user reads is not new anymore, so its row loses the mark too.
export const newIn = (row) => Math.min(arrived.get(row.key) ?? 0, sum(row.unread));
