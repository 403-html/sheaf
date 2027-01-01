import { sleep } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { avatar, el, icon, select, toast, toastBox } from "../base/ui.js";
import { api } from "../core/api.js";
import { accName } from "../core/groups.js";
import { showPage } from "../core/load.js";
import { drain, queuing } from "../core/queue.js";
import { parse } from "../core/route.js";
import { $, app } from "../core/state.js";
import { info, tellFresh, tellNew } from "../core/tell.js";

const WAIT_STEP = 200; // milliseconds
const ASK_AGAIN = 1000; // milliseconds

// A scan can replace the state during the wait, so the answer goes into the newest one.
const renew = async (action) => {
  const update = await api("window/update", { Do: action });
  app.state.window.update = update;
  tellNew();
  return update;
};
export async function getNew() {
  const update = app.state.window.update;
  if (!update.byHand) {
    app.state.window.update = { ...update, step: "loading" };
    tellNew();
  }
  try {
    await renew("get");
  } catch (error) {
    app.state.window.update = update;
    tellNew();
    toast(srv(error.message), { bad: true });
  }
}
const isWriting = () => !!app.compose || app.outgoing > 0;
const isMoving = () => queuing() || app.busy || app.scanning;
// The question for a restart comes one time for each opening of the window, and never over another message.
let question = null;
let askTimer = 0;
const isAsking = () => !toastBox.hidden && toastBox.contains(question);
export function askRestart() {
  clearTimeout(askTimer);
  const { step, version } = app.state?.window?.update ?? {};
  if (step !== "ready" || question || app.restarting || document.hidden) return;
  if (isWriting() || !toastBox.hidden) {
    askTimer = setTimeout(askRestart, ASK_AGAIN);
    return;
  }
  toast(tr("update-ready", { version }), { stay: true, act: [tr("restart"), restart] });
  question = toastBox.querySelector(".said");
}
document.addEventListener("visibilitychange", () => {
  if (document.hidden && !isAsking()) question = null;
  askRestart();
});
// Nothing gets lost: the restart waits for an open mail and for moves in the queue. A second click takes it back.
export async function restart() {
  app.restarting = !app.restarting;
  tellNew();
  if (!app.restarting) return toast(tr("update-stopped"));
  if (isWriting()) toast(tr("update-wait"));
  while (app.restarting && (isWriting() || isMoving())) {
    if (!isWriting() && app.queue.length) await drain();
    else await sleep(WAIT_STEP);
  }
  if (!app.restarting) return;
  toast(tr("update-restart"), { stay: true });
  try {
    await renew("restart");
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
  app.restarting = false;
  tellNew();
}
export function renderMe(size) {
  const face = (id) => (id ? avatar(accName(id), accName(id)) : el("span", { class: "av c-violet" }, icon("inbox")));
  const pick = select({
    label: tr("account"),
    cls: "who",
    value: app.account,
    mark: face(app.account),
    onchange: (id) => {
      app.account = id;
      showPage();
    },
    options: [
      ...[0, ...app.state.accounts.map((account) => account.id)].map((id) => ({
        value: id,
        text: accName(id),
        side: size(id),
        mark: face(id),
      })),
      {
        value: "add",
        text: tr("add-account"),
        line: true,
        mark: el("span", { class: "av c-grey" }, icon("plus")),
        action: () => {
          location.hash = "settings%2Faccounts";
        },
      },
    ],
  });
  info.textContent = app.account
    ? (app.state.accounts.find((account) => account.id === app.account)?.username ?? "")
    : app.state.accounts.map((account) => account.name).join(", ");
  pick.querySelector(".name").after(info);
  tellFresh();
  $("#me").replaceChildren(...[pick, tool("settings/accounts", "accounts", "settings")].filter(Boolean));
}
export const tool = (to, mark, tip, text) =>
  el(
    "a",
    {
      class: text ? "tool" : "ib",
      href: "#" + encodeURIComponent(to),
      "aria-label": tr(tip),
      "data-tip": text ? null : tr(tip),
      "aria-current": parse().h.split("/")[0] === to.split("/")[0] ? "page" : null,
    },
    icon(mark),
    text && el("span", {}, tr(tip)),
  );
