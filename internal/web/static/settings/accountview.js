import { PORT } from "../base/values.js";
import { closed, help } from "../base/help.js";
import { num, srv, tr } from "../base/l10n.js";
import { avatar, el, icon, iconBtn, note, select, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { scroll } from "../core/frames.js";
import { mailCount } from "../core/groups.js";
import { home } from "../core/look.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { renderFolders, sendForm, signForm } from "./accountfolders.js";
import { health, option, section } from "./parts.js";

export const newAccount = () =>
  app.state.demo ? el("div", { class: "sheet" }, note("plus", tr("add-demo"))) : (app.addForm ??= accountForm());
function accountForm() {
  const field = (label, name, props = {}) =>
    el("label", {}, label, el("input", { class: "field", name, required: true, autocomplete: "off", ...props }));
  const pick = (label, name, opts, onchange) =>
    el(
      "div",
      { class: "lab" },
      label,
      select({ label, name, value: opts[0][0], onchange, options: opts.map(([value, text]) => ({ value, text })) }),
    );
  const server = (title, host, sec, port, tls, start, user) =>
    el(
      "fieldset",
      { class: "wide" },
      el("legend", {}, title),
      host,
      pick(
        tr("security"),
        sec,
        [
          ["tls", "TLS"],
          ["starttls", "STARTTLS"],
        ],
        (value) => {
          form[port].value = value === "tls" ? tls : start;
        },
      ),
      field(tr("port"), port, { value: tls, type: "number", min: 1, max: 65535 }),
      user,
    );
  // The result is visible in the form. Nothing logs in before "Add".
  const hint = el("div", { class: "wide dim" }, help());
  let asked = "";
  const discover = async () => {
    const address = form.fromAddr.value.trim();
    if (!address.includes("@") || address === asked) return;
    asked = address;
    for (const key of ["host", "smtpHost"]) form[key].value = "";
    form.username.value = address;
    if (closed(address)) return hint.replaceChildren(closed(address));
    hint.replaceChildren(tr("looking"));
    try {
      const config = await api("discover?" + new URLSearchParams({ address }));
      if (asked !== address) return;
      for (const key of ["username", "host", "port", "smtpHost", "smtpPort"]) form[key].value = config[key];
      form.security.pick(config.security);
      form.smtpSecurity.pick(config.smtpSecurity);
      servers.open = config.source === "guess";
      hint.replaceChildren(
        ...(/(outlook|office365|hotmail)\./.test(config.host)
          ? [tr("no-microsoft")]
          : [tr("from-" + config.source) + " ", ...help(config.host, config.noPassword)]),
      );
    } catch (error) {
      if (asked === address) {
        hint.replaceChildren(srv(error.message) + ".");
        servers.open = true;
      }
    }
  };
  const servers = el(
    "details",
    { class: "fold" },
    el("summary", {}, icon("go", "turn"), tr("servers"), el("span", { class: "dim" }, tr("servers-auto"))),
  );
  const form = el(
    "form",
    {
      class: "sheet",
      onsubmit: async (event) => {
        event.preventDefault();
        const values = Object.fromEntries(new FormData(form));
        const button = form.querySelector(".btn");
        button.disabled = true;
        button.textContent = tr("checking");
        try {
          const row = await api("account/add", {
            ...values,
            port: Number(values.port),
            smtpPort: Number(values.smtpPort),
          });
          app.addForm = null;
          await page.refresh();
          location.hash = encodeURIComponent(home());
          toast(tr("account-added"));
          await page.scan("again");
          if (row.note) toast(srv(row.note), { bad: true });
        } catch (error) {
          toast(srv(error.message), { bad: true });
          button.disabled = false;
          if (/^login failed/i.test(error.message))
            hint.replaceChildren(note("suspicious", el("span", {}, help(values.host)), "warn"));
          button.textContent = tr("add-account");
        }
      },
    },
    el(
      "div",
      { class: "two" },
      field(tr("address"), "fromAddr", { type: "email", placeholder: "you@example.com", onchange: discover }),
      field(tr("password"), "password", { type: "password" }),
    ),
    hint,
    el(
      "div",
      { class: "two" },
      field(tr("name"), "name", { placeholder: tr("private") }),
      pick(tr("type"), "kind", [
        ["private", tr("private")],
        ["work", tr("work")],
      ]),
    ),
    servers,
    el("button", { class: "btn" }, tr("add-account")),
  );
  servers.append(
    server(
      tr("incoming"),
      field(tr("server"), "host", { placeholder: "imap.example.com" }),
      "security",
      "port",
      PORT.IMAP_TLS,
      PORT.IMAP,
      field(tr("user"), "username", { placeholder: "you@example.com" }),
    ),
    server(
      tr("outgoing"),
      field(tr("server"), "smtpHost", { placeholder: "smtp.example.com" }),
      "smtpSecurity",
      "smtpPort",
      PORT.SMTP_TLS,
      PORT.SMTP,
    ),
  );
  // A field that needs an answer must be in sight.
  form.addEventListener(
    "invalid",
    (event) => {
      if (servers.contains(event.target)) servers.open = true;
    },
    true,
  );
  return form;
}
export function renderAccount() {
  const mail = app.maker;
  const account = app.state.accounts.find((one) => one.id === mail.box);
  const shut = () => {
    app.maker = null;
    page.renderRead();
    page.renderList();
  };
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
  const save = async (path, body) => {
    let ok = false;
    await run(path, body, () => {
      ok = true;
      return tr("saved");
    });
    if (app.maker === mail && (ok || path === "account/name")) renderAccount();
  };
  const name = el("input", {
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
  const fact = (key, value) => [el("dt", {}, tr(key)), el("dd", {}, value)];
  const safe = (security) => ({ tls: "TLS", starttls: "STARTTLS" })[security] ?? security;
  const remove = async () => {
    const last = app.state.accounts.length === 1;
    if (
      await ask({
        title: tr("account-remove"),
        body: [el("div", {}, tr(last ? "account-remove-last-ask" : "account-remove-ask", { name: account.name }))],
        yes: tr("account-remove"),
        danger: true,
      })
    ) {
      shut();
      run("account/remove", { ID: account.id }, () => tr("removed"));
    }
  };
  $("#read").replaceChildren(
    head,
    el(
      "div",
      { class: "scroll" },
      el(
        "div",
        { class: "sheet" },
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
        ),
        account.lastError && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, srv(account.lastError))),
        section(
          tr("general"),
          option(tr("name"), name, tr("name-about")),
          option(tr("type"), el("span", { class: "dim" }, tr(account.kind === "work" ? "work" : "private"))),
        ),
        section(tr("sending"), sendForm(account, save)),
        section(tr("signature"), signForm(account)),
        section(tr("folders"), el("div", { id: "boxes" })),
        section(
          tr("incoming"),
          el(
            "dl",
            { class: "facts2" },
            fact("server", account.host),
            fact("port", String(account.port)),
            fact("security", safe(account.security)),
            fact("user", account.username),
          ),
        ),
        section(
          tr("account-remove"),
          option(
            tr("account-remove-title"),
            el("button", { type: "button", class: "textbtn", onclick: remove }, tr("remove")),
            tr("account-remove-about"),
          ),
        ),
      ),
    ),
  );
  renderFolders(mail);
  $("#read .scroll").scrollTop = top;
}
