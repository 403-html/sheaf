import { num, srv, tr } from "../base/l10n.js";
import { el, icon, tick, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { guarded, isGmail, kindIcon, kindName, ownFolders, splits, stuck } from "../core/groups.js";
import { run } from "../core/run.js";
import { app, page } from "../core/state.js";
import { slashNote } from "./groupedit.js";

const PROGRESS_STEP = 700; // milliseconds

// A window that the user can close only after "finish". "closed" waits for that.
function busyWindow(title) {
  const text = el("div", { class: "dim", role: "status" }, tr("working"));
  const body = el("div", { class: "busybox" }, el("div", {}, tr("shelve-busy")), text);
  let isDone = false;
  const dialog = el(
    "dialog",
    { class: "box", "aria-label": title, oncancel: (event) => event.preventDefault() },
    el("div", { class: "bar" }, el("h1", { class: "cut" }, title)),
    body,
  );
  const closed = new Promise((end) => {
    dialog.addEventListener("close", () => {
      if (!isDone) return dialog.showModal();
      dialog.remove();
      end();
    });
  });
  document.body.append(dialog);
  dialog.showModal();
  const poll = setInterval(async () => {
    try {
      const progress = await api("progress");
      if (progress && !isDone) text.textContent = srv(progress);
    } catch {
      // Only the progress is missing. The action itself tells an error.
    }
  }, PROGRESS_STEP);
  const finish = (...parts) => {
    clearInterval(poll);
    isDone = true;
    const close = el("button", { type: "button", class: "btn", onclick: () => dialog.close() }, "OK");
    body.replaceChildren(...parts.filter(Boolean), el("div", { class: "opt" }, close));
    close.focus();
  };
  return { finish, closed };
}
// Nothing else can start until the server is ready. It gives the result after the user closes the window.
async function blocked(title, path, input, { done, note }) {
  const { finish, closed } = busyWindow(title);
  let result = null;
  let failed = "";
  try {
    await run(
      path,
      input,
      () => "",
      (answer) => {
        result = answer;
      },
    );
  } catch (error) {
    failed = error.message;
  }
  const bad = (result ? result.errors : [failed || tr("shelve-failed")]).filter(Boolean);
  finish(
    result && el("div", {}, done(result)),
    bad.length > 0 &&
      el(
        "div",
        { class: "warned" },
        bad.map((problem) => el("div", {}, srv(problem))),
        tr("shelve-again"),
      ),
    el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, note)),
  );
  await closed;
  return result;
}
// The groups of Sheaf become the folders at the provider.
export async function shelveAll() {
  let list;
  let rest;
  try {
    const all = await api("shelve");
    list = all.filter((place) => place.group);
    rest = all.filter((place) => !place.group);
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  if (!list.length) return toast(tr("shelve-none"));
  // One line for each group: its folder has the same name in all accounts.
  const mine = app.state.accounts.filter((account) => list.some((place) => place.account === account.id));
  const low = (name) => name.trim().toLowerCase();
  const lines = [...new Set(list.map((place) => place.group))]
    .sort(
      (first, second) =>
        (first === "sent") - (second === "sent") || guarded().indexOf(first) - guarded().indexOf(second),
    )
    .map((group) => ({
      group,
      at: list.filter((place) => place.group === group),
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
  const total = (group) =>
    group.at.reduce(
      (sum, place) =>
        sum +
        Object.entries(place.places).reduce(
          (subtotal, [folder, number]) => subtotal + (low(folder) === low(group.field.value) ? 0 : number),
          0,
        ),
      0,
    );
  const missing = (group) =>
    group.own
      ? 0
      : group.at.filter(
          (place) => !ownFolders(place.account).some((folder) => low(folder.name) === low(group.field.value)),
        ).length;
  const open = (group) => total(group) || missing(group);
  const chosen = new Set(lines);
  const mails = el("b", { class: "num" });
  const old = el("div", { class: "dim under" });
  const slash = slashNote("slash-folder");
  const sure = el("input", { type: "checkbox", class: "tick", onchange: () => say() });
  const tidy = el("input", { type: "checkbox", class: "tick", checked: true, onchange: () => say() });
  // The server refuses such a name for a new folder, so the button waits for a better one.
  const risky = () =>
    [...chosen].find((group) => splits(group.field.value.trim()) && missing(group))?.field.value ?? "";
  // Old folders that can go. Their other mail goes to the inbox first.
  const leave = () =>
    mine.flatMap((account) =>
      ownFolders(account.id)
        .filter(
          (folder) =>
            !/^(\[Gmail\]|\[Google Mail\])(\/|$)|spam|junk|unbekannt/i.test(folder.name) &&
            ![...chosen].some((group) => low(group.field.value) === low(folder.name)),
        )
        .map((folder) => folder.name),
    );
  const loose = () =>
    tidy.checked
      ? rest.reduce(
          (sum, place) =>
            sum +
            Object.entries(place.places).reduce(
              (subtotal, [folder, number]) => subtotal + (folder && leave().includes(folder) ? number : 0),
              0,
            ),
          0,
        )
      : 0;
  const ready = () =>
    chosen.size > 0 && sure.checked && !risky() && [...chosen].every((group) => group.field.value.trim());
  const say = () => {
    const names = [...new Set(leave())];
    old.textContent = names.length && tidy.checked ? tr("shelve-old", { list: names.join(", ") }) : "";
    slash.show(risky());
    mails.replaceChildren(
      tr("shelve-count", {
        folders: [...chosen].reduce((sum, group) => sum + missing(group), 0),
        n: loose() + [...chosen].reduce((sum, group) => sum + total(group), 0),
      }),
    );
    for (const group of lines) {
      group.field.disabled = group.own || !chosen.has(group);
      group.mails.textContent = open(group) ? num(total(group)) : tr("shelve-ready");
    }
    document.querySelector("dialog.box .textbtn")?.toggleAttribute("disabled", !ready());
  };
  if (
    !lines.some(open) &&
    !mine.some((account) =>
      ownFolders(account.id).some((folder) => leave().includes(folder.name) && !stuck(account, folder.name)),
    )
  )
    return ask({
      title: tr("same"),
      body: [el("div", {}, tr("shelve-same")), el("div", { class: "dim" }, tr("shelve-new"))],
      yes: tr("hint-ok"),
    });
  const rows = lines.map((group) =>
    el(
      "div",
      { class: "boxline shelf" },
      tick(true, group.name, (event) => {
        if (event.target.checked) chosen.add(group);
        else chosen.delete(group);
        say();
      }),
      icon(group.icon),
      el(
        "span",
        { class: "cut", title: group.own ? tr("shelve-own") : null },
        group.own ? tr("shelve-own") : group.name,
      ),
      icon("go"),
      group.field,
      group.mails,
    ),
  );
  const asked = ask({
    title: tr("same"),
    body: [
      el(
        "div",
        { class: "alarm" },
        icon("suspicious"),
        el(
          "ul",
          {},
          ["move", mine.some(isGmail) && "gmail", "undo"]
            .filter(Boolean)
            .map((key) => el("li", {}, tr("shelve-" + key))),
        ),
      ),
      el("div", { class: "dim" }, tr("shelve-in", { list: mine.map((account) => account.name).join(", ") })),
      el("div", { class: "boxes" }, rows),
      slash.n,
      mails,
      el("label", { class: "sure" }, tidy, el("span", {}, tr("shelve-tidy"))),
      old,
      el("label", { class: "sure" }, sure, el("span", {}, tr("shelve-sure"))),
    ],
    yes: tr("shelve-do"),
    read: () => ready() || undefined,
    danger: true,
  });
  say();
  if (!(await asked)) return;
  await blocked(
    tr("same"),
    "shelve",
    {
      Tidy: tidy.checked,
      Groups: [...chosen].flatMap((group) =>
        group.at.map((place) => ({ Account: place.account, Group: group.group, Folder: group.field.value.trim() })),
      ),
    },
    {
      done: (result) =>
        tr("shelve-done", { n: result.filed, folders: result.folders }) +
        (result.kept ? " " + tr("shelve-kept", { list: result.kept.join(", ") }) : ""),
      note: tr("shelve-filters"),
    },
  );
  page.renderSide();
}
