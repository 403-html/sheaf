import { sleep } from "./base/format.js";
import { setLang, srv, tr } from "./base/l10n.js";
import { el, icon, iconBtn, skeleton, toast } from "./base/ui.js";
import { GROUP } from "./base/values.js";
import { forward, has, leaveCompose, reply, saveDraft, send, showSave, similar, write } from "./compose/compose.js";
import { composeView } from "./compose/composeview.js";
import { api } from "./core/api.js";
import { archive, toSpam, trash } from "./core/decide.js";
import { unsafeMail } from "./core/links.js";
import { go, loadMails, refresh } from "./core/load.js";
import { home } from "./core/look.js";
import { flag, flagsOf, nextStar } from "./core/marks.js";
import { cut, split } from "./core/panes.js";
import { catchUp, loadState, queuing, stepsOf, timer } from "./core/queue.js";
import { parse, q, seeking } from "./core/route.js";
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
      const t = await api("progress");
      if (app.busy && t) tell(t);
    } catch {}
}, 400);
// A closed page still sends what waits. The browser drops a very long list, so the page asks first.
addEventListener("beforeunload", (e) => {
  if (app.queue.length && JSON.stringify(stepsOf(app.queue)).length > 60000) e.preventDefault();
});
addEventListener("pagehide", () => {
  for (const q of flagsOf(app.marks))
    fetch("api/flag", {
      method: "POST",
      keepalive: true,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(q),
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
addEventListener("beforeunload", (e) => {
  if (app.compose && has(app.compose)) e.preventDefault();
});
addEventListener("hashchange", (e) => {
  const old = new URL(e.oldURL).hash.slice(1);
  const from = old || encodeURIComponent(home());
  const was = decodeURIComponent(old).startsWith("key/");
  const to = parse();
  if (to.kind === "key" && !was) {
    app.cameFrom = from;
    app.leftAt = { from, key: to.arg, at: $("#list .table")?.place?.() ?? 0 };
  }
  app.backAt = was && app.leftAt?.from === (location.hash.slice(1) || encodeURIComponent(home())) ? app.leftAt : null;
  if (app.state) go();
}); // the first load shows the right page itself
addEventListener("keydown", (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && app.compose) {
    e.preventDefault();
    return send();
  }
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "s" && app.compose) {
    e.preventDefault();
    return document.querySelector("dialog.box") ? null : saveDraft();
  }
  if (document.querySelector("dialog.box")) return;
  if (
    (e.ctrlKey || e.metaKey) &&
    e.key === "p" &&
    !app.compose?.alone &&
    app.current?.body &&
    !unsafeMail(app.current)
  ) {
    e.preventDefault();
    return printMail();
  }
  if (e.key === "Escape") {
    if (!hintBox.hidden) return hintDone();
    if (app.compose && e.target.closest?.("#draft form")) return e.target.blur();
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
    if (e.target.id === "q") {
      e.target.value = "";
      app.query = app.seek = "";
      e.target.blur();
      go();
    } else if (app.current) {
      page.close();
      page.renderList();
    } else if (selected.size || chosen.size) {
      selected.clear();
      chosen.clear();
      page.renderList();
    } else if (app.query) {
      q.value = "";
      page.search();
    }
    return;
  }
  if ($("#keys")) return;
  if (e.ctrlKey || e.metaKey || e.altKey || e.target.matches("input:not(.tick), textarea")) return;
  const groups = seeking() === "groups"; // no mails on the page, so no key acts on one
  const at = groups && !app.current ? undefined : app.mails.items[app.cursor];
  const ids = selected.size ? [...selected] : at ? [at.id] : [];
  const spam = at?.group === GROUP.SPAM;
  const move = (d) => {
    const i = Math.max(0, Math.min(app.mails.items.length - 1, app.cursor + d));
    if (!app.mails.items.length || groups) return;
    app.cursor = i;
    app.current ? page.open(app.mails.items[i]) : page.renderList();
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
    o: () => at && page.open(at),
    x: () => {
      if (at) {
        selected.has(at.id) ? selected.delete(at.id) : selected.add(at.id);
        page.renderList();
      }
    },
    e: () => ids.length && !spam && at?.group !== GROUP.OTHER && archive(ids),
    "#": () => ids.length && !spam && at?.group !== GROUP.OTHER && trash(ids),
    "!": () => ids.length && !spam && at?.group !== GROUP.OTHER && toSpam(ids),
    s: () => {
      const ms = app.mails.items.filter((m) => ids.includes(m.id));
      const on = at && !spam && ms.length ? nextStar(ms) : null;
      if (on !== null) flag(ids, false, on);
    },
    u: () => at && !spam && flag(ids, true, !at.seen),
  };
  if (e.key === "?") {
    e.preventDefault();
    return showKeys();
  }
  if (keys[e.key]) {
    e.preventDefault();
    keys[e.key]();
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
  const d = el(
    "dialog",
    {
      id: "keys",
      "aria-label": tr("shortcuts"),
      onclose: () => d.remove(),
      onclick: (e) => {
        if (e.target === d) d.close();
      },
    },
    el(
      "div",
      { class: "bar" },
      el("h1", {}, tr("shortcuts")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => d.close()),
    ),
    el(
      "div",
      { class: "keys" },
      KEYS.map(([k, t]) => el("div", {}, el("kbd", {}, k), el("span", {}, tr(t)))),
    ),
  );
  document.body.append(d);
  d.showModal();
}
$("#find").prepend(icon("search"));
wipe.addEventListener("pointerdown", (e) => e.preventDefault());
$("#find").append(wipe, el("kbd", { class: "slash", "aria-hidden": "true" }, "/"));
$("#list").replaceChildren(skeleton());
try {
  await page.refresh();
  await catchUp();
  page.scan(true);
} catch (e) {
  toast(srv(e.message), { bad: true });
}
setInterval(
  () => {
    if (!app.busy && !queuing()) page.scan(true);
  },
  5 * 60 * 1000,
);
for (let n = -1; ;) {
  try {
    const now = await api("news?since=" + n);
    if (n >= 0 && now !== n) {
      await sleep(1500);
      page.scan("again");
    }
    n = now;
  } catch {
    await sleep(30000);
  }
}
