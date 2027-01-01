import { srv, tr } from "../base/l10n.js";
import { el, icon, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { applyLook } from "../core/panes.js";
import { app, page } from "../core/state.js";
import { option, section } from "./parts.js";

const MAX_SIZE = 3e6; // bytes, the same as in window.go

export function transfer() {
  const pick = el("input", {
    type: "file",
    accept: ".sheaf",
    hidden: true,
    onchange: async (event) => {
      const file = event.target.files[0];
      event.target.value = "";
      if (file) importFile(file.size > MAX_SIZE ? "" : await file.text());
    },
  });
  if (app.state.window)
    api("window/given", {}).then(
      (text) => text && importFile(text),
      () => {},
    );
  return el(
    "div",
    { class: "sheet" },
    section(
      tr("tab-transfer"),
      option(
        tr("export"),
        el("button", { type: "button", class: "btn", onclick: exportFile }, tr("export-do")),
        tr("export-about"),
      ),
      option(
        tr("import"),
        el("button", { type: "button", class: "btn", onclick: () => pick.click() }, tr("import-do")),
        tr("import-about"),
      ),
    ),
    pick,
  );
}
function exportFile() {
  if (!app.state.window) return el("a", { href: "api/export", download: "" }).click();
  api("window/export", {}).then(
    (name) => toast(tr("saved-file", { name })),
    (error) => toast(srv(error.message), { bad: true }),
  );
}
// Shows what the file changes, before it changes anything.
async function importFile(File) {
  const parts = { Settings: true, Groups: true, Rules: true };
  const found = el("ul", {});
  const safe = el("div", { class: "alarm", hidden: true });
  let round = 0;
  let some = false;
  const show = async () => {
    const mine = ++round;
    const result = await api("import", { File, ...parts });
    if (mine !== round) return;
    some = result.settings + result.groups.length + result.changed + result.rules + result.other > 0;
    found.replaceChildren(
      ...[
        result.settings && tr("import-settings", { n: result.settings }),
        result.groups.length && tr("import-groups", { list: result.groups.join(", ") }),
        result.changed && tr("import-changed", { n: result.changed }),
        result.rules && tr("import-rules", { n: result.rules }),
        result.other && tr("import-other", { n: result.other }),
        result.spam && tr("import-spam", { n: result.spam }),
        result.skipped && tr("import-skipped", { n: result.skipped }),
        !some && tr("import-same"),
      ]
        .filter(Boolean)
        .map((text) => el("li", {}, text)),
    );
    safe.hidden = !result.safe.length;
    safe.replaceChildren(icon("suspicious"), el("div", {}, tr("import-safe", { list: result.safe.join(", ") })));
  };
  try {
    await show();
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  const line = (key, text) =>
    el(
      "label",
      { class: "sure" },
      el("input", {
        type: "checkbox",
        class: "tick",
        checked: true,
        "data-part": key,
        onchange: (event) => {
          parts[key] = event.target.checked;
          show().catch((error) => toast(srv(error.message), { bad: true }));
        },
      }),
      el("span", {}, text),
    );
  if (
    !(await ask({
      title: tr("import"),
      body: [
        line("Settings", tr("import-part-settings")),
        line("Groups", tr("import-part-groups")),
        line("Rules", tr("import-part-rules")),
        found,
        safe,
        el("div", { class: "dim" }, tr("import-next")),
      ],
      yes: tr("import-go"),
      read: () => some || undefined,
    }))
  )
    return;
  try {
    await api("import", { File, ...parts, Do: true });
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  app.sorts = null;
  await page.loadState();
  await page.applyLang();
  applyLook();
  page.render();
  toast(tr("import-done"));
}
