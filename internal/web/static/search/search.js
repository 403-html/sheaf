import { iconBtn } from "../base/ui.js";
import { searchBox } from "../core/route.js";
import { search } from "./offer.js";

export const wipe = iconBtn(
  "close",
  "",
  () => {
    searchBox.value = "";
    search();
    searchBox.focus();
  },
  "wipe",
);
