import { locale, num } from "./l10n.js";
import { el } from "./ui.js";
import { GROUP } from "./values.js";

export const GROUPS = {
  [GROUP.PATTERNS]: "patterns",
  [GROUP.PEOPLE]: "people",
  [GROUP.PROTECTED]: "protected",
  [GROUP.SUSPICIOUS]: "suspicious",
  [GROUP.MIXED]: "mixed",
  [GROUP.SINGLE]: "single",
  [GROUP.SPAM]: "spam", // icon and text
};
// The address of a group in the page. A kind is a part of Protected.
export const pageOf = (group, kind) => `g/${group}${kind ? "/" + kind : ""}`;
export const when = (t) => {
  const d = new Date(t * 1000);
  const now = new Date();
  if (d.toDateString() === now.toDateString())
    return d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  return d.toLocaleDateString(locale(), {
    day: "numeric",
    month: "short",
    ...(d.getFullYear() !== now.getFullYear() && { year: "2-digit" }),
  });
};
export const count1 = (v) => el("span", { class: "num big" }, num(v));
export const bare = (a) => (a.match(/<([^>]+)>/)?.[1] ?? a).toLowerCase();
export const tidy = (t) => t.replace(/\r\n/g, "\n").trimEnd();
export function ago(t) {
  const s = t - Date.now() / 1000;
  const f = new Intl.RelativeTimeFormat(locale(), { numeric: "auto", style: "short" });
  for (const [unit, n] of [
    ["year", 31557600],
    ["month", 2629800],
    ["day", 86400],
    ["hour", 3600],
  ])
    if (Math.abs(s) >= n) return f.format(Math.trunc(s / n), unit);
  return f.format(Math.trunc(s / 60), "minute");
}
export const size = (n) =>
  n < 1024 ? n + " B" : n < 1048576 ? Math.round(n / 1024) + " KB" : (n / 1048576).toFixed(1) + " MB";
export const daysOf = (action) => Number(action?.match(/^after:(\d+)$/)?.[1] ?? 0);
export const DAYS = [7, 14, 30, 90, 180, 365];
export const same = (m) => m.edit && m.does === m.was.does; // another type gets a new entry, and the old one goes away
// The server answers when new mail comes. The short wait collects mails that come together.
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
