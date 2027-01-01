import { tr } from "./l10n.js";
import { el, iconBtn, parts } from "./parts.js";
import { actions } from "./popup.js";

// Groups of buttons in one line. What has no space goes to the "More" menu, in the order of "leaving".
export function toolLine(groups, leaving) {
  const all = groups.map((group) => [group].flat(Infinity).filter(Boolean));
  const order = leaving.flat(Infinity).filter(Boolean);
  const more = iconBtn("more", tr("more"), (event) => actions(event.currentTarget, hiddenItems(all)));
  more.setAttribute("aria-haspopup", "menu");
  more.hidden = true;
  const line = el("div", { class: "acts-all" }, parts(...all), more);
  const fit = () => {
    for (const button of order) button.hidden = false;
    more.hidden = true;
    showSplits(line);
    for (const button of order) {
      if (line.scrollWidth <= line.clientWidth) return;
      button.hidden = true;
      more.hidden = false;
      showSplits(line);
    }
  };
  new ResizeObserver(fit).observe(line);
  return line;
}
// A line comes before each group of the menu, as between the buttons.
const hiddenItems = (groups) =>
  groups
    .map((group) => group.filter((button) => button.hidden).map((button) => button.item))
    .filter((group) => group.length)
    .flatMap((group, i) => group.map((item, place) => ({ ...item, line: i > 0 && place === 0 })));
// A thin line stays only between two buttons that show.
function showSplits(line) {
  let split = null;
  let isAfterButton = false;
  for (const node of line.children)
    if (node.classList.contains("split")) {
      node.hidden = true;
      split ??= node;
    } else if (!node.hidden) {
      if (split && isAfterButton) split.hidden = false;
      split = null;
      isAfterButton = true;
    }
}
