import { num, srv, tr } from "../base/l10n.js";
import { avatar, el, icon, iconBtn, note } from "../base/ui.js";
import { ask } from "../core/ask.js";
import { scroll } from "../core/frames.js";
import { mailCount } from "../core/groups.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { renderFolders, sendForm, signForm } from "./accountfolders.js";
import { AccountForm, SECURITY } from "./accountform.js";
import { health, option, section } from "./parts.js";

export const newAccount = () =>
  app.state.demo
    ? el("div", { class: "sheet" }, note("plus", tr("add-demo")))
    : (app.addForm ??= new AccountForm().form);
const shut = () => {
  app.maker = null;
  page.renderRead();
  page.renderList();
};
export function renderAccount() {
  const mail = app.maker;
  const account = app.state.accounts.find((one) => one.id === mail.box);
  const head = el(
    "div",
    { class: "bar" },
    el("h1", { class: "cut" }, tr(mail.box ? "account" : "add-account")),
    el("span", { class: "grow" }),
    iconBtn("close", tr("close"), shut),
  );
  if (!mail.box) return $("#read").replaceChildren(head, scroll(newAccount()));
  if (!account) return shut();
  const top = $("#read .scroll")?.scrollTop ?? 0;
  $("#read").replaceChildren(head, el("div", { class: "scroll" }, sheet(mail, account)));
  renderFolders(mail);
  $("#read .scroll").scrollTop = top;
}
function sheet(mail, account) {
  const save = async (path, body) => {
    let isOk = false;
    await run(path, body, () => {
      isOk = true;
      return tr("saved");
    });
    if (isOk && path === "account/sending") mail.sendForm = null; // the new one has the saved values
    if (app.maker === mail && (isOk || path === "account/name")) renderAccount();
  };
  // The same forms come back after a redraw, so typed text stays.
  mail.sendForm ??= sendForm(account, save);
  mail.signForm ??= signForm(account);
  return el(
    "div",
    { class: "sheet" },
    face(account),
    account.lastError && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, srv(account.lastError))),
    section(
      tr("general"),
      option(tr("name"), nameField(account, save), tr("name-about")),
      option(tr("type"), el("span", { class: "dim" }, tr(account.kind === "work" ? "work" : "private"))),
    ),
    section(tr("sending"), mail.sendForm),
    section(tr("signature"), mail.signForm),
    section(tr("folders"), el("div", { id: "boxes" })),
    section(tr("incoming"), serverFacts(account)),
    section(
      tr("account-remove"),
      option(
        tr("account-remove-title"),
        el("button", { type: "button", class: "textbtn", onclick: () => remove(account) }, tr("remove")),
        tr("account-remove-about"),
      ),
    ),
  );
}
const face = (account) =>
  el(
    "div",
    { class: "face" },
    avatar(account.name, account.name),
    el(
      "div",
      { class: "cut" },
      el("h2", { class: "cut" }, account.name),
      el("div", { class: "cut dim" }, account.username),
      !account.lastError && health(account),
    ),
    el(
      "div",
      { class: "count2" },
      el("b", { class: "num" }, num(mailCount(account.id))),
      el("span", { class: "dim" }, tr("account-unread", { n: mailCount(account.id, "unread") })),
    ),
  );
const nameField = (account, save) =>
  el("input", {
    class: "field",
    value: account.name,
    maxlength: 30,
    "aria-label": tr("name"),
    autocomplete: "off",
    onkeydown: (event) => {
      if (event.key === "Enter") event.target.blur();
    },
    onchange: (event) => {
      const typed = event.target.value.trim();
      if (typed && typed !== account.name) save("account/name", { ID: account.id, Name: typed });
      else event.target.value = account.name;
    },
  });
function serverFacts(account) {
  const fact = (key, value) => [el("dt", {}, tr(key)), el("dd", {}, value)];
  return el(
    "dl",
    { class: "facts2" },
    fact("server", account.host),
    fact("port", String(account.port)),
    fact("security", SECURITY[account.security] ?? account.security),
    fact("user", account.username),
  );
}
async function remove(account) {
  const text = app.state.accounts.length === 1 ? "account-remove-last-ask" : "account-remove-ask";
  const isSure = await ask({
    title: tr("account-remove"),
    body: [el("div", {}, tr(text, { name: account.name }))],
    yes: tr("account-remove"),
    danger: true,
  });
  if (!isSure) return;
  shut();
  run("account/remove", { ID: account.id }, () => tr("removed"));
}
