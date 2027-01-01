import { PORT } from "../base/values.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, menu, select, skeleton, toast, toggle } from "../base/ui.js";
import { stuck } from "../core/groups.js";
import { savePref } from "../core/look.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { SECURITY } from "./accountform.js";
import { option } from "./parts.js";

// What each folder is for. The page asks by task, not by folder.
export function renderFolders(mail) {
  const box = $("#boxes");
  const folders = mail.folders;
  if (!box) return;
  if (!folders)
    return box.replaceChildren(
      mail.bad ? el("div", { class: "line option" }, el("span", { class: "dim" }, mail.bad)) : skeleton(2),
    );
  const account = app.state.accounts.find((one) => one.id === mail.box);
  const save = (change) => saveFolders(mail, change);
  const isOpen = box.querySelector("details")?.open;
  const free = freeFolders(account, folders);
  box.replaceChildren(
    archivePick(folders, free, save),
    option(tr("folder-spam"), spamPick(folders, free, save), tr("folder-spam-about")),
    ...ruleSwitches(account, folders, { isOpen, save }),
  );
}
// The page shows the change at once, and takes it back if the save fails.
async function saveFolders(mail, change) {
  const folders = mail.folders;
  let isOk = false;
  mail.folders = { ...folders, ...change };
  renderFolders(mail);
  await run("account/folders", mail.folders, () => {
    isOk = true;
    return tr("saved");
  });
  if (isOk) return page.scan(true);
  mail.folders = folders;
  if (app.maker === mail) renderFolders(mail);
}
// The folders that can be the archive or a spam folder.
function freeFolders(account, folders) {
  const roles = new Map(account.folders.map((folder) => [folder.name, folder.role]));
  const isFree = (name) => name.toUpperCase() !== "INBOX" && !["sent", "drafts", "trash"].includes(roles.get(name));
  return folders.all.filter((name) => name === folders.archive || isFree(name));
}
const archivePick = (folders, free, save) =>
  option(
    tr("folder-archive"),
    select({
      label: tr("folder-archive"),
      value: folders.archive,
      options: [
        { value: "", text: tr("folder-auto") },
        ...free.filter((name) => !folders.spam.includes(name)).map((name) => ({ value: name, text: name })),
      ],
      onchange: (value) => save({ archive: value }),
    }),
    tr("folder-archive-about"),
  );
function spamPick(folders, free, save) {
  const token = (name) =>
    el(
      "span",
      { class: "token" },
      name,
      el(
        "button",
        {
          type: "button",
          "aria-label": tr("remove-item", { item: name }),
          onclick: () => save({ spam: folders.spam.filter((other) => other !== name) }),
        },
        icon("close"),
      ),
    );
  const more = free
    .filter((name) => !folders.spam.includes(name) && name !== folders.archive)
    .map((name) => [name, "", () => save({ spam: [...folders.spam, name] })]);
  return el(
    "div",
    { class: "tokens" },
    folders.spam.map(token),
    el(
      "button",
      { type: "button", class: "plus", "aria-haspopup": "menu", onclick: (event) => menu(event.currentTarget, more) },
      icon("plus"),
      tr("add"),
    ),
  );
}
// The rules can skip a folder. Folders that the provider fills again and again have no switch.
function ruleSwitches(account, folders, { isOpen, save }) {
  const local = new Set(account.folders.filter((folder) => folder.local).map((folder) => folder.name));
  const mine = folders.all.filter(
    (name) => local.has(name) && !folders.spam.includes(name) && name !== folders.archive,
  );
  const fixed = mine.filter((name) => stuck(account, name));
  const sets = mine.filter((name) => !fixed.includes(name));
  const off = folders.rulesOff;
  const count = { n: sets.filter((name) => !off.includes(name)).length, total: sets.length };
  const line = (name) =>
    el(
      "div",
      { class: "line option slim" },
      el("span", { class: "cut" }, name),
      toggle(!off.includes(name), name, (isOn) =>
        save({ rulesOff: isOn ? off.filter((other) => other !== name) : [...off, name] }),
      ),
    );
  return [
    fixed.length > 0 && el("div", { class: "line option dim" }, tr("folder-stuck", { list: fixed.join(", ") })),
    sets.length > 0 &&
      el(
        "details",
        { class: "fold", open: isOpen || null },
        el(
          "summary",
          {},
          icon("go", "turn"),
          tr("folder-rules"),
          el("span", { class: "dim num" }, tr("folder-rules-on", count)),
        ),
        sets.map(line),
      ),
  ].filter(Boolean);
}
const sendField = (label, name, value, props = {}) =>
  el("label", {}, label, el("input", { class: "field", name, value, autocomplete: "off", ...props }));
export function sendForm(account, save) {
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const changed = () => {
    btn.disabled = false;
  };
  const more = outgoing(account, (security) => {
    form.smtpPort.value = security === "tls" ? PORT.SMTP_TLS : PORT.SMTP;
    changed();
  });
  const form = el(
    "form",
    {
      class: "sending",
      oninput: changed,
      onsubmit: (event) => {
        event.preventDefault();
        const values = Object.fromEntries(new FormData(form));
        save("account/sending", { id: account.id, ...values, smtpPort: Number(values.smtpPort) });
      },
    },
    el(
      "div",
      { class: "two" },
      sendField(tr("your-name"), "fromName", account.fromName),
      sendField(tr("your-address"), "fromAddr", account.fromAddr, { required: true }),
    ),
    more,
    btn,
  );
  const openFor = (event) => {
    if (more.contains(event.target)) more.open = true;
  };
  form.addEventListener("invalid", openFor, true);
  return form;
}
function outgoing(account, onchange) {
  const security = select({
    label: tr("security"),
    name: "smtpSecurity",
    value: account.smtpSecurity,
    onchange,
    options: Object.entries(SECURITY).map(([value, text]) => ({ value, text })),
  });
  const port = { type: "number", min: 1, max: 65535, required: true };
  return el(
    "details",
    { class: "fold" },
    el("summary", {}, icon("go", "turn"), tr("outgoing"), el("span", { class: "dim cut" }, account.smtpHost)),
    el(
      "div",
      { class: "three" },
      sendField(tr("server"), "smtpHost", account.smtpHost, { required: true }),
      el("div", { class: "lab" }, tr("security"), security),
      sendField(tr("port"), "smtpPort", account.smtpPort, port),
    ),
  );
}
export function signForm(account) {
  const key = "sign:" + account.id;
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const text = el("textarea", {
    class: "field",
    rows: 4,
    maxlength: 1000,
    "aria-label": tr("signature"),
    placeholder: account.fromName || "",
    oninput: () => {
      btn.disabled = text.value.trim() === (app.state.prefs[key] ?? "");
    },
  });
  text.value = app.state.prefs[key] ?? "";
  return el(
    "form",
    {
      class: "sending",
      onsubmit: async (event) => {
        event.preventDefault();
        const sign = text.value.trim();
        try {
          await savePref(key, sign);
          btn.disabled = true;
          toast(tr("saved"));
        } catch (error) {
          toast(srv(error.message), { bad: true });
        }
      },
    },
    el("div", { class: "dim" }, tr("signature-about")),
    text,
    btn,
  );
}
