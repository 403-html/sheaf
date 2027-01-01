import { locale, num } from "./l10n.js";
import { el } from "./ui.js";
import { GROUP } from "./values.js";

const MINUTE = 60; // seconds
const HOUR = 3600;
const DAY = 86400;
const MONTH = 2629800; // the mean
const YEAR = 31557600;
const SECOND = 1000; // milliseconds
// The server counts in seconds, the browser in milliseconds.
export const dateOf = (seconds) => new Date(seconds * SECOND);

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
export const when = (seconds) => {
  const date = dateOf(seconds);
  const now = new Date();
  if (date.toDateString() === now.toDateString())
    return date.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  return date.toLocaleDateString(locale(), {
    day: "numeric",
    month: "short",
    ...(date.getFullYear() !== now.getFullYear() && { year: "2-digit" }),
  });
};
export const count1 = (value) => el("span", { class: "num big" }, num(value));
export const bare = (address) => (address.match(/<([^>]+)>/)?.[1] ?? address).toLowerCase();
export const tidy = (text) => text.replace(/\r\n/g, "\n").trimEnd();
export function ago(seconds) {
  const passed = seconds - Date.now() / SECOND;
  const format = new Intl.RelativeTimeFormat(locale(), { numeric: "auto", style: "short" });
  for (const [unit, length] of [
    ["year", YEAR],
    ["month", MONTH],
    ["day", DAY],
    ["hour", HOUR],
  ])
    if (Math.abs(passed) >= length) return format.format(Math.trunc(passed / length), unit);
  return format.format(Math.trunc(passed / MINUTE), "minute");
}
const KILOBYTE = 1024;
export const MEGABYTE = KILOBYTE * KILOBYTE;
export const size = (bytes) => {
  if (bytes < KILOBYTE) return bytes + " B";
  return bytes < MEGABYTE ? Math.round(bytes / KILOBYTE) + " KB" : (bytes / MEGABYTE).toFixed(1) + " MB";
};
export const daysOf = (action) => Number(action?.match(/^after:(\d+)$/)?.[1] ?? 0);
// eslint-disable-next-line no-magic-numbers -- the choices in the menu for the age of mail
export const DAYS = [7, 14, 30, 90, 180, 365];
export const same = (maker) => maker.edit && maker.does === maker.was.does; // another type gets a new entry, and the old one goes away
// The server answers when new mail comes. The short wait collects mails that come together.
export const sleep = (duration) => new Promise((resolve) => setTimeout(resolve, duration));
