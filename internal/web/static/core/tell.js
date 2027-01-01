import { when } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, toastBox } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { iconSpin } from "./frames.js";
import { app, page } from "./state.js";

// The title of the window shows how many mails came since the user looked at it. Spam and suspicious mail do not count.
let unseen = 0;
let lastFresh = null;
export function tellWindow() {
  const all = app.state.rows
    .filter((r) => ![GROUP.SUSPICIOUS, GROUP.SPAM, GROUP.OTHER].includes(r.group) && !r.mine)
    .reduce((n, r) => n + Object.values(app.state.fresh[r.key] ?? {}).reduce((a, b) => a + b, 0), 0);
  const more = lastFresh === null ? 0 : Math.max(0, all - lastFresh);
  lastFresh = all;
  if (app.state.window && more && !document.hasFocus()) sayUnseen(unseen + more);
}
const sayUnseen = (n) => {
  unseen = n;
  api("window/news", { N: n }).catch(() => {});
};
addEventListener("focus", () => {
  if (unseen) sayUnseen(0);
});
const status = el("button", { type: "button", id: "status", onclick: () => page.scan() });
const renewal = el("span", { id: "renewal" });
export const signal = el("div", { id: "signal" }, toastBox, renewal, status); // messages cover the buttons
// The button for a new version of Sheaf. It shows only if there is one.
export function tellNew() {
  const u = app.state.window?.update;
  const step = u?.step ?? "";
  const key = step + u?.version;
  if (renewal.dataset.key === key) return;
  renewal.dataset.key = key;
  const tip = step && tr(step === "new" && u.byHand ? "update-page" : "update-" + step, { version: u.version });
  renewal.replaceChildren(
    ...(!step
      ? []
      : step === "loading"
        ? [el("span", { class: "ib", role: "status", "aria-label": tip, "data-tip": tip }, iconSpin())]
        : [iconBtn("update", tip, step === "ready" ? page.restart : page.getNew, "lit")]),
  );
}
export function tell(text) {
  app.doing = text;
  tellFresh();
}
export function tellFresh() {
  tellNew();
  const mine = app.state.accounts.filter((a) => !app.account || a.id === app.account);
  const on = app.scanning || app.busy > 0;
  const set = (cls, text, tip) => {
    status.className = cls;
    status.dataset.tip = tip;
    status.setAttribute("aria-label", on ? text : `${text}. ${tr("scan")}`);
  };
  status.hidden = !app.state.accounts.length;
  status.disabled = on;
  if (on) {
    const text = srv(app.doing) || tr(app.scanning ? "scan-start" : "working");
    const [, n, all] = /(\d+) of (\d+)/.exec(app.doing) ?? [];
    if (!status.classList.contains("on")) status.replaceChildren(iconSpin(), el("span", { class: "cut" }), el("i"));
    set("on" + (all > 0 ? "" : " blind"), text, text);
    status.children[1].textContent = text;
    status.children[2].style.setProperty("--done", all > 0 ? Math.max(0.04, n / all) : 0);
    return;
  }
  // The note about a failed scan stays until a scan works.
  const failed = mine.filter((a) => a.lastError);
  const last = Math.min(...mine.map((a) => a.lastScan));
  const text = failed.length
    ? tr("no-answer", { n: failed.length, name: failed[0].name })
    : last
      ? tr("checked", { at: when(last) })
      : tr("scan");
  set(
    failed.length ? "bad" : "",
    text,
    failed.length ? failed.map((a) => `${a.name}: ${srv(a.lastError)}`).join("\n") : `${tr("scan")} (.)`,
  );
  status.replaceChildren(
    icon(failed.length ? "suspicious" : "ok", "now"),
    icon("scan", "again"),
    el("span", { class: "cut" }, text),
  );
}
// The card of the account.
export const info = el("span", { id: "info", class: "cut dim" });
