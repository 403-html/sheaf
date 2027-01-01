import { pageOf, when } from "../base/format.js";
import { LANGS, srv, tr } from "../base/l10n.js";
import { choice, el, icon, select, tabs, toast, toggle } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { bar, scroll } from "../core/frames.js";
import { MENU, groupName, off, ruleOf } from "../core/groups.js";
import { look, pref } from "../core/look.js";
import { applyLook } from "../core/panes.js";
import { parse } from "../core/route.js";
import { run } from "../core/run.js";
import { app, page } from "../core/state.js";
import { accounts, openAccount } from "./accounts.js";
import { option, section } from "./parts.js";
import { transfer } from "./transfer.js";

const TABS = {
  accounts: () => accounts(),
  layout: () => layout(),
  language: () => language(),
  transfer: () => transfer(),
};
export function settings(tab) {
  if (!(tab in TABS)) tab = "accounts";
  return [
    bar(
      tr("settings"),
      tab === "accounts" &&
        app.state.accounts.length > 0 &&
        el("button", { type: "button", class: "btn", onclick: () => openAccount(0) }, icon("plus"), tr("add-account")),
    ),
    tabs(
      tr("settings"),
      Object.keys(TABS).map((k) => [`settings/${k}`, tr("tab-" + k), k === tab]),
    ),
    scroll(TABS[tab]()),
  ];
}
function layout() {
  const now = look();
  const set = (key) => (v) => {
    pref("look", JSON.stringify({ ...look(), [key]: v }));
    applyLook();
    page.render();
    document.querySelector(`#list [data-key="${key}"] [data-value="${v}"]`)?.focus();
  };
  const pick = (key, values, about) => {
    const c = choice(
      tr(key),
      now[key],
      values.map((v) => [v, tr(`${key}-${v}`)]),
      set(key),
    );
    c.dataset.key = key;
    return option(tr(key), c, about);
  };
  const pages = [
    [pageOf(GROUP.PATTERNS), groupName(GROUP.PATTERNS)],
    [pageOf(GROUP.PEOPLE), groupName(GROUP.PEOPLE)],
    ["inbox", tr("whole-inbox")],
    ["unread", tr("unread")],
  ];
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("look"),
      pick("theme", ["dark", "light", "system"]),
      pick("density", ["normal", "compact"]),
      pick("size", ["normal", "large"]),
    ),
    section(
      tr("menu-lines"),
      ...MENU().map(([line, mark, text]) => {
        const row = option(
          el("span", { class: "with" }, icon(mark), text),
          toggle(
            !off(line),
            text,
            (on) => {
              set("off")(on ? look().off.filter((x) => x !== line) : [...look().off, line]);
              document.querySelector(`#list [data-line="${line}"]`)?.focus();
            },
            { "data-line": line },
          ),
          line === "folders" ? tr("tree-about") : null,
        );
        if (line === "starred") {
          row.classList.add("many");
          row.append(...stars());
        }
        return row;
      }),
    ),
    section(
      tr("reading"),
      pick("reader", ["beside", "full"]),
      option(
        tr("quick"),
        toggle(
          now.quick,
          tr("quick"),
          (on) => {
            set("quick")(on);
            document.querySelector('#list [data-word="quick"]')?.focus();
          },
          { "data-word": "quick" },
        ),
        tr("quick-about"),
      ),
      option(
        tr("ask-spam"),
        toggle(
          now.ask,
          tr("ask-spam"),
          (on) => {
            set("ask")(on);
            document.querySelector('#list [data-word="ask"]')?.focus();
          },
          { "data-word": "ask" },
        ),
        tr("ask-spam-about"),
      ),
      option(
        tr("start"),
        select({
          label: tr("start"),
          value: now.start,
          options: pages.map(([value, text]) => ({ value, text })),
          onchange: set("start"),
        }),
      ),
    ),
    app.state.window &&
      section(
        tr("window"),
        app.state.window.canStart &&
          option(
            tr("window-start"),
            toggle(app.state.window.start, tr("window-start"), startSwitch, { "data-word": "window-start" }),
            tr("window-start-about"),
          ),
        option(
          tr("window-keep"),
          toggle(
            app.state.prefs.keep === "1",
            tr("window-keep"),
            (on) => {
              pref("keep", on ? "1" : "");
              page.render();
              document.querySelector('#list [data-word="window-keep"]')?.focus();
            },
            { "data-word": "window-keep" },
          ),
          tr("window-keep-about"),
        ),
      ),
    app.state.window?.update &&
      section(
        tr("updates"),
        option(
          tr("update-auto"),
          toggle(app.state.prefs.update === "1", tr("update-auto"), updateSwitch, {
            "data-word": "update",
            disabled: app.state.window.update.byHand,
          }),
          [
            el("div", {}, tr(app.state.window.update.byHand ? "update-by-hand" : "update-about")),
            el("div", {}, tr("update-now", { version: app.state.window.update.now })),
          ],
        ),
      ),
    section(
      tr("safety"),
      option(tr("sites"), toggle(app.state.sites.on, tr("sites"), sitesSwitch, { "data-word": "sites" }), sitesAbout()),
    ),
    section(
      tr("keyboard"),
      option(
        tr("shortcuts"),
        el(
          "button",
          { type: "button", class: "btn quiet", onclick: page.showKeys },
          el("kbd", {}, "?"),
          " ",
          tr("show"),
        ),
      ),
    ),
  );
}
async function startSwitch(on) {
  try {
    await api("window/start", { On: on });
    app.state.window.start = on;
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
  page.renderList();
  document.querySelector('#list [data-word="window-start"]')?.focus();
}
// The switch also starts the download of a version that waits.
async function updateSwitch(on) {
  app.state.prefs.update = on ? "1" : "";
  page.renderList();
  document.querySelector('#list [data-word="update"]')?.focus();
  try {
    await api("pref", { Name: "update", Value: app.state.prefs.update });
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  if (on && app.state.window.update.step === "new") page.getNew();
}
// The list of dangerous websites comes to this computer. Links are never sent anywhere.
async function sitesSwitch(on) {
  app.state.sites = { ...app.state.sites, on, wait: on };
  page.renderList();
  try {
    app.state.sites = await api("sites", { On: on });
  } catch (e) {
    app.state.sites = { ...app.state.sites, on: !on, wait: false };
    toast(srv(e.message), { bad: true });
  }
  if (parse().kind === "settings") {
    page.renderList();
    document.querySelector('#list [data-word="sites"]')?.focus();
  }
}
function sitesAbout() {
  const s = app.state.sites;
  return [
    el("div", {}, tr("sites-about")),
    s.on &&
      (s.wait
        ? el("div", {}, tr("sites-wait"))
        : s.lists.map((l) =>
            el(
              "div",
              {},
              l.name,
              ": ",
              l.count > 0 && tr("sites-now", { n: l.count, when: when(l.at) }),
              l.error && " " + tr("sites-old"),
            ),
          )),
  ];
}
// The two switches for stars are in the row of "Starred".
function stars() {
  const keep = ruleOf("Starred");
  const sub = (key, on, change) =>
    el(
      "div",
      { class: "sub" },
      el("div", {}, el("div", {}, tr(`stars-${key}`)), el("div", { class: "dim" }, tr(`stars-${key}-about`))),
      toggle(
        on,
        tr(`stars-${key}`),
        async (v) => {
          await change(v);
          document.querySelector(`#list [data-word="stars-${key}"]`)?.focus();
        },
        { "data-word": `stars-${key}` },
      ),
    );
  return [
    sub("new", look().stars, (on) => {
      pref("look", JSON.stringify({ ...look(), stars: on }));
      page.render();
    }),
    sub("keep", !keep.off, (on) => run("builtin", { Name: "Starred", off: !on, also: [], except: [] }, () => "")),
  ];
}
function language() {
  const set = async (v) => {
    pref("lang", v);
    await page.applyLang();
    page.render();
    document.querySelector(`#list [data-value="${v}"]`)?.focus();
  };
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("language"),
      option(
        tr("language"),
        choice(tr("language"), app.state.prefs.lang ?? "", [["", tr("language-auto")], ...Object.entries(LANGS)], set),
        tr("language-about"),
      ),
    ),
  );
}
