import { srv, tr } from "../base/l10n.js";
import { el, icon, menu, select, skeleton, toast, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { stuck } from "../core/groups.js";
import { run } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { option } from "./parts.js";

// What each folder is for. The page asks by task, not by folder.
export function renderFolders(m) {
  const box = $("#boxes");
  const f = m.folders;
  if (!box) return;
  if (!f)
    return box.replaceChildren(
      m.bad ? el("div", { class: "line option" }, el("span", { class: "dim" }, m.bad)) : skeleton(2),
    );
  const a = app.state.accounts.find((x) => x.id === m.box);
  const mine = f.all.filter(
    (n) => a.folders.find((x) => x.name === n)?.local && !f.spam.includes(n) && n !== f.archive,
  );
  const sets = mine.filter((n) => !stuck(a, n));
  const on = sets.filter((n) => !f.rulesOff.includes(n));
  // The page shows the change at once, and takes it back if the save fails.
  const save = async (change) => {
    let ok = false;
    m.folders = { ...f, ...change };
    renderFolders(m);
    await run("account/folders", m.folders, () => {
      ok = true;
      return tr("saved");
    });
    if (ok) return page.scan(true);
    m.folders = f;
    if (app.maker === m) renderFolders(m);
  };
  const role = (n) => a.folders.find((x) => x.name === n)?.role;
  const free = f.all.filter(
    (n) => n === f.archive || (n.toUpperCase() !== "INBOX" && !["sent", "drafts", "trash"].includes(role(n))),
  );
  const was = box.querySelector("details")?.open;
  const spam = el(
    "div",
    { class: "tokens" },
    f.spam.map((n) =>
      el(
        "span",
        { class: "token" },
        n,
        el(
          "button",
          {
            type: "button",
            "aria-label": tr("remove-item", { item: n }),
            onclick: () => save({ spam: f.spam.filter((x) => x !== n) }),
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
        onclick: (e) =>
          menu(
            e.currentTarget,
            free
              .filter((n) => !f.spam.includes(n) && n !== f.archive)
              .map((n) => [n, "", () => save({ spam: [...f.spam, n] })]),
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
        value: f.archive,
        options: [
          { value: "", text: tr("folder-auto") },
          ...free.filter((n) => !f.spam.includes(n)).map((n) => ({ value: n, text: n })),
        ],
        onchange: (v) => save({ archive: v }),
      }),
      tr("folder-archive-about"),
    ),
    option(tr("folder-spam"), spam, tr("folder-spam-about")),
    ...(mine.length > sets.length
      ? [
          el(
            "div",
            { class: "line option dim" },
            tr("folder-stuck", { list: mine.filter((n) => stuck(a, n)).join(", ") }),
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
              el("span", { class: "dim num" }, tr("folder-rules-on", { n: on.length, total: sets.length })),
            ),
            sets.map((n) =>
              el(
                "div",
                { class: "line option slim" },
                el("span", { class: "cut" }, n),
                toggle(on.includes(n), n, (v) =>
                  save({ rulesOff: v ? f.rulesOff.filter((x) => x !== n) : [...f.rulesOff, n] }),
                ),
              ),
            ),
          ),
        ]
      : []),
  );
}
export function sendForm(a, save) {
  const field = (label, name, value, props = {}) =>
    el("label", {}, label, el("input", { class: "field", name, value, autocomplete: "off", ...props }));
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const changed = () => {
    btn.disabled = false;
  };
  const sec = select({
    label: tr("security"),
    name: "smtpSecurity",
    value: a.smtpSecurity,
    onchange: (v) => {
      f.smtpPort.value = v === "tls" ? 465 : 587;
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
    el("summary", {}, icon("go", "turn"), tr("outgoing"), el("span", { class: "dim cut" }, a.smtpHost)),
    el(
      "div",
      { class: "three" },
      field(tr("server"), "smtpHost", a.smtpHost, { required: true }),
      el("div", { class: "lab" }, tr("security"), sec),
      field(tr("port"), "smtpPort", a.smtpPort, { type: "number", min: 1, max: 65535, required: true }),
    ),
  );
  const f = el(
    "form",
    {
      class: "sending",
      oninput: changed,
      onsubmit: (e) => {
        e.preventDefault();
        const d = Object.fromEntries(new FormData(f));
        save("account/sending", { id: a.id, ...d, smtpPort: Number(d.smtpPort) });
      },
    },
    el(
      "div",
      { class: "two" },
      field(tr("your-name"), "fromName", a.fromName),
      field(tr("your-address"), "fromAddr", a.fromAddr, { required: true }),
    ),
    more,
    btn,
  );
  f.addEventListener(
    "invalid",
    (e) => {
      if (more.contains(e.target)) more.open = true;
    },
    true,
  );
  return f;
}
export function signForm(a) {
  const key = "sign:" + a.id;
  const btn = el("button", { class: "btn", disabled: true }, tr("save"));
  const text = el("textarea", {
    class: "field",
    rows: 4,
    maxlength: 1000,
    "aria-label": tr("signature"),
    placeholder: a.fromName || "",
    oninput: () => {
      btn.disabled = text.value.trim() === (app.state.prefs[key] ?? "");
    },
  });
  text.value = app.state.prefs[key] ?? "";
  return el(
    "form",
    {
      class: "sending",
      onsubmit: async (e) => {
        e.preventDefault();
        const v = text.value.trim();
        try {
          await api("pref", { Name: key, Value: v });
          app.state.prefs[key] = v;
          btn.disabled = true;
          toast(tr("saved"));
        } catch (x) {
          toast(srv(x.message), { bad: true });
        }
      },
    },
    el("div", { class: "dim" }, tr("signature-about")),
    text,
    btn,
  );
}
