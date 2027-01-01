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
        (v) => {
          form[port].value = v === "tls" ? tls : start;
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
    for (const k of ["host", "smtpHost"]) form[k].value = "";
    form.username.value = address;
    if (closed(address)) return hint.replaceChildren(closed(address));
    hint.replaceChildren(tr("looking"));
    try {
      const c = await api("discover?" + new URLSearchParams({ address }));
      if (asked !== address) return;
      for (const k of ["username", "host", "port", "smtpHost", "smtpPort"]) form[k].value = c[k];
      form.security.pick(c.security);
      form.smtpSecurity.pick(c.smtpSecurity);
      servers.open = c.source === "guess";
      hint.replaceChildren(
        ...(/(outlook|office365|hotmail)\./.test(c.host)
          ? [tr("no-microsoft")]
          : [tr("from-" + c.source) + " ", ...help(c.host, c.noPassword)]),
      );
    } catch (e) {
      if (asked === address) {
        hint.replaceChildren(srv(e.message) + ".");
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
      onsubmit: async (e) => {
        e.preventDefault();
        const d = Object.fromEntries(new FormData(form));
        const b = form.querySelector(".btn");
        b.disabled = true;
        b.textContent = tr("checking");
        try {
          const r = await api("account/add", { ...d, port: Number(d.port), smtpPort: Number(d.smtpPort) });
          app.addForm = null;
          await page.refresh();
          location.hash = encodeURIComponent(home());
          toast(tr("account-added"));
          await page.scan("again");
          if (r.note) toast(srv(r.note), { bad: true });
        } catch (x) {
          toast(srv(x.message), { bad: true });
          b.disabled = false;
          if (/^login failed/i.test(x.message))
            hint.replaceChildren(note("suspicious", el("span", {}, help(d.host)), "warn"));
          b.textContent = tr("add-account");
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
      993,
      143,
      field(tr("user"), "username", { placeholder: "you@example.com" }),
    ),
    server(
      tr("outgoing"),
      field(tr("server"), "smtpHost", { placeholder: "smtp.example.com" }),
      "smtpSecurity",
      "smtpPort",
      465,
      587,
    ),
  );
  // A field that needs an answer must be in sight.
  form.addEventListener(
    "invalid",
    (e) => {
      if (servers.contains(e.target)) servers.open = true;
    },
    true,
  );
  return form;
}
export function renderAccount() {
  const m = app.maker;
  const a = app.state.accounts.find((x) => x.id === m.box);
  const shut = () => {
    app.maker = null;
    page.renderRead();
    page.renderList();
  };
  const head = el(
    "div",
    { class: "bar" },
    el("h1", { class: "cut" }, tr(m.box ? "account" : "add-account")),
    el("span", { class: "grow" }),
    iconBtn("close", tr("close"), shut),
  );
  if (!m.box) return $("#read").replaceChildren(head, scroll(newAccount()));
  if (!a) return shut();
  const top = $("#read .scroll")?.scrollTop ?? 0;
  const save = async (path, body) => {
    let ok = false;
    await run(path, body, () => {
      ok = true;
      return tr("saved");
    });
    if (app.maker === m && (ok || path === "account/name")) renderAccount();
  };
  const name = el("input", {
    class: "field",
    value: a.name,
    maxlength: 30,
    "aria-label": tr("name"),
    autocomplete: "off",
    onkeydown: (e) => {
      if (e.key === "Enter") e.target.blur();
    },
    onchange: (e) => {
      const v = e.target.value.trim();
      v && v !== a.name ? save("account/name", { ID: a.id, Name: v }) : (e.target.value = a.name);
    },
  });
  const fact = (k, v) => [el("dt", {}, tr(k)), el("dd", {}, v)];
  const safe = (x) => ({ tls: "TLS", starttls: "STARTTLS" })[x] ?? x;
  const remove = async () => {
    const last = app.state.accounts.length === 1;
    if (
      await ask(
        tr("account-remove"),
        [el("div", {}, tr(last ? "account-remove-last-ask" : "account-remove-ask", { name: a.name }))],
        tr("account-remove"),
        () => true,
        true,
      )
    ) {
      shut();
      run("account/remove", { ID: a.id }, () => tr("removed"));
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
          avatar(a.name, a.name),
          el(
            "div",
            { class: "cut" },
            el("h2", { class: "cut" }, a.name),
            el("div", { class: "cut dim" }, a.username),
            !a.lastError && health(a),
          ),
          el(
            "div",
            { class: "count2" },
            el("b", { class: "num" }, num(mailCount(a.id))),
            el("span", { class: "dim" }, tr("account-unread", { n: mailCount(a.id, "unread") })),
          ),
        ),
        a.lastError && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, srv(a.lastError))),
        section(
          tr("general"),
          option(tr("name"), name, tr("name-about")),
          option(tr("type"), el("span", { class: "dim" }, tr(a.kind === "work" ? "work" : "private"))),
        ),
        section(tr("sending"), sendForm(a, save)),
        section(tr("signature"), signForm(a)),
        section(tr("folders"), el("div", { id: "boxes" })),
        section(
          tr("incoming"),
          el(
            "dl",
            { class: "facts2" },
            fact("server", a.host),
            fact("port", String(a.port)),
            fact("security", safe(a.security)),
            fact("user", a.username),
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
  renderFolders(m);
  $("#read .scroll").scrollTop = top;
}
