import { sleep } from "./base/format.js";
import { setLang, srv, tr } from "./base/l10n.js";
import { el, icon, skeleton, toast } from "./base/ui.js";
import { forward, has, leaveCompose, reply, showSave, similar, write } from "./compose/compose.js";
import { composeView } from "./compose/composeview.js";
import { api } from "./core/api.js";
import { showPage, loadMails, refresh } from "./core/load.js";
import { home } from "./core/look.js";
import { flagsOf } from "./core/marks.js";
import { cut, split } from "./core/panes.js";
import { catchUp, loadState, queuing, stepsOf, timer } from "./core/queue.js";
import { parse } from "./core/route.js";
import { undo } from "./core/run.js";
import { scan } from "./core/scan.js";
import { $, app, page } from "./core/state.js";
import { tell } from "./core/tell.js";
import { placeHint } from "./frame/hints.js";
import { address, mailMenu, rowMenu } from "./frame/menus.js";
import { renderSide, renderTop } from "./frame/side.js";
import { getNew, renderMe, restart } from "./frame/status.js";
import { showKeys } from "./keys.js";
import { render, renderList } from "./list/list.js";
import { bulk } from "./list/tables.js";
import { open, visit } from "./reader/open.js";
import { renderRead } from "./reader/reader.js";
import { editGroup, groupItems } from "./rules/groupedit.js";
import { log } from "./rules/log.js";
import { close, renderMaker } from "./rules/maker.js";
import { focusGrip } from "./rules/order.js";
import { rules } from "./rules/rules.js";
import { shelveAll } from "./rules/shelve.js";
import { search } from "./search/offer.js";
import { wipe } from "./search/search.js";
import { openAccount } from "./settings/accounts.js";
import { renderAccount } from "./settings/accountview.js";
import { settings } from "./settings/settings.js";

// All in milliseconds.
const PROGRESS_EVERY = 400;
const SCAN_EVERY = 300000;
const NEWS_WAIT = 1500; // more mails often come together
const RETRY_WAIT = 30000;
const LONGEST_BEACON = 60000; // letters that the browser still sends from a closed page

Object.assign(page, {
  renderList,
  renderRead,
  renderSide,
  renderTop,
  renderMe,
  render,
  refresh,
  write,
  reply,
  forward,
  similar,
  leaveCompose,
  showSave,
  composeView,
  open,
  visit,
  editGroup,
  groupItems,
  close,
  renderMaker,
  rules,
  log,
  focusGrip,
  shelveAll,
  search,
  openAccount,
  renderAccount,
  settings,
  showKeys,
  restart,
  getNew,
  placeHint,
  address,
  mailMenu,
  rowMenu,
  bulk,
  applyLang,
  loadMails,
  undo,
  scan,
  loadState,
});

export async function applyLang() {
  await setLang(app.state.prefs.lang);
  $("#q").placeholder = tr("search");
  $("#q").setAttribute("aria-label", tr("search"));
  wipe.setAttribute("aria-label", tr("search-clear"));
  wipe.dataset.tip = tr("search-clear");
  for (const [id, text] of [
    ["side", "nav-mail"],
    ["list", "list"],
    ["read", "mail"],
    ["split", "split"],
    ["draft", "draft"],
    ["cut", "cut"],
  ])
    $("#" + id).setAttribute("aria-label", tr(text));
  page.placeHint.step = "";
  split.dataset.tip = tr("split-tip");
  cut.dataset.tip = tr("cut-tip");
  app.addForm = null;
  $("#read").dataset.stamp = $("#draft").dataset.stamp = "";
}
// Every action tells in the top bar how far it is.
setInterval(async () => {
  if (app.busy && !app.scanning)
    try {
      const progress = await api("progress");
      if (app.busy && progress) tell(progress);
    } catch {
      // Only the progress is missing. The action itself tells an error.
    }
}, PROGRESS_EVERY);
// A closed page still sends what waits. The browser drops a very long list, so the page asks first.
addEventListener("beforeunload", (event) => {
  if (app.queue.length && JSON.stringify(stepsOf(app.queue)).length > LONGEST_BEACON) event.preventDefault();
});
addEventListener("pagehide", () => {
  for (const change of flagsOf(app.marks))
    fetch("api/flag", {
      method: "POST",
      keepalive: true,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(change),
    }).catch(() => {});
  app.marks = new Map();
  if (!app.queue.length) return;
  fetch("api/batch", {
    method: "POST",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ steps: stepsOf(app.queue) }),
  }).catch(() => {});
  app.queue = [];
  clearTimeout(timer);
});
addEventListener("beforeunload", (event) => {
  if (app.compose && has(app.compose)) event.preventDefault();
});
addEventListener("hashchange", (event) => {
  const old = new URL(event.oldURL).hash.slice(1);
  const from = old || encodeURIComponent(home());
  const was = decodeURIComponent(old).startsWith("key/");
  const to = parse();
  if (to.kind === "key" && !was) {
    app.cameFrom = from;
    app.leftAt = { from, key: to.arg, at: $("#list .table")?.place?.() ?? 0 };
  }
  app.backAt = was && app.leftAt?.from === (location.hash.slice(1) || encodeURIComponent(home())) ? app.leftAt : null;
  if (app.state) showPage();
}); // the first load shows the right page itself
$("#find").prepend(icon("search"));
wipe.addEventListener("pointerdown", (event) => event.preventDefault());
$("#find").append(wipe, el("kbd", { class: "slash", "aria-hidden": "true" }, "/"));
$("#list").replaceChildren(skeleton());
try {
  await page.refresh();
  await catchUp();
  page.scan(true);
} catch (error) {
  toast(srv(error.message), { bad: true });
}
setInterval(() => {
  if (!app.busy && !queuing()) page.scan(true);
}, SCAN_EVERY);
for (let known = -1; ;) {
  try {
    const now = await api("news?since=" + known);
    if (known >= 0 && now !== known) {
      await sleep(NEWS_WAIT);
      page.scan("again");
    }
    known = now;
  } catch {
    await sleep(RETRY_WAIT);
  }
}
