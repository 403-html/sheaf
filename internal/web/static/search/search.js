import { el, iconBtn } from "../base/ui.js";
import { searchBox } from "../core/route.js";
import { $ } from "../core/state.js";
import { search } from "./offer.js";

const wipe = iconBtn(
  "close",
  "",
  () => {
    searchBox.value = "";
    search();
    searchBox.focus();
  },
  "wipe",
);
wipe.addEventListener("pointerdown", (event) => event.preventDefault());
$("#find").append(wipe, el("kbd", { class: "slash", "aria-hidden": "true" }, "/"));
