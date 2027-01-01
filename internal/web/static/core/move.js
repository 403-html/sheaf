import { srv } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { guarded, kindIcon, kindName, ruleOf } from "./groups.js";
import { look } from "./look.js";
import { beside } from "./panes.js";
import { enqueue } from "./queue.js";
import { $, app, page, sum } from "./state.js";

export const grouping = (target, sender, pat, row) => [
  { do: "group", sender, to: target, pattern: pat },
  { move: row?.key ?? "-", to: target, n: row ? sum(row.counts) : 1, done: () => `${sender}: ${kindName(target)}` },
];
export const moveTo = (...args) => enqueue(...grouping(...args));
// Settings, Layout: the protected groups as icons, in place of "Change group". The right-click menu keeps all targets.
const quicks = () => (look().quick ? guarded().filter((kind) => !ruleOf(kind).off) : []);
const QUICK = 28; // pixels for one button
const QUICK_EDGE = 9; // and for the line after the last one
export const TOOL = 36;
export const quickBtns = (row) =>
  !row || row.moving || row.group > GROUP.PEOPLE || !row.sender.includes("@")
    ? []
    : quicks().map((kind, i, all) => {
        const here = row.group === GROUP.PROTECTED && row.reasons.length === 1 && row.reasons[0] === kind;
        const button = iconBtn(
          kindIcon(kind),
          kindName(kind),
          () => moveTo(kind, row.sender, row.pattern, row),
          "quick" + (here ? " here" : "") + (i === all.length - 1 ? " edge" : ""),
        );
        button.disabled = here;
        return button;
      });
export const widthOf = (tools) => {
  const count = tools.filter((button) => button.classList.contains("quick")).length;
  return count * QUICK + (count ? QUICK_EDGE : 0) + (tools.length - count) * TOOL;
};
export async function make(sender, subject) {
  beside();
  try {
    const found = await api("pattern/preview", { Sender: sender, Subject: subject, Account: app.account });
    app.current = null;
    $("#read").dataset.stamp = "";
    app.maker = {
      sender,
      words: found.words,
      any: found.words.map(() => false),
      rest: false,
      holes: found.holes,
      found: found,
    };
    page.renderRead();
    page.renderList();
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
}
