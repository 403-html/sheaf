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
  const ready = Object.keys(app.state.prefs).some((key) => key.startsWith("shelf:"));
  const line = option(
    tr("same-file"),
    toggle(
      ready && app.state.prefs.file === "1",
      tr("same-file"),
      (value) => {
        pref("file", value ? "1" : "");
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
const accountRow = (account) =>
  el(
    "button",
    {
      type: "button",
      class: "line account",
      "aria-current": app.maker?.box === account.id ? "true" : null,
      onclick: () => openAccount(account.id),
    },
    avatar(account.name, account.name),
    el(
      "div",
      { class: "cut" },
      el("div", { class: "cut" }, account.name),
      el("div", { class: "cut dim" }, account.username),
      health(account),
    ),
    el("div", { class: "end" }, el("span", { class: "dim num" }, num(mailCount(account.id))), icon("go")),
  );
// One account in the right panel. 0 is a new account.
export async function openAccount(id, quiet) {
  if (app.compose && quiet) return;
  beside();
  app.current = null;
  const mail = (app.maker = { box: id, folders: null, bad: "" });
  $("#read").dataset.stamp = "";
  page.renderRead();
  page.renderList();
  if (!id) return $("#read [name=fromAddr]")?.focus();
  // The folder list comes from the mail server, so it can take a moment.
  try {
    mail.folders = await api(`account/${id}/folders`);
  } catch (error) {
    mail.bad = srv(error.message);
  }
  if (app.maker === mail) renderFolders(mail);
}
