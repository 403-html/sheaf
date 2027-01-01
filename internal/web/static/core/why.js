import { srv, tr } from "../base/l10n.js";
import { el } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { guarded, kindName } from "./groups.js";
import { page } from "./state.js";

const FOLD_FROM = 20; // a longer list is folded
const FOLDED = 16; // and shows so many

// Scam signs of several mails make one sentence. Protected mail tells the word that decided.
export function why(row) {
  if (row.group === GROUP.PROTECTED)
    return (
      row.reasons.map((reason) => (guarded().includes(reason) ? kindName(reason) : srv(reason))).join(", ") +
      (row.because?.length ? ": " + row.because.map(srv).join(", ") : "")
    );
  const scam = "Looks like a scam: ";
  const signs = new Set(
    row.reasons.filter((reason) => reason.startsWith(scam)).flatMap((reason) => reason.slice(scam.length).split(", ")),
  );
  return [
    ...row.reasons.filter((reason) => !reason.startsWith(scam)),
    ...(signs.size ? [scam + [...signs].join(", ")] : []),
  ]
    .map(srv)
    .join(". ");
}
const unfolded = new Set(); // the term lists that show everything
export function terms(label, items, key) {
  if (!items?.length) return null;
  const open = unfolded.has(key) || items.length < FOLD_FROM;
  const shown = open ? items : items.slice(0, FOLDED);
  return el(
    "div",
    { class: "lab" },
    label,
    el(
      "div",
      { class: "terms" },
      shown.map((term) => el("span", { class: "term" }, term)),
      !open &&
        el(
          "button",
          {
            type: "button",
            class: "plus",
            onclick: () => {
              unfolded.add(key);
              page.renderList();
            },
          },
          tr("terms-more", { n: items.length - shown.length }),
        ),
    ),
  );
}
export const CHECKS = { People: 2, Suspicious: 8 };
export const listed = (hits) => ({
  list: hits.map((hit) => hit.host).join(", "),
  by: [...new Set(hits.map((hit) => hit.list))].join(", "),
});
