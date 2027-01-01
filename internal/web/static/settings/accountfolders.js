import { PORT } from "../base/values.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, menu, select, skeleton, toast, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { stuck } from "../core/groups.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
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
  const mine = folders.all.filter(
    (name) =>
      account.folders.find((folder) => folder.name === name)?.local &&
      !folders.spam.includes(name) &&
      name !== folders.archive,
  );
  const sets = mine.filter((name) => !stuck(account, name));
  const active = sets.filter((name) => !folders.rulesOff.includes(name));
  // The page shows the change at once, and takes it back if the save fails.
  const save = async (change) => {
    let ok = false;
    mail.folders = { ...folders, ...change };
    renderFolders(mail);
    await run("account/folders", mail.folders, () => {
      ok = true;
      return tr("saved");
    });
    if (ok) return page.scan(true);
    mail.folders = folders;
    if (app.maker === mail) renderFolders(mail);
  };
  const role = (name) => account.folders.find((folder) => folder.name === name)?.role;
  const free = folders.all.filter(
    (name) =>
      name === folders.archive || (name.toUpperCase() !== "INBOX" && !["sent", "drafts", "trash"].includes(role(name))),
  );
  const was = box.querySelector("details")?.open;
  const spam = el(
    "div",
    { class: "tokens" },
    folders.spam.map((name) =>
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
      ),
    ),
    el(
      "button",
      {
        type: "button",
        class: "plus",
        "aria-haspopup": "menu",
        onclick: (event) =>
          menu(
            event.currentTarget,
            free
              .filter((name) => !folders.spam.includes(name) && name !== folders.archive)
              .map((name) => [name, "", () => save({ spam: [...folders.spam, name] })]),
          ),
      },
      icon("plus"),
      tr("add"),
    ),
  );
  box.replaceChildren(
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
    ),
    option(tr("folder-spam"), spam, tr("folder-spam-about")),
    ...(mine.length > sets.length
      ? [
          el(
            "div",
            { class: "line option dim" },
            tr("folder-stuck", { list: mine.filter((name) => stuck(account, name)).join(", ") }),
          ),
        ]
      : []),
    ...(sets.length
      ? [
          el(
            "details",
            { class: "fold", open: was || null },
            el(
              "summary",
              {},
              icon("go", "turn"),
              tr("folder-rules"),
              el("span", { class: "dim num" }, tr("folder-rules-on", { n: active.length, total: sets.length })),
            ),
            sets.map((name) =>
              el(
                "div",
                { class: "line option slim" },
                el("span", { class: "cut" }, name),
                toggle(active.includes(name), name, (value) =>
                  save({
                    rulesOff: value ? folders.rulesOff.filter((other) => other !== name) : [...folders.rulesOff, name],
                  }),
                ),
              ),
            ),
          ),
        ]
      : []),
  );
}
export function sendForm(account, save) {
  const field = (label, name, value, props = {}) =>
    el("label", {}, label, el("input", { class: "field", name, value, autocomplete: "off", ...props }));
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const changed = () => {
    btn.disabled = false;
  };
  const sec = select({
    label: tr("security"),
    name: "smtpSecurity",
    value: account.smtpSecurity,
    onchange: (value) => {
      form.smtpPort.value = value === "tls" ? PORT.SMTP_TLS : PORT.SMTP;
      changed();
    },
    options: [
      { value: "tls", text: "TLS" },
      { value: "starttls", text: "STARTTLS" },
    ],
  });
  const more = el(
    "details",
    { class: "fold" },
    el("summary", {}, icon("go", "turn"), tr("outgoing"), el("span", { class: "dim cut" }, account.smtpHost)),
    el(
      "div",
      { class: "three" },
      field(tr("server"), "smtpHost", account.smtpHost, { required: true }),
      el("div", { class: "lab" }, tr("security"), sec),
      field(tr("port"), "smtpPort", account.smtpPort, { type: "number", min: 1, max: 65535, required: true }),
    ),
  );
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
      field(tr("your-name"), "fromName", account.fromName),
      field(tr("your-address"), "fromAddr", account.fromAddr, { required: true }),
    ),
    more,
    btn,
  );
  form.addEventListener(
    "invalid",
    (event) => {
      if (more.contains(event.target)) more.open = true;
    },
    true,
  );
  return form;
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
          await api("pref", { Name: key, Value: sign });
          app.state.prefs[key] = sign;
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
