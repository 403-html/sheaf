import { when } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, toastBox } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { iconSpin } from "./frames.js";
import { app, page } from "./state.js";

const BAR_LEAST = 0.04; // so that the bar shows at once

// The title of the window shows how many mails came since the user looked at it. Spam and suspicious mail do not count.
let unseen = 0;
let lastFresh = null;
export function tellWindow() {
  const all = app.state.rows
    .filter((row) => ![GROUP.SUSPICIOUS, GROUP.SPAM, GROUP.OTHER].includes(row.group) && !row.mine)
    .reduce(
      (total, row) => total + Object.values(app.state.fresh[row.key] ?? {}).reduce((sum, number) => sum + number, 0),
      0,
    );
  const more = lastFresh === null ? 0 : Math.max(0, all - lastFresh);
  lastFresh = all;
  if (app.state.window && more && !document.hasFocus()) sayUnseen(unseen + more);
}
const sayUnseen = (count) => {
  unseen = count;
  api("window/news", { N: count }).catch(() => {});
};
addEventListener("focus", () => {
  if (unseen) sayUnseen(0);
});
const status = el("button", { type: "button", id: "status", onclick: () => page.scan() });
const renewal = el("span", { id: "renewal" });
export const signal = el("div", { id: "signal" }, toastBox, renewal, status); // messages cover the buttons
// The button for a new version of Sheaf. It shows only if there is one.
export function tellNew() {
  const update = app.state.window?.update;
  const step = update?.step ?? "";
  const isWaiting = step === "ready" && app.restarting;
  const key = step + update?.version + isWaiting;
  if (renewal.dataset.key === key) return;
  renewal.dataset.key = key;
  const text = (step === "new" && update.byHand && "page") || (isWaiting && "wait") || step;
  const tip = step && tr("update-" + text, { version: update.version });
  renewal.replaceChildren();
  if (step === "loading")
    renewal.append(el("span", { class: "ib", role: "status", "aria-label": tip, "data-tip": tip }, iconSpin()));
  else if (step) renewal.append(iconBtn("update", tip, step === "ready" ? page.restart : page.getNew, "lit"));
}
export function tell(text) {
  app.doing = text;
  tellFresh();
}
export function tellFresh() {
  tellNew();
  const mine = app.state.accounts.filter((account) => !app.account || account.id === app.account);
  const isBusy = app.scanning || app.busy > 0;
  const set = (cls, text, tip) => {
    status.className = cls;
    status.dataset.tip = tip;
    status.setAttribute("aria-label", isBusy ? text : `${text}. ${tr("scan")}`);
  };
  status.hidden = !app.state.accounts.length;
  status.disabled = isBusy;
  if (isBusy) {
    const text = srv(app.doing) || tr(app.scanning ? "scan-start" : "working");
    const [, done, all] = /(\d+) of (\d+)/.exec(app.doing) ?? [];
    if (!status.classList.contains("on")) status.replaceChildren(iconSpin(), el("span", { class: "cut" }), el("i"));
    set("on" + (all > 0 ? "" : " blind"), text, text);
    status.children[1].textContent = text;
    status.children[2].style.setProperty("--done", all > 0 ? Math.max(BAR_LEAST, done / all) : 0);
    return;
  }
  // The note about a failed scan stays until a scan works.
  const failed = mine.filter((account) => account.lastError);
  const last = Math.min(...mine.map((account) => account.lastScan));
  const checked = last ? tr("checked", { at: when(last) }) : tr("scan");
  const text = failed.length ? tr("no-answer", { n: failed.length, name: failed[0].name }) : checked;
  set(
    failed.length ? "bad" : "",
    text,
    failed.length
      ? failed.map((account) => `${account.name}: ${srv(account.lastError)}`).join("\n")
      : `${tr("scan")} (.)`,
  );
  status.replaceChildren(
    icon(failed.length ? "suspicious" : "ok", "now"),
    icon("scan", "again"),
    el("span", { class: "cut" }, text),
  );
}
// The card of the account.
export const info = el("span", { id: "info", class: "cut dim" });
