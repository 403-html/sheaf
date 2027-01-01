import { num, srv, tr } from "../base/l10n.js";
import { avatar, el, icon, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { mailCount } from "../core/groups.js";
import { pref } from "../core/look.js";
import { beside } from "../core/panes.js";
import { $, app, page } from "../core/state.js";
import { renderFolders } from "./accountfolders.js";
import { newAccount } from "./accountview.js";
import { health, option, section } from "./parts.js";

// A part of the option above: it needs the folders first, so it is dim until "Set up" ran one time.
const fileOption = () => {
  const ready = Object.keys(app.state.prefs).some((k) => k.startsWith("shelf:"));
  const line = option(
    tr("same-file"),
    toggle(
      ready && app.state.prefs.file === "1",
      tr("same-file"),
      (v) => {
        pref("file", v ? "1" : "");
        page.renderList();
      },
      { disabled: !ready },
    ),
    tr(ready ? "same-file-about" : "same-file-first"),
  );
  line.classList.add("part");
  line.classList.toggle("shut", !ready);
  return line;
};
export const accounts = () =>
  app.state.accounts.length
    ? [
        ...app.state.accounts.map(accountRow),
        el(
          "div",
          { class: "sheet" },
          section(
            tr("folders"),
            option(
              tr("same"),
              el("button", { type: "button", class: "btn", onclick: () => page.shelveAll() }, tr("same-start")),
              tr("same-about"),
            ),
            fileOption(),
          ),
        ),
      ]
    : [el("div", { class: "cap" }, tr("add-account")), newAccount()];
const accountRow = (a) =>
  el(
    "button",
    {
      type: "button",
      class: "line account",
      "aria-current": app.maker?.box === a.id ? "true" : null,
      onclick: () => openAccount(a.id),
    },
    avatar(a.name, a.name),
    el(
      "div",
      { class: "cut" },
      el("div", { class: "cut" }, a.name),
      el("div", { class: "cut dim" }, a.username),
      health(a),
    ),
    el("div", { class: "end" }, el("span", { class: "dim num" }, num(mailCount(a.id))), icon("go")),
  );
// One account in the right panel. 0 is a new account.
export async function openAccount(id, quiet) {
  if (app.compose && quiet) return;
  beside();
  app.current = null;
  const m = (app.maker = { box: id, folders: null, bad: "" });
  $("#read").dataset.stamp = "";
  page.renderRead();
  page.renderList();
  if (!id) return $("#read [name=fromAddr]")?.focus();
  // The folder list comes from the mail server, so it can take a moment.
  try {
    m.folders = await api(`account/${id}/folders`);
  } catch (e) {
    m.bad = srv(e.message);
  }
  if (app.maker === m) renderFolders(m);
}
