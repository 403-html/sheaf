import { tr } from "../base/l10n.js";
import { el, icon } from "../base/ui.js";
import { look, pref, wide } from "./look.js";
import { $, app } from "./state.js";

// The same limits as in the CSS, in pixels.
const LIST_LEAST = 300;
const READ_LEAST = 400;
const BESIDE = 720;
const STACKED = 420;
const ROOMY = 900; // from here on, two mails start next to each other
const UPRIGHT_LEAST = { mail: 340, draft: 340 };
const LYING_LEAST = { mail: 150, draft: 200 };
const ALL = 100; // percent
const HALF = ALL / 2;
const DRAG_START = 6; // pixels, less is a click

const light = matchMedia("(prefers-color-scheme: light)");
export function applyLook() {
  const { theme, density, size, reader } = look();
  const system = light.matches ? "light" : "dark";
  Object.assign(document.documentElement.dataset, {
    theme: theme === "system" ? system : theme,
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
function setSplit(percent) {
  if (percent) panes.style.setProperty("--split", percent + "%");
  else panes.style.removeProperty("--split");
  const now = Math.round(($("#list").offsetWidth / panes.offsetWidth) * ALL);
  if (now) split.setAttribute("aria-valuenow", now);
}
const keepSplit = (pixels) => {
  const width = panes.offsetWidth;
  const percent = ((Math.max(LIST_LEAST, Math.min(width - READ_LEAST, pixels)) / width) * ALL).toFixed(1);
  setSplit(percent);
  return percent;
};
split.addEventListener("pointerdown", (event) => {
  if (event.button) return;
  event.preventDefault();
  split.setPointerCapture(event.pointerId);
  split.classList.add("on");
  const off = event.clientX - split.offsetLeft;
  let percent;
  split.onpointermove = (move) => {
    percent = keepSplit(move.clientX - off);
  };
  split.onpointerup = split.onpointercancel = () => {
    split.onpointermove = split.onpointerup = split.onpointercancel = null;
    split.classList.remove("on");
    if (percent) pref("split", percent);
  };
});
split.addEventListener("dblclick", () => {
  setSplit("");
  pref("split", "");
});
split.addEventListener("keydown", (event) => {
  const step = { ArrowLeft: -24, ArrowRight: 24 }[event.key];
  if (step) {
    event.preventDefault();
    pref("split", keepSplit($("#list").offsetWidth + step));
  }
});
// The open mail and the draft share the space: next to each other, or one above the other.
const desk = $("#desk");
export const cut = $("#cut");
const dock = $("#dock");
const SIDES = { left: "right", right: "left", above: "below", below: "above" };
const fits = () => ({ beside: desk.offsetWidth >= BESIDE, stacked: desk.offsetHeight >= STACKED });
// Where the mail goes. Without a choice of the user, the space decides.
function sideOf() {
  const { beside, stacked } = fits();
  const wanted = app.state?.prefs.place || (desk.offsetWidth >= ROOMY ? "left" : "above");
  const side = wanted === "left" || wanted === "right";
  if (side && !beside) return wanted === "left" ? "above" : "below";
  if (!side && !stacked && beside) return wanted === "above" ? "left" : "right";
  return wanted;
}
export const beside = () => {
  if (app.compose) app.compose.alone = false;
};
// Shows the panels that have something in them. In a narrow window, a small draft is a bar at the bottom.
export function arrange() {
  const mail = !!(app.current || app.maker) && !app.compose?.alone;
  const small = !!app.compose?.small;
  const states = { open: mail || app.compose, mail, small, narrow: !wide() };
  for (const [name, isOn] of Object.entries(states)) panes.classList.toggle(name, !!isOn);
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
function setCut(percent) {
  if (percent) desk.style.setProperty("--mail", percent + "%");
  else desk.style.removeProperty("--mail");
  cut.setAttribute("aria-valuenow", Math.round(percent || HALF));
}
const upright = () => ["left", "right"].includes(desk.dataset.place);
const mailSize = () => $("#read")[upright() ? "offsetWidth" : "offsetHeight"];
const keepCut = (pixels) => {
  const all = desk[upright() ? "offsetWidth" : "offsetHeight"];
  const least = upright() ? UPRIGHT_LEAST : LYING_LEAST;
  const percent = ((Math.max(least.mail, Math.min(all - least.draft, pixels)) / all) * ALL).toFixed(1);
  setCut(percent);
  return percent;
};
cut.addEventListener("pointerdown", (event) => {
  if (event.button) return;
  event.preventDefault();
  cut.setPointerCapture(event.pointerId);
  cut.classList.add("on");
  const pointAt = (pointer) => (upright() ? pointer.clientX : pointer.clientY);
  const from = pointAt(event);
  const size = mailSize();
  const way = ["left", "above"].includes(desk.dataset.place) ? 1 : -1;
  let percent;
  cut.onpointermove = (move) => {
    percent = keepCut(size + (pointAt(move) - from) * way);
  };
  cut.onpointerup = cut.onpointercancel = () => {
    cut.onpointermove = cut.onpointerup = cut.onpointercancel = null;
    cut.classList.remove("on");
    if (percent) pref("cut", percent);
  };
});
cut.addEventListener("dblclick", () => {
  pref("cut", "");
  pref("place", "");
  arrange();
});
cut.addEventListener("keydown", (event) => {
  const step = (upright() ? { ArrowLeft: -24, ArrowRight: 24 } : { ArrowUp: -24, ArrowDown: 24 })[event.key];
  if (step) {
    event.preventDefault();
    pref("cut", keepCut(mailSize() + step * (["left", "above"].includes(desk.dataset.place) ? 1 : -1)));
  }
});
// A handle moves the mail or the draft to another side. The other one takes the space that is left.
const putAt = (pane, side) => {
  pref("place", pane === "read" ? side : SIDES[side]);
  arrange();
};
const sideNow = (pane) => (pane === "read" ? desk.dataset.place : SIDES[desk.dataset.place]);
const freeSides = () => {
  const space = fits();
  return Object.keys(SIDES).filter((side) =>
    side === "left" || side === "right" ? space.beside : space.stacked || !space.beside,
  );
};
// The free side that is nearest to the mouse.
function sideAt(event) {
  const rect = desk.getBoundingClientRect();
  const across = (event.clientX - rect.left) / rect.width;
  const height = (event.clientY - rect.top) / rect.height;
  const near = { left: across, right: 1 - across, above: height, below: 1 - height };
  return freeSides().sort((one, two) => near[one] - near[two])[0];
}
const ARROWS = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "above", ArrowDown: "below" };
function mover(pane) {
  const down = (event) => {
    if (event.button) return;
    event.preventDefault();
    btn.focus();
    btn.setPointerCapture(event.pointerId);
    let side = "";
    let moved = false;
    const end = (save) => {
      btn.onpointermove = btn.onpointerup = btn.onpointercancel = btn.onlostpointercapture = null;
      document.body.classList.remove("dragging");
      $("#" + pane).classList.remove("lifted");
      delete desk.dataset.drop;
      if (save) putAt(pane, moved ? side : SIDES[sideNow(pane)]); // a click swaps the two
    };
    btn.onpointermove = (move) => {
      if (!moved && Math.hypot(move.clientX - event.clientX, move.clientY - event.clientY) < DRAG_START) return;
      moved = true;
      side = sideAt(move);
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
  const key = (event) => {
    if (event.key === "Escape" && btn.stop?.()) {
      event.preventDefault();
      return event.stopPropagation();
    }
    const side = ["Enter", " "].includes(event.key) ? SIDES[sideNow(pane)] : ARROWS[event.key];
    if (!side) return;
    event.preventDefault();
    event.stopPropagation();
    if (freeSides().includes(side)) putAt(pane, side);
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
