import { tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { look, pref, wide } from "./look.js";
import { $, app } from "./state.js";

const light = matchMedia("(prefers-color-scheme: light)");
export function applyLook() {
  const { theme, density, size, reader } = look();
  Object.assign(document.documentElement.dataset, {
    theme: theme === "system" ? (light.matches ? "light" : "dark") : theme,
    density,
    size,
    reader,
  });
  setSplit(app.state?.prefs.split);
  arrange();
}
light.addEventListener("change", applyLook);
// The width of the list in percent. Empty means the default.
export const split = $("#split");
const panes = $("#panes");
function setSplit(v) {
  v ? panes.style.setProperty("--split", v + "%") : panes.style.removeProperty("--split");
  const now = Math.round(($("#list").offsetWidth / panes.offsetWidth) * 100);
  if (now) split.setAttribute("aria-valuenow", now);
}
const keepSplit = (px) => {
  // the same limits as in the CSS
  const w = panes.offsetWidth;
  const v = ((Math.max(300, Math.min(w - 400, px)) / w) * 100).toFixed(1);
  setSplit(v);
  return v;
};
split.addEventListener("pointerdown", (e) => {
  if (e.button) return;
  e.preventDefault();
  split.setPointerCapture(e.pointerId);
  split.classList.add("on");
  const off = e.clientX - split.offsetLeft;
  let v;
  split.onpointermove = (e) => {
    v = keepSplit(e.clientX - off);
  };
  split.onpointerup = split.onpointercancel = () => {
    split.onpointermove = split.onpointerup = split.onpointercancel = null;
    split.classList.remove("on");
    if (v) pref("split", v);
  };
});
split.addEventListener("dblclick", () => {
  setSplit("");
  pref("split", "");
});
split.addEventListener("keydown", (e) => {
  const step = { ArrowLeft: -24, ArrowRight: 24 }[e.key];
  if (step) {
    e.preventDefault();
    pref("split", keepSplit($("#list").offsetWidth + step));
  }
});
// The open mail and the draft share the space: next to each other, or one above the other.
const desk = $("#desk");
export const cut = $("#cut");
const dock = $("#dock");
const SIDES = { left: "right", right: "left", above: "below", below: "above" };
const fits = () => ({ beside: desk.offsetWidth >= 720, stacked: desk.offsetHeight >= 420 });
// Where the mail goes. Without a choice of the user, the space decides.
function sideOf() {
  const { beside, stacked } = fits();
  const p = app.state?.prefs.place || (desk.offsetWidth >= 900 ? "left" : "above");
  const side = p === "left" || p === "right";
  if (side && !beside) return p === "left" ? "above" : "below";
  if (!side && !stacked && beside) return p === "above" ? "left" : "right";
  return p;
}
export const beside = () => {
  if (app.compose) app.compose.alone = false;
};
// Shows the panels that have something in them. In a narrow window, a small draft is a bar at the bottom.
export function arrange() {
  const mail = !!(app.current || app.maker) && !app.compose?.alone;
  const small = !!app.compose?.small;
  const is = { open: mail || app.compose, mail, small, narrow: !wide() };
  for (const [k, on] of Object.entries(is)) panes.classList.toggle(k, !!on);
  $("#read").hidden = !mail;
  $("#draft").hidden = !app.compose;
  dock.hidden = !small;
  desk.classList.toggle("both", mail && !!app.compose);
  desk.dataset.place = sideOf();
  setCut(app.state?.prefs.cut);
  if (small)
    dock.replaceChildren(
      icon("drafts"),
      el("span", { class: "cut" }, app.compose.subject.trim() || tr("no-subject")),
      el("span", { class: "dim" }, tr("draft-back")),
    );
}
function setCut(v) {
  v ? desk.style.setProperty("--mail", v + "%") : desk.style.removeProperty("--mail");
  cut.setAttribute("aria-valuenow", Math.round(v || 50));
}
const upright = () => ["left", "right"].includes(desk.dataset.place);
const mailSize = () => $("#read")[upright() ? "offsetWidth" : "offsetHeight"];
const keepCut = (px) => {
  // the same limits as in the CSS
  const all = desk[upright() ? "offsetWidth" : "offsetHeight"];
  const [least, rest] = upright() ? [340, 340] : [150, 200];
  const v = ((Math.max(least, Math.min(all - rest, px)) / all) * 100).toFixed(1);
  setCut(v);
  return v;
};
cut.addEventListener("pointerdown", (e) => {
  if (e.button) return;
  e.preventDefault();
  cut.setPointerCapture(e.pointerId);
  cut.classList.add("on");
  const at = (e) => (upright() ? e.clientX : e.clientY);
  const from = at(e);
  const size = mailSize();
  const way = ["left", "above"].includes(desk.dataset.place) ? 1 : -1;
  let v;
  cut.onpointermove = (e) => {
    v = keepCut(size + (at(e) - from) * way);
  };
  cut.onpointerup = cut.onpointercancel = () => {
    cut.onpointermove = cut.onpointerup = cut.onpointercancel = null;
    cut.classList.remove("on");
    if (v) pref("cut", v);
  };
});
cut.addEventListener("dblclick", () => {
  pref("cut", "");
  pref("place", "");
  arrange();
});
cut.addEventListener("keydown", (e) => {
  const step = (upright() ? { ArrowLeft: -24, ArrowRight: 24 } : { ArrowUp: -24, ArrowDown: 24 })[e.key];
  if (step) {
    e.preventDefault();
    pref("cut", keepCut(mailSize() + step * (["left", "above"].includes(desk.dataset.place) ? 1 : -1)));
  }
});
// A handle moves the mail or the draft to another side. The other one takes the space that is left.
const putAt = (pane, side) => {
  pref("place", pane === "read" ? side : SIDES[side]);
  arrange();
};
const sideNow = (pane) => (pane === "read" ? desk.dataset.place : SIDES[desk.dataset.place]);
function mover(pane) {
  const can = () => {
    const { beside, stacked } = fits();
    return Object.keys(SIDES).filter((s) => (s === "left" || s === "right" ? beside : stacked || !beside));
  };
  const down = (e) => {
    if (e.button) return;
    e.preventDefault();
    btn.focus();
    btn.setPointerCapture(e.pointerId);
    let side = "";
    let moved = false;
    const end = (save) => {
      btn.onpointermove = btn.onpointerup = btn.onpointercancel = btn.onlostpointercapture = null;
      document.body.classList.remove("dragging");
      $("#" + pane).classList.remove("lifted");
      delete desk.dataset.drop;
      if (save) putAt(pane, moved ? side : SIDES[sideNow(pane)]); // a click swaps the two
    };
    btn.onpointermove = (m) => {
      if (!moved && Math.hypot(m.clientX - e.clientX, m.clientY - e.clientY) < 6) return;
      moved = true;
      const r = desk.getBoundingClientRect();
      const x = (m.clientX - r.left) / r.width;
      const y = (m.clientY - r.top) / r.height;
      const near = { left: x, right: 1 - x, above: y, below: 1 - y };
      side = can().sort((a, b) => near[a] - near[b])[0];
      document.body.classList.add("dragging");
      $("#" + pane).classList.add("lifted");
      desk.dataset.drop = side;
    };
    btn.onpointerup = () => end(true);
    btn.onpointercancel = btn.onlostpointercapture = () => end(false);
    btn.stop = () => {
      if (!btn.onpointermove) return false;
      end(false);
      return true;
    };
  };
  const key = (e) => {
    if (e.key === "Escape" && btn.stop?.()) {
      e.preventDefault();
      return e.stopPropagation();
    }
    const side =
      e.key === "Enter" || e.key === " "
        ? SIDES[sideNow(pane)]
        : { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "above", ArrowDown: "below" }[e.key];
    if (!side) return;
    e.preventDefault();
    e.stopPropagation();
    if (can().includes(side)) putAt(pane, side);
  };
  const btn = el(
    "button",
    {
      type: "button",
      class: "grip mover",
      "aria-label": tr(pane === "read" ? "mover-mail" : "mover-draft"),
      "data-tip": tr("mover-tip"),
      onpointerdown: down,
      onkeydown: key,
    },
    icon("grip"),
  );
  return btn;
}
// Each view draws its own top bar, so the handle comes after it.
for (const pane of ["read", "draft"])
  new MutationObserver(() => {
    const bar = $(`#${pane} > .bar`);
    if (bar && !bar.querySelector(".mover")) bar.prepend(mover(pane));
  }).observe($("#" + pane), { childList: true });
dock.addEventListener("click", () => {
  app.compose.small = false;
  arrange();
  $("#draft form").text.focus();
});
new ResizeObserver(() => {
  if (app.state) arrange();
}).observe(panes);
