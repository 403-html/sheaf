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
const SENT = "sent";
const KEPT = /^(\[Gmail\]|\[Google Mail\])(\/|$)|spam|junk|unbekannt/i; // folders that belong to the provider
const low = (name) => name.trim().toLowerCase();
const add = (list, value) => list.reduce((sum, item) => sum + value(item), 0);
const mailsIn = (place, isCounted) =>
  add(Object.entries(place.places), ([folder, number]) => (isCounted(folder) ? number : 0));

// The groups of Sheaf become the folders at the provider.
export async function shelveAll() {
  let places;
  try {
    places = await api("shelve");
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  if (!places.some((place) => place.group)) return toast(tr("shelve-none"));
  const plan = new Plan(places);
  if (plan.isSame())
    return ask({
      title: tr("same"),
      body: [el("div", {}, tr("shelve-same")), el("div", { class: "dim" }, tr("shelve-new"))],
      yes: tr("hint-ok"),
    });
  if (!(await plan.ask())) return;
  await blocked(tr("same"), "shelve", plan.input(), { done: said, note: tr("shelve-filters") });
  page.renderSide();
}
const said = (result) =>
  tr("shelve-done", { n: result.filed, folders: result.folders }) +
  (result.kept ? " " + tr("shelve-kept", { list: result.kept.join(", ") }) : "");

// One line for each group: its folder has the same name in all accounts.
class Line {
  constructor(group, places, onchange) {
    this.isSent = group === SENT;
    this.group = group;
    this.places = places;
    this.name = this.isSent ? tr("role-sent") : kindName(group);
    this.icon = this.isSent ? "send" : kindIcon(group);
    this.mails = el("span", { class: "dim num" });
    this.field = el("input", {
      class: "field",
      value: this.name,
      maxlength: 60,
      autocomplete: "off",
      "aria-label": tr("shelve-name", { name: this.name }),
      oninput: onchange,
    });
  }
  isFor(folder) {
    return low(folder) === low(this.field.value);
  }
  // Only the mail that is not yet in its folder counts.
  total() {
    return add(this.places, (place) => mailsIn(place, (folder) => !this.isFor(folder)));
  }
  missing() {
    if (this.isSent) return 0;
    return this.places.filter((place) => !ownFolders(place.account).some((folder) => this.isFor(folder.name))).length;
  }
}
// What the user picks in the window, and what that means for the folders.
class Plan {
  constructor(places) {
    const list = places.filter((place) => place.group);
    const rank = (group) => (group === SENT ? Infinity : guarded().indexOf(group));
    this.rest = places.filter((place) => !place.group);
    this.accounts = app.state.accounts.filter((account) => list.some((place) => place.account === account.id));
    this.lines = [...new Set(list.map((place) => place.group))]
      .sort((first, second) => rank(first) - rank(second))
      .map(
        (group) =>
          new Line(
            group,
            list.filter((place) => place.group === group),
            () => this.draw(),
          ),
      );
    this.chosen = new Set(this.lines);
    this.count = el("b", { class: "num" });
    this.old = el("div", { class: "dim under" });
    this.slash = slashNote("slash-folder");
    const box = (isOn) => el("input", { type: "checkbox", class: "tick", checked: isOn, onchange: () => this.draw() });
    this.sure = box(false);
    this.tidy = box(true);
  }
  // The server refuses such a name for a new folder, so the button waits for a better one.
  risky() {
    return [...this.chosen].find((line) => splits(line.field.value.trim()) && line.missing())?.field.value ?? "";
  }
  // Old folders that can go. Their other mail goes to the inbox first.
  oldFolders() {
    const isOld = ({ name }) => !KEPT.test(name) && ![...this.chosen].some((line) => line.isFor(name));
    return this.accounts.flatMap((account) => ownFolders(account.id).filter(isOld)).map((folder) => folder.name);
  }
  loose() {
    if (!this.tidy.checked) return 0;
    const old = this.oldFolders();
    return add(this.rest, (place) => mailsIn(place, (folder) => folder && old.includes(folder)));
  }
  isReady() {
    const isNamed = [...this.chosen].every((line) => line.field.value.trim());
    return this.chosen.size > 0 && this.sure.checked && !this.risky() && isNamed;
  }
  isSame() {
    const old = this.oldFolders();
    const hasOld = (account) =>
      ownFolders(account.id).some((folder) => old.includes(folder.name) && !stuck(account, folder.name));
    return !this.lines.some((line) => line.total() || line.missing()) && !this.accounts.some(hasOld);
  }
  draw() {
    const names = [...new Set(this.oldFolders())];
    const chosen = [...this.chosen];
    this.old.textContent = names.length && this.tidy.checked ? tr("shelve-old", { list: names.join(", ") }) : "";
    this.slash.show(this.risky());
    this.count.textContent = tr("shelve-count", {
      folders: add(chosen, (line) => line.missing()),
      n: this.loose() + add(chosen, (line) => line.total()),
    });
    for (const line of this.lines) {
      line.field.disabled = line.isSent || !this.chosen.has(line);
      line.mails.textContent = line.total() || line.missing() ? num(line.total()) : tr("shelve-ready");
    }
    document.querySelector("dialog.box .textbtn")?.toggleAttribute("disabled", !this.isReady());
  }
  row(line) {
    const choose = (event) => {
      if (event.target.checked) this.chosen.add(line);
      else this.chosen.delete(line);
      this.draw();
    };
    return el(
      "div",
      { class: "boxline shelf" },
      tick(true, line.name, choose),
      icon(line.icon),
      el(
        "span",
        { class: "cut", title: line.isSent ? tr("shelve-own") : null },
        line.isSent ? tr("shelve-own") : line.name,
      ),
      icon("go"),
      line.field,
      line.mails,
    );
  }
  ask() {
    const alarms = ["move", this.accounts.some(isGmail) && "gmail", "undo"].filter(Boolean);
    const list = el(
      "ul",
      {},
      alarms.map((key) => el("li", {}, tr("shelve-" + key))),
    );
    const asked = ask({
      title: tr("same"),
      body: [
        el("div", { class: "alarm" }, icon("suspicious"), list),
        el("div", { class: "dim" }, tr("shelve-in", { list: this.accounts.map((account) => account.name).join(", ") })),
        el(
          "div",
          { class: "boxes" },
          this.lines.map((line) => this.row(line)),
        ),
        this.slash.n,
        this.count,
        el("label", { class: "sure" }, this.tidy, el("span", {}, tr("shelve-tidy"))),
        this.old,
        el("label", { class: "sure" }, this.sure, el("span", {}, tr("shelve-sure"))),
      ],
      yes: tr("shelve-do"),
      read: () => this.isReady() || undefined,
      danger: true,
    });
    this.draw();
    return asked;
  }
  input() {
    const groups = [...this.chosen].flatMap((line) =>
      line.places.map((place) => ({ Account: place.account, Group: line.group, Folder: line.field.value.trim() })),
    );
    return { Tidy: this.tidy.checked, Groups: groups };
  }
}
