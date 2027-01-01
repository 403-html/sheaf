import { num, srv, tr } from "../base/l10n.js";
import { el, icon, tick, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { guarded, isGmail, kindIcon, kindName, ownFolders, splits, stuck } from "../core/groups.js";
import { run } from "../core/run.js";
import { app, page } from "../core/state.js";
import { slashNote } from "./groupedit.js";

// Nothing else can start until the server is ready. It gives the result after the user closes the window.
function blocked(title, path, input, done, note) {
  return new Promise(async (end) => {
    let r = null;
    let err = "";
    const text = el("div", { class: "dim", role: "status" }, tr("working"));
    const body = el("div", { class: "busybox" }, el("div", {}, tr("shelve-busy")), text);
    const d = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        oncancel: (e) => e.preventDefault(),
        onclose: () => {
          if (!body.dataset.done) return d.showModal();
          d.remove();
          end(r);
        },
      },
      el("div", { class: "bar" }, el("h1", { class: "cut" }, title)),
      body,
    );
    document.body.append(d);
    d.showModal();
    const poll = setInterval(async () => {
      try {
        const t = await api("progress");
        if (t && !body.dataset.done) text.textContent = srv(t);
      } catch {}
    }, 700);
    await run(
      path,
      input,
      () => "",
      (x) => {
        r = x;
      },
    ).catch((e) => {
      err = e.message;
    });
    clearInterval(poll);
    body.dataset.done = "1";
    const bad = [...(r ? r.errors : [err || tr("shelve-failed")])].filter(Boolean);
    const close = el("button", { type: "button", class: "btn", onclick: () => d.close() }, "OK");
    body.replaceChildren(
      ...[
        r && el("div", {}, done(r)),
        bad.length > 0 &&
          el(
            "div",
            { class: "warned" },
            bad.map((x) => el("div", {}, srv(x))),
            tr("shelve-again"),
          ),
        el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, note)),
        el("div", { class: "opt" }, close),
      ].filter(Boolean),
    );
    close.focus();
  });
}
// The groups of Sheaf become the folders at the provider.
export async function shelveAll() {
  let list;
  let rest;
  try {
    const all = await api("shelve");
    list = all.filter((s) => s.group);
    rest = all.filter((s) => !s.group);
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  if (!list.length) return toast(tr("shelve-none"));
  // One line for each group: its folder has the same name in all accounts.
  const mine = app.state.accounts.filter((a) => list.some((s) => s.account === a.id));
  const low = (x) => x.trim().toLowerCase();
  const lines = [...new Set(list.map((s) => s.group))]
    .sort((x, y) => (x === "sent") - (y === "sent") || guarded().indexOf(x) - guarded().indexOf(y))
    .map((group) => ({
      group,
      at: list.filter((s) => s.group === group),
      own: group === "sent",
      name: group === "sent" ? tr("role-sent") : kindName(group),
      icon: group === "sent" ? "send" : kindIcon(group),
      field: el("input", {
        class: "field",
        value: group === "sent" ? tr("role-sent") : kindName(group),
        maxlength: 60,
        autocomplete: "off",
        "aria-label": tr("shelve-name", { name: group === "sent" ? tr("role-sent") : kindName(group) }),
        oninput: () => say(),
      }),
      mails: el("span", { class: "dim num" }),
    }));
  // Only the mail that is not yet in its folder counts.
  const total = (g) =>
    g.at.reduce(
      (n, s) => n + Object.entries(s.places).reduce((k, [f, x]) => k + (low(f) === low(g.field.value) ? 0 : x), 0),
      0,
    );
  const missing = (g) =>
    g.own ? 0 : g.at.filter((s) => !ownFolders(s.account).some((f) => low(f.name) === low(g.field.value))).length;
  const open = (g) => total(g) || missing(g);
  const on = new Set(lines);
  const mails = el("b", { class: "num" });
  const old = el("div", { class: "dim under" });
  const slash = slashNote("slash-folder");
  const sure = el("input", { type: "checkbox", class: "tick", onchange: () => say() });
  const tidy = el("input", { type: "checkbox", class: "tick", checked: true, onchange: () => say() });
  // The server refuses such a name for a new folder, so the button waits for a better one.
  const risky = () => [...on].find((g) => splits(g.field.value.trim()) && missing(g))?.field.value ?? "";
  // Old folders that can go. Their other mail goes to the inbox first.
  const leave = () =>
    mine.flatMap((a) =>
      ownFolders(a.id)
        .filter(
          (f) =>
            !/^(\[Gmail\]|\[Google Mail\])(\/|$)|spam|junk|unbekannt/i.test(f.name) &&
            ![...on].some((g) => low(g.field.value) === low(f.name)),
        )
        .map((f) => f.name),
    );
  const loose = () =>
    tidy.checked
      ? rest.reduce(
          (n, s) => n + Object.entries(s.places).reduce((k, [f, x]) => k + (f && leave().includes(f) ? x : 0), 0),
          0,
        )
      : 0;
  const ready = () => on.size > 0 && sure.checked && !risky() && [...on].every((g) => g.field.value.trim());
  const say = () => {
    const names = [...new Set(leave())];
    old.textContent = names.length && tidy.checked ? tr("shelve-old", { list: names.join(", ") }) : "";
    slash.show(risky());
    mails.replaceChildren(
      tr("shelve-count", {
        folders: [...on].reduce((n, g) => n + missing(g), 0),
        n: loose() + [...on].reduce((n, g) => n + total(g), 0),
      }),
    );
    for (const g of lines) {
      g.field.disabled = g.own || !on.has(g);
      g.mails.textContent = open(g) ? num(total(g)) : tr("shelve-ready");
    }
    document.querySelector("dialog.box .textbtn")?.toggleAttribute("disabled", !ready());
  };
  if (
    !lines.some(open) &&
    !mine.some((a) => ownFolders(a.id).some((f) => leave().includes(f.name) && !stuck(a, f.name)))
  )
    return ask(
      tr("same"),
      [el("div", {}, tr("shelve-same")), el("div", { class: "dim" }, tr("shelve-new"))],
      tr("hint-ok"),
      () => true,
    );
  const rows = lines.map((g) =>
    el(
      "div",
      { class: "boxline shelf" },
      tick(true, g.name, (e) => {
        e.target.checked ? on.add(g) : on.delete(g);
        say();
      }),
      icon(g.icon),
      el("span", { class: "cut", title: g.own ? tr("shelve-own") : null }, g.own ? tr("shelve-own") : g.name),
      icon("go"),
      g.field,
      g.mails,
    ),
  );
  const asked = ask(
    tr("same"),
    [
      el(
        "div",
        { class: "alarm" },
        icon("suspicious"),
        el(
          "ul",
          {},
          ["move", mine.some(isGmail) && "gmail", "undo"].filter(Boolean).map((k) => el("li", {}, tr("shelve-" + k))),
        ),
      ),
      el("div", { class: "dim" }, tr("shelve-in", { list: mine.map((a) => a.name).join(", ") })),
      el("div", { class: "boxes" }, rows),
      slash.n,
      mails,
      el("label", { class: "sure" }, tidy, el("span", {}, tr("shelve-tidy"))),
      old,
      el("label", { class: "sure" }, sure, el("span", {}, tr("shelve-sure"))),
    ],
    tr("shelve-do"),
    () => ready() || undefined,
    true,
  );
  say();
  if (!(await asked)) return;
  await blocked(
    tr("same"),
    "shelve",
    {
      Tidy: tidy.checked,
      Groups: [...on].flatMap((g) =>
        g.at.map((s) => ({ Account: s.account, Group: g.group, Folder: g.field.value.trim() })),
      ),
    },
    (r) =>
      tr("shelve-done", { n: r.filed, folders: r.folders }) +
      (r.kept ? " " + tr("shelve-kept", { list: r.kept.join(", ") }) : ""),
    tr("shelve-filters"),
  );
  page.renderSide();
}
