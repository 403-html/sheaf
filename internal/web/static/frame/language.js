import { setLang, tr } from "../base/l10n.js";
import { cut, split } from "../core/panes.js";
import { $, app, page } from "../core/state.js";

// The texts of index.html. All other texts come with the next render.
export async function applyLang() {
  await setLang(app.state.prefs.lang);
  $("#q").placeholder = tr("search");
  $("#q").setAttribute("aria-label", tr("search"));
  const wipe = $("#find .wipe");
  wipe.setAttribute("aria-label", tr("search-clear"));
  wipe.dataset.tip = tr("search-clear");
  for (const [id, text] of [
    ["side", "nav-mail"],
    ["foot", "nav-tools"],
    ["list", "list"],
    ["read", "mail"],
    ["split", "split"],
    ["draft", "draft"],
    ["cut", "cut"],
  ])
    $("#" + id).setAttribute("aria-label", tr(text));
  page.placeHint.step = "";
  split.dataset.tip = tr("split-tip");
  cut.dataset.tip = tr("cut-tip");
  app.addForm = null;
  $("#read").dataset.stamp = $("#draft").dataset.stamp = "";
}
