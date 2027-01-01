import { sleep } from "./base/format.js";
import { setLang, srv, tr } from "./base/l10n.js";
import { el, icon, iconBtn, skeleton, toast } from "./base/ui.js";
import { GROUP } from "./base/values.js";
import { forward, has, leaveCompose, reply, saveDraft, send, showSave, similar, write } from "./compose/compose.js";
import { composeView } from "./compose/composeview.js";
import { api } from "./core/api.js";
import { archive, toSpam, trash } from "./core/decide.js";
import { unsafeMail } from "./core/links.js";
import { showPage, loadMails, refresh } from "./core/load.js";
import { home } from "./core/look.js";
import { flag, flagsOf, nextStar } from "./core/marks.js";
import { cut, split } from "./core/panes.js";
import { catchUp, loadState, queuing, stepsOf, timer } from "./core/queue.js";
import { parse, searchBox, seeking } from "./core/route.js";
import { undo } from "./core/run.js";
import { scan } from "./core/scan.js";
import { $, app, chosen, page, selected } from "./core/state.js";
import { tell } from "./core/tell.js";
import { hintBox, hintDone, placeHint } from "./frame/hints.js";
import { address, mailMenu, rowMenu } from "./frame/menus.js";
import { renderSide, renderTop } from "./frame/side.js";
import { getNew, renderMe, restart } from "./frame/status.js";
import { render, renderList } from "./list/list.js";
import { bulk } from "./list/tables.js";
import { printMail } from "./reader/mailhead.js";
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
addEventListener("keydown", (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && app.compose) {
    event.preventDefault();
    return send();
  }
  if (
    (event.ctrlKey || event.metaKey) &&
    !event.shiftKey &&
    !event.altKey &&
    event.key.toLowerCase() === "s" &&
    app.compose
  ) {
    event.preventDefault();
    return document.querySelector("dialog.box") ? null : saveDraft();
  }
  if (document.querySelector("dialog.box")) return;
  if (
    (event.ctrlKey || event.metaKey) &&
    event.key === "p" &&
    !app.compose?.alone &&
    app.current?.body &&
    !unsafeMail(app.current)
  ) {
    event.preventDefault();
    return printMail();
  }
  if (event.key === "Escape") {
    if (!hintBox.hidden) return hintDone();
    if (app.compose && event.target.closest?.("#draft form")) return event.target.blur();
    if (app.maker && !app.compose?.alone) {
      app.maker = null;
      page.renderRead();
      return page.renderList();
    }
    if (app.compose && app.current && !app.compose.alone) {
      page.close();
      return page.renderList();
    }
    if (app.compose)
      return page.leaveCompose().then((ok) => {
        if (ok) {
          page.renderList();
          page.renderRead();
        }
      });
    if (event.target.id === "q") {
      event.target.value = "";
      app.query = app.seek = "";
      event.target.blur();
      showPage();
    } else if (app.current) {
      page.close();
      page.renderList();
    } else if (selected.size || chosen.size) {
      selected.clear();
      chosen.clear();
      page.renderList();
    } else if (app.query) {
      searchBox.value = "";
      page.search();
    }
    return;
  }
  if ($("#keys")) return;
  if (event.ctrlKey || event.metaKey || event.altKey || event.target.matches("input:not(.tick), textarea")) return;
  const groups = seeking() === "groups"; // no mails on the page, so no key acts on one
  const mail = groups && !app.current ? undefined : app.mails.items[app.cursor];
  const ids = selected.size ? [...selected] : [mail?.id].filter(Boolean);
  const spam = mail?.group === GROUP.SPAM;
  const move = (direction) => {
    const i = Math.max(0, Math.min(app.mails.items.length - 1, app.cursor + direction));
    if (!app.mails.items.length || groups) return;
    app.cursor = i;
    if (app.current) page.open(app.mails.items[i]);
    else page.renderList();
    $("#list .table")?.show?.(app.cursor);
  };
  const keys = {
    "/": () => $("#q").focus(),
    j: () => move(1),
    k: () => move(-1),
    ".": () => page.scan(),
    c: () => page.write(),
    r: () => page.reply(false),
    a: () => page.reply(true),
    f: () => page.forward(),
    p: () => printMail(),
    o: () => mail && page.open(mail),
    x: () => {
      if (mail) {
        if (!selected.delete(mail.id)) selected.add(mail.id);
        page.renderList();
      }
    },
    e: () => ids.length && !spam && mail?.group !== GROUP.OTHER && archive(ids),
    "#": () => ids.length && !spam && mail?.group !== GROUP.OTHER && trash(ids),
    "!": () => ids.length && !spam && mail?.group !== GROUP.OTHER && toSpam(ids),
    s: () => {
      const mails = app.mails.items.filter((other) => ids.includes(other.id));
      const next = mail && !spam && mails.length ? nextStar(mails) : null;
      if (next !== null) flag(ids, false, next);
    },
    u: () => mail && !spam && flag(ids, true, !mail.seen),
  };
  if (event.key === "?") {
    event.preventDefault();
    return showKeys();
  }
  if (keys[event.key]) {
    event.preventDefault();
    keys[event.key]();
  }
});
// All shortcuts on one sheet. "?" opens it.
const KEYS = [
  ["/", "search"],
  ["j", "key-next"],
  ["k", "key-prev"],
  ["o", "key-open"],
  ["Esc", "close"],
  ["x", "select"],
  ["s", "star"],
  ["u", "key-read"],
  ["e", "archive"],
  ["!", "group-spam"],
  ["#", "delete"],
  ["c", "write"],
  ["r", "reply"],
  ["a", "reply-all"],
  ["f", "forward"],
  ["p", "print"],
  ["Ctrl + S", "leave-save"],
  [".", "scan"],
  ["?", "shortcuts"],
];
export function showKeys() {
  if ($("#keys")) return;
  const dialog = el(
    "dialog",
    {
      id: "keys",
      "aria-label": tr("shortcuts"),
      onclose: () => dialog.remove(),
      onclick: (event) => {
        if (event.target === dialog) dialog.close();
      },
    },
    el(
      "div",
      { class: "bar" },
      el("h1", {}, tr("shortcuts")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => dialog.close()),
    ),
    el(
      "div",
      { class: "keys" },
      KEYS.map(([key, text]) => el("div", {}, el("kbd", {}, key), el("span", {}, tr(text)))),
    ),
  );
  document.body.append(dialog);
  dialog.showModal();
}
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
