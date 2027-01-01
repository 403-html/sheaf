import { srv } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { guarded, kindIcon, kindName, ruleOf } from "./groups.js";
import { look } from "./look.js";
import { beside } from "./panes.js";
import { enqueue } from "./queue.js";
import { $, app, page, sum } from "./state.js";

export const grouping = (t, sender, pat, row) => [
  { do: "group", sender, to: t, pattern: pat },
  { move: row?.key ?? "-", to: t, n: row ? sum(row.counts) : 1, done: () => `${sender}: ${kindName(t)}` },
];
export const moveTo = (...a) => enqueue(...grouping(...a));
// Settings, Layout: the protected groups as icons, in place of "Change group". The right-click menu keeps all targets.
const quicks = () => (look().quick ? guarded().filter((k) => !ruleOf(k).off) : []);
const QUICK = 28;
export const TOOL = 36;
export const quickBtns = (r) =>
  !r || r.moving || r.group > GROUP.PEOPLE || !r.sender.includes("@")
    ? []
    : quicks().map((k, i, all) => {
        const here = r.group === GROUP.PROTECTED && r.reasons.length === 1 && r.reasons[0] === k;
        const b = iconBtn(
          kindIcon(k),
          kindName(k),
          () => moveTo(k, r.sender, r.pattern, r),
          "quick" + (here ? " here" : "") + (i === all.length - 1 ? " edge" : ""),
        );
        b.disabled = here;
        return b;
      });
export const widthOf = (tools) => {
  const n = tools.filter((b) => b.classList.contains("quick")).length;
  return n * QUICK + (n ? 9 : 0) + (tools.length - n) * TOOL;
};
export async function make(sender, subject) {
  beside();
  try {
    const p = await api("pattern/preview", { Sender: sender, Subject: subject, Account: app.account });
    app.current = null;
    $("#read").dataset.stamp = "";
    app.maker = { sender, words: p.words, any: p.words.map(() => false), rest: false, holes: p.holes, found: p };
    page.renderRead();
    page.renderList();
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
