import { GROUPS, pageOf } from "../base/format.js";
import { tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { ask, nameField } from "../core/ask.js";
import { BUILTIN, groupName, isOwn, kindIcon, kindName, ruleOf, splits, targetsOf } from "../core/groups.js";
import { pref } from "../core/look.js";
import { parse } from "../core/route.js";
import { run } from "../core/run.js";
import { app, page } from "../core/state.js";

const ICONS = [
  "tag",
  "folder",
  "key",
  "hr",
  "bank",
  "health",
  "gov",
  "school",
  ...[
    "house",
    "heart",
    "users",
    "baby",
    "paw-print",
    "car",
    "plane",
    "train-front",
    "ticket",
    "shopping-cart",
    "package",
    "gift",
    "utensils",
    "wallet",
    "receipt",
    "shield",
    "file-text",
    "hammer",
    "server",
    "code-xml",
    "globe",
    "phone",
    "wifi",
    "zap",
    "gamepad-2",
    "music",
    "film",
    "camera",
    "book-open",
    "dumbbell",
    "palette",
    "leaf",
    "bell",
  ].map((name) => "g-" + name),
];
function iconPick(value, onpick) {
  const box = el("div", { class: "icons", role: "radiogroup", "aria-label": tr("icon") });
  const btns = ICONS.map((name) =>
    el(
      "button",
      {
        type: "button",
        role: "radio",
        class: "ib",
        "aria-label": tr("icon-" + name),
        "data-tip": tr("icon-" + name),
        onclick: () => choose(name),
      },
      icon(name),
    ),
  );
  const choose = (name, first) => {
    ICONS.forEach((iconName, i) => {
      btns[i].setAttribute("aria-checked", String(iconName === name));
      btns[i].tabIndex = iconName === name ? 0 : -1;
    });
    if (!first) {
      onpick(name);
      btns[ICONS.indexOf(name)].focus();
    }
  };
  box.addEventListener("keydown", (event) => {
    const index = btns.indexOf(document.activeElement);
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
    if (step && index >= 0) {
      event.preventDefault();
      choose(ICONS[(index + step + ICONS.length) % ICONS.length]);
    }
  });
  box.append(...btns);
  choose(value, true);
  return box;
}
export const slashNote = (text) => {
  const note = el("div", { class: "slash", role: "status" });
  return {
    n: note,
    show: (name) => {
      const warning = splits(name) ? tr(text) : "";
      if (note.textContent !== warning) note.textContent = warning;
    },
  };
};
const isTaken = (wanted, key) =>
  [
    ...targetsOf()
      .filter((kind) => kind !== key)
      .map(kindName),
    ...Object.keys(GROUPS).map(groupName),
  ].some((used) => used.toLowerCase() === wanted.toLowerCase());
function nameInput(key) {
  const name = nameField(key ? kindName(key) : "");
  name.id = "group-name";
  name.maxLength = 30;
  name.setAttribute("aria-label", tr("group-name"));
  if (key && !isOwn(key)) {
    name.required = false;
    name.placeholder = tr("kind-" + key);
  }
  return name;
}
// Asks for the name and the icon of a group.
async function askGroup(key, sender) {
  const name = nameInput(key);
  let mark = key ? kindIcon(key) : "tag";
  const bad = el("div", { class: "warned", role: "alert" });
  const slash = slashNote("slash-group");
  name.addEventListener("input", () => {
    bad.textContent = "";
    slash.show(name.value);
  });
  slash.show(name.value);
  const pick = iconPick(mark, (chosen) => {
    mark = chosen;
  });
  const title = await ask({
    title: tr(key ? "group-edit" : "group-new"),
    body: [
      el("div", { class: "lab" }, tr("group-name"), name, bad, slash.n),
      el("div", { class: "lab" }, tr("icon"), pick),
      !key && el("div", { class: "dim" }, tr(sender ? "group-new-with" : "group-new-note", { sender })),
    ],
    yes: tr(key ? "save" : "group-make"),
    read: () => {
      const text = name.value.trim();
      if (!isTaken(text, key)) return { text };
      bad.textContent = tr("srv-name-used");
      name.focus();
      return undefined;
    },
  });
  return title && { title: title.text, mark };
}
// Without a name it makes a new group. "sender" goes to the new group at once.
export async function editGroup(key = "", sender = "", pat = "") {
  const answer = await askGroup(key, sender);
  if (!answer) return;
  const { title, mark } = answer;
  // The default name and icon of a built-in group are not saved, so they follow the language.
  const isDefault = key && !isOwn(key) && title === tr("kind-" + key);
  const change = { Name: key, Title: isDefault ? "" : title, Icon: mark === BUILTIN[key] ? "" : mark };
  const said = key ? "saved" : "group-made";
  let made = "";
  await run(
    "group/save",
    change,
    () => (sender && !key ? "" : tr(said, { name: title })),
    (name) => {
      made = name;
    },
  );
  if (!made || key) return;
  if (sender) return run("group", { Sender: sender, To: made, Pattern: pat }, () => `${sender}: ${title}`);
  showWords(made);
}
// Opens the words of a new group, because an empty group takes no mail.
function showWords(key) {
  pref("kinds", "1");
  app.builtinEdit = key;
  location.hash = encodeURIComponent("rules/built");
  page.renderSide();
  page.renderList();
  const row = document.querySelector(`[data-rule="${key}"]`);
  row?.scrollIntoView({ block: "nearest" });
  row?.querySelector(".tokens button")?.focus();
}
export async function removeGroup(key) {
  const rule = ruleOf(key);
  const name = kindName(key);
  const total =
    rule.also.length + rule.except.length + app.state.rules.filter((row) => row.action === "group:" + key).length;
  if (
    !(await ask({
      title: tr("group-remove-ask", { name }),
      body: [
        el("div", {}, tr("group-remove-note")),
        total > 0 && el("div", { class: "dim" }, tr("group-remove-rules", { n: total })),
      ],
      yes: tr("group-remove"),
      danger: true,
    }))
  )
    return;
  if (parse().sub === key) location.hash = encodeURIComponent(pageOf(GROUP.PROTECTED));
  return run("group/remove", { Name: key }, () => tr("group-removed", { name }));
}
export const groupItems = (key) => [
  { icon: "edit", text: tr("group-edit"), run: () => editGroup(key) },
  {
    icon: "rules",
    text: tr("group-words"),
    run: () => {
      app.builtinEdit = key;
      location.hash = encodeURIComponent("rules/built");
    },
  },
  ...(isOwn(key) ? [{ icon: "remove", text: tr("group-remove"), run: () => removeGroup(key), line: true }] : []),
];
