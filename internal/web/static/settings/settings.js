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
export function settings(wanted) {
  const tab = wanted in TABS ? wanted : "accounts";
  return [
    bar(
      tr("settings"),
      tab === "accounts" &&
        app.state.accounts.length > 0 &&
        el("button", { type: "button", class: "btn", onclick: () => openAccount(0) }, icon("plus"), tr("add-account")),
    ),
    tabs(
      tr("settings"),
      Object.keys(TABS).map((key) => [`settings/${key}`, tr("tab-" + key), key === tab]),
    ),
    scroll(TABS[tab]()),
  ];
}
function layout() {
  const now = look();
  const set = (key) => (value) => {
    pref("look", JSON.stringify({ ...look(), [key]: value }));
    applyLook();
    page.render();
    document.querySelector(`#list [data-key="${key}"] [data-value="${value}"]`)?.focus();
  };
  const pick = (key, values, about) => {
    const control = choice(
      tr(key),
      now[key],
      values.map((value) => [value, tr(`${key}-${value}`)]),
      set(key),
    );
    control.dataset.key = key;
    return option(tr(key), control, about);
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
            (isOn) => {
              set("off")(isOn ? look().off.filter((other) => other !== line) : [...look().off, line]);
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
          (isOn) => {
            set("quick")(isOn);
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
          (isOn) => {
            set("ask")(isOn);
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
            (isOn) => {
              pref("keep", isOn ? "1" : "");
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
async function startSwitch(isOn) {
  try {
    await api("window/start", { On: isOn });
    app.state.window.start = isOn;
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
  page.renderList();
  document.querySelector('#list [data-word="window-start"]')?.focus();
}
// The switch also starts the download of a version that waits.
async function updateSwitch(isOn) {
  app.state.prefs.update = isOn ? "1" : "";
  page.renderList();
  document.querySelector('#list [data-word="update"]')?.focus();
  try {
    await api("pref", { Name: "update", Value: app.state.prefs.update });
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  if (isOn && app.state.window.update.step === "new") page.getNew();
}
// The list of dangerous websites comes to this computer. Links are never sent anywhere.
async function sitesSwitch(isOn) {
  app.state.sites = { ...app.state.sites, on: isOn, wait: isOn };
  page.renderList();
  try {
    app.state.sites = await api("sites", { On: isOn });
  } catch (error) {
    app.state.sites = { ...app.state.sites, on: !isOn, wait: false };
    toast(srv(error.message), { bad: true });
  }
  if (parse().kind === "settings") {
    page.renderList();
    document.querySelector('#list [data-word="sites"]')?.focus();
  }
}
function sitesAbout() {
  const sites = app.state.sites;
  return [
    el("div", {}, tr("sites-about")),
    sites.on &&
      (sites.wait
        ? el("div", {}, tr("sites-wait"))
        : sites.lists.map((siteList) =>
            el(
              "div",
              {},
              siteList.name,
              ": ",
              siteList.count > 0 && tr("sites-now", { n: siteList.count, when: when(siteList.at) }),
              siteList.error && " " + tr("sites-old"),
            ),
          )),
  ];
}
// The two switches for stars are in the row of "Starred".
function stars() {
  const keep = ruleOf("Starred");
  const sub = (key, isOn, change) =>
    el(
      "div",
      { class: "sub" },
      el("div", {}, el("div", {}, tr(`stars-${key}`)), el("div", { class: "dim" }, tr(`stars-${key}-about`))),
      toggle(
        isOn,
        tr(`stars-${key}`),
        async (value) => {
          await change(value);
          document.querySelector(`#list [data-word="stars-${key}"]`)?.focus();
        },
        { "data-word": `stars-${key}` },
      ),
    );
  return [
    sub("new", look().stars, (isOn) => {
      pref("look", JSON.stringify({ ...look(), stars: isOn }));
      page.render();
    }),
    sub("keep", !keep.off, (isOn) => run("builtin", { Name: "Starred", off: !isOn, also: [], except: [] }, () => "")),
  ];
}
function language() {
  const set = async (value) => {
    pref("lang", value);
    await page.applyLang();
    page.render();
    document.querySelector(`#list [data-value="${value}"]`)?.focus();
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
