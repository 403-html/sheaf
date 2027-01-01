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
  ].map((x) => "g-" + x),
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
    ICONS.forEach((x, i) => {
      btns[i].setAttribute("aria-checked", String(x === name));
      btns[i].tabIndex = x === name ? 0 : -1;
    });
    if (!first) {
      onpick(name);
      btns[ICONS.indexOf(name)].focus();
    }
  };
  box.addEventListener("keydown", (e) => {
    const at = btns.indexOf(document.activeElement);
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (step && at >= 0) {
      e.preventDefault();
      choose(ICONS[(at + step + ICONS.length) % ICONS.length]);
    }
  });
  box.append(...btns);
  choose(value, true);
  return box;
}
export const slashNote = (text) => {
  const n = el("div", { class: "slash", role: "status" });
  return {
    n,
    show: (v) => {
      const t = splits(v) ? tr(text) : "";
      if (n.textContent !== t) n.textContent = t;
    },
  };
};
// Without a name it makes a new group. "sender" goes to the new group at once.
export async function editGroup(k = "", sender = "", pat = "") {
  const was = k ? kindName(k) : "";
  const name = nameField(was);
  const before = k ? kindIcon(k) : "tag";
  let mark = before;
  name.id = "group-name";
  name.maxLength = 30;
  name.setAttribute("aria-label", tr("group-name"));
  if (k && !isOwn(k)) {
    name.required = false;
    name.placeholder = tr("kind-" + k);
  }
  const bad = el("div", { class: "warned", role: "alert" });
  const slash = slashNote("slash-group");
  name.addEventListener("input", () => {
    bad.textContent = "";
    slash.show(name.value);
  });
  slash.show(was);
  const taken = (v) =>
    [
      ...targetsOf()
        .filter((x) => x !== k)
        .map(kindName),
      ...Object.keys(GROUPS).map(groupName),
    ].some((x) => x.toLowerCase() === v.toLowerCase());
  const v = await ask(
    tr(k ? "group-edit" : "group-new"),
    [
      el("div", { class: "lab" }, tr("group-name"), name, bad, slash.n),
      el(
        "div",
        { class: "lab" },
        tr("icon"),
        iconPick(before, (x) => {
          mark = x;
        }),
      ),
      !k && el("div", { class: "dim" }, tr(sender ? "group-new-with" : "group-new-note", { sender })),
    ],
    tr(k ? "save" : "group-make"),
    () => {
      const t = name.value.trim();
      if (taken(t)) {
        bad.textContent = tr("srv-name-used");
        name.focus();
        return undefined;
      }
      return { t };
    },
  );
  if (!v) return;
  // The default name and icon of a built-in group are not saved, so they follow the language.
  const Title = !isOwn(k) && k && v.t === tr("kind-" + k) ? "" : v.t;
  const Icon = mark === BUILTIN[k] ? "" : mark;
  let made = "";
  await run(
    "group/save",
    { Name: k, Title, Icon },
    () => (sender && !k ? "" : tr(k ? "saved" : "group-made", { name: v.t })),
    (r) => {
      made = r;
    },
  );
  if (!made || k) return;
  if (sender) return run("group", { Sender: sender, To: made, Pattern: pat }, () => `${sender}: ${v.t}`);
  pref("kinds", "1");
  app.builtinEdit = made;
  location.hash = encodeURIComponent("rules/built");
  page.renderSide();
  page.renderList();
  const row = document.querySelector(`[data-rule="${made}"]`);
  row?.scrollIntoView({ block: "nearest" });
  row?.querySelector(".tokens button")?.focus();
}
export async function removeGroup(k) {
  const b = ruleOf(k);
  const name = kindName(k);
  const n = b.also.length + b.except.length + app.state.rules.filter((r) => r.action === "group:" + k).length;
  if (
    !(await ask(
      tr("group-remove-ask", { name }),
      [el("div", {}, tr("group-remove-note")), n > 0 && el("div", { class: "dim" }, tr("group-remove-rules", { n }))],
      tr("group-remove"),
      () => true,
      true,
    ))
  )
    return;
  if (parse().sub === k) location.hash = encodeURIComponent(pageOf(GROUP.PROTECTED));
  return run("group/remove", { Name: k }, () => tr("group-removed", { name }));
}
export const groupItems = (k) => [
  { icon: "edit", text: tr("group-edit"), run: () => editGroup(k) },
  {
    icon: "rules",
    text: tr("group-words"),
    run: () => {
      app.builtinEdit = k;
      location.hash = encodeURIComponent("rules/built");
    },
  },
  ...(isOwn(k) ? [{ icon: "remove", text: tr("group-remove"), run: () => removeGroup(k), line: true }] : []),
];
