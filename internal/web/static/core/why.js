import { srv, tr } from "../base/l10n.js";
import { el } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { guarded, kindName } from "./groups.js";
import { page } from "./state.js";

// Scam signs of several mails make one sentence. Protected mail tells the word that decided.
export function why(r) {
  if (r.group === GROUP.PROTECTED)
    return (
      r.reasons.map((x) => (guarded().includes(x) ? kindName(x) : srv(x))).join(", ") +
      (r.because?.length ? ": " + r.because.map(srv).join(", ") : "")
    );
  const scam = "Looks like a scam: ";
  const signs = new Set(r.reasons.filter((x) => x.startsWith(scam)).flatMap((x) => x.slice(scam.length).split(", ")));
  return [...r.reasons.filter((x) => !x.startsWith(scam)), ...(signs.size ? [scam + [...signs].join(", ")] : [])]
    .map(srv)
    .join(". ");
}
const unfolded = new Set(); // the term lists that show everything
export function terms(label, items, key) {
  if (!items?.length) return null;
  const open = unfolded.has(key) || items.length < 20;
  const shown = open ? items : items.slice(0, 16);
  return el(
    "div",
    { class: "lab" },
    label,
    el(
      "div",
      { class: "terms" },
      shown.map((t) => el("span", { class: "term" }, t)),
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
  list: hits.map((h) => h.host).join(", "),
  by: [...new Set(hits.map((h) => h.list))].join(", "),
});
