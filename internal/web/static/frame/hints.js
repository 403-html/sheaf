import { tr } from "../base/l10n.js";
import { el } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { off } from "../core/groups.js";
import { firstScan } from "../core/load.js";
import { pref } from "../core/look.js";
import { $, app, count } from "../core/state.js";

// Two bubbles, one time each: what "Whole inbox" is, then a review of the starred mail.
export const hintBox = el("div", { id: "hint", role: "status", hidden: true });
document.body.append(hintBox);
const STEPS = { inbox: "1", starred: "2" };
const hintStep = () =>
  !app.state.accounts.length || firstScan()
    ? ""
    : !app.state.prefs.intro && !off("inbox")
      ? "inbox"
      : app.state.prefs.intro !== "2" &&
          !off("starred") &&
          count(
            app.state.rows.filter((row) => row.group !== GROUP.SPAM),
            "starred",
          ) > 0
        ? "starred"
        : "";
export const hintDone = (step = hintStep()) => {
  if (step) {
    pref("intro", STEPS[step]);
    placeHint();
  }
};
function fillHint(step) {
  const total = count(
    app.state.rows.filter((row) => row.group !== GROUP.SPAM),
    "starred",
  );
  const btn = (text, onclick, cls = "") => el("button", { type: "button", class: "btn " + cls, onclick }, tr(text));
  hintBox.replaceChildren(
    ...(step === "inbox"
      ? [el("b", {}, tr("whole-inbox")), el("div", {}, tr("hint-text")), btn("hint-ok", () => hintDone(step))]
      : [
          el("b", {}, tr("hint-stars", { n: total })),
          el("div", {}, tr("hint-stars-text")),
          el(
            "div",
            { class: "opt" },
            btn("hint-review", () => {
              hintDone(step);
              location.hash = "starred";
            }),
            btn("hint-later", () => hintDone(step), "quiet"),
          ),
        ]),
  );
}
// The bubble takes its place after the whole page is drawn, and again when the menu moves.
let hintFrame = 0;
export const hintSoon = () => {
  cancelAnimationFrame(hintFrame);
  hintFrame = requestAnimationFrame(() => app.state && placeHint());
};
export function placeHint() {
  const step = hintStep();
  const anchor = step && $(`#side a[href="#${step}"]`);
  hintBox.hidden = !anchor;
  if (!anchor) return;
  if (placeHint.step !== step) {
    placeHint.step = step;
    placeHint.y = -1;
    fillHint(step);
  }
  if (placeHint.y !== anchor.offsetTop) {
    placeHint.y = anchor.offsetTop;
    anchor.scrollIntoView({ block: "nearest" });
  } // the menu got longer or shorter
  const rect = anchor.getBoundingClientRect();
  const box = $("#side").getBoundingClientRect();
  if (rect.bottom > box.bottom + 1 || rect.top < box.top - 1) {
    hintBox.hidden = true;
    return;
  } // the line is scrolled away
  const top = Math.max(8, Math.min(innerHeight - hintBox.offsetHeight - 8, rect.top + rect.height / 2 - 28));
  hintBox.style.left = rect.right + 14 + "px";
  hintBox.style.top = top + "px";
  hintBox.style.setProperty("--tip", rect.top + rect.height / 2 - top - 6 + "px");
}
new ResizeObserver(() => {
  placeHint.step = "";
  hintSoon();
}).observe($("#side"));
$("#side").addEventListener("scroll", hintSoon);
$("#side").addEventListener("click", (event) => {
  const step = hintStep();
  if (step && event.target.closest(`a[href="#${step}"]`)) hintDone(step);
});
