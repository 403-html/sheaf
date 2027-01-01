// The form for a new account. It finds the mail servers from the address.
import { closed, help } from "../base/help.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, note, select, toast } from "../base/ui.js";
import { PORT } from "../base/values.js";
import { api } from "../core/api.js";
import { home } from "../core/look.js";
import { app, page } from "../core/state.js";

export const SECURITY = { tls: "TLS", starttls: "STARTTLS" };
const CLOSED_SERVER = /(outlook|office365|hotmail)\./; // no password login there

const field = (label, name, props = {}) =>
  el("label", {}, label, el("input", { class: "field", name, required: true, autocomplete: "off", ...props }));
const pick = (label, name, texts, onchange) => {
  const options = Object.entries(texts).map(([value, text]) => ({ value, text }));
  return el("div", { class: "lab" }, label, select({ label, name, value: options[0].value, onchange, options }));
};

export class AccountForm {
  asked = ""; // the address of the last search
  // The result is visible in the form. Nothing logs in before "Add".
  hint = el("div", { class: "wide dim" }, help());
  constructor() {
    this.servers = this.serverFields();
    this.addBtn = el("button", { class: "btn" }, tr("add-account"));
    const address = { type: "email", placeholder: "you@example.com", onchange: () => this.discover() };
    this.form = el(
      "form",
      { class: "sheet", onsubmit: (event) => this.add(event) },
      el(
        "div",
        { class: "two" },
        field(tr("address"), "fromAddr", address),
        field(tr("password"), "password", { type: "password" }),
      ),
      this.hint,
      el(
        "div",
        { class: "two" },
        field(tr("name"), "name", { placeholder: tr("private") }),
        pick(tr("type"), "kind", { private: tr("private"), work: tr("work") }),
      ),
      this.servers,
      this.addBtn,
    );
    // A field that needs an answer must be in sight.
    const openFor = (event) => {
      if (this.servers.contains(event.target)) this.servers.open = true;
    };
    this.form.addEventListener("invalid", openFor, true);
  }
  serverFields() {
    return el(
      "details",
      { class: "fold" },
      el("summary", {}, icon("go", "turn"), tr("servers"), el("span", { class: "dim" }, tr("servers-auto"))),
      this.server(
        tr("incoming"),
        { host: "host", security: "security", port: "port", hint: "imap.example.com" },
        { tls: PORT.IMAP_TLS, starttls: PORT.IMAP },
        field(tr("user"), "username", { placeholder: "you@example.com" }),
      ),
      this.server(
        tr("outgoing"),
        { host: "smtpHost", security: "smtpSecurity", port: "smtpPort", hint: "smtp.example.com" },
        { tls: PORT.SMTP_TLS, starttls: PORT.SMTP },
      ),
    );
  }
  // "names" are the names of the fields. Each kind of security has its usual port.
  server(title, names, ports, user) {
    const setPort = (security) => {
      this.form[names.port].value = ports[security];
    };
    return el(
      "fieldset",
      { class: "wide" },
      el("legend", {}, title),
      field(tr("server"), names.host, { placeholder: names.hint }),
      pick(tr("security"), names.security, SECURITY, setPort),
      field(tr("port"), names.port, { value: ports.tls, type: "number", min: 1, max: 65535 }),
      user,
    );
  }
  async discover() {
    const { form, hint } = this;
    const address = form.fromAddr.value.trim();
    if (!address.includes("@") || address === this.asked) return;
    this.asked = address;
    for (const key of ["host", "smtpHost"]) form[key].value = "";
    form.username.value = address;
    if (closed(address)) return hint.replaceChildren(closed(address));
    hint.replaceChildren(tr("looking"));
    try {
      const config = await api("discover?" + new URLSearchParams({ address }));
      if (this.asked === address) this.fill(config);
    } catch (error) {
      if (this.asked !== address) return;
      hint.replaceChildren(srv(error.message) + ".");
      this.servers.open = true;
    }
  }
  fill(config) {
    const { form, hint } = this;
    for (const key of ["username", "host", "port", "smtpHost", "smtpPort"]) form[key].value = config[key];
    form.security.pick(config.security);
    form.smtpSecurity.pick(config.smtpSecurity);
    this.servers.open = config.source === "guess";
    if (CLOSED_SERVER.test(config.host)) hint.replaceChildren(tr("no-microsoft"));
    else hint.replaceChildren(tr("from-" + config.source) + " ", ...help(config.host, config.noPassword));
  }
  async add(event) {
    event.preventDefault();
    const values = Object.fromEntries(new FormData(this.form));
    this.addBtn.disabled = true;
    this.addBtn.textContent = tr("checking");
    try {
      const account = { ...values, port: Number(values.port), smtpPort: Number(values.smtpPort) };
      const added = await api("account/add", account);
      app.addForm = null;
      await page.refresh();
      location.hash = encodeURIComponent(home());
      toast(tr("account-added"));
      await page.scan("again");
      if (added.note) toast(srv(added.note), { bad: true });
    } catch (error) {
      toast(srv(error.message), { bad: true });
      if (/^login failed/i.test(error.message))
        this.hint.replaceChildren(note("suspicious", el("span", {}, help(values.host)), "warn"));
      this.addBtn.disabled = false;
      this.addBtn.textContent = tr("add-account");
    }
  }
}
