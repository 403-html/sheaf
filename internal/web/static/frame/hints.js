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
            app.state.rows.filter((r) => r.group !== GROUP.SPAM),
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
  const n = count(
    app.state.rows.filter((r) => r.group !== GROUP.SPAM),
    "starred",
  );
  const btn = (text, onclick, cls = "") => el("button", { type: "button", class: "btn " + cls, onclick }, tr(text));
  hintBox.replaceChildren(
    ...(step === "inbox"
      ? [el("b", {}, tr("whole-inbox")), el("div", {}, tr("hint-text")), btn("hint-ok", () => hintDone(step))]
      : [
          el("b", {}, tr("hint-stars", { n })),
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
  const at = step && $(`#side a[href="#${step}"]`);
  hintBox.hidden = !at;
  if (!at) return;
  if (placeHint.step !== step) {
    placeHint.step = step;
    placeHint.y = -1;
    fillHint(step);
  }
  if (placeHint.y !== at.offsetTop) {
    placeHint.y = at.offsetTop;
    at.scrollIntoView({ block: "nearest" });
  } // the menu got longer or shorter
  const r = at.getBoundingClientRect();
  const box = $("#side").getBoundingClientRect();
  if (r.bottom > box.bottom + 1 || r.top < box.top - 1) {
    hintBox.hidden = true;
    return;
  } // the line is scrolled away
  const top = Math.max(8, Math.min(innerHeight - hintBox.offsetHeight - 8, r.top + r.height / 2 - 28));
  hintBox.style.left = r.right + 14 + "px";
  hintBox.style.top = top + "px";
  hintBox.style.setProperty("--tip", r.top + r.height / 2 - top - 6 + "px");
}
new ResizeObserver(() => {
  placeHint.step = "";
  hintSoon();
}).observe($("#side"));
$("#side").addEventListener("scroll", hintSoon);
$("#side").addEventListener("click", (e) => {
  const step = hintStep();
  if (step && e.target.closest(`a[href="#${step}"]`)) hintDone(step);
});
