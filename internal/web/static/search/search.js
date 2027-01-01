import { iconBtn } from "../base/ui.js";
import { q } from "../core/route.js";
import { search } from "./offer.js";

export const wipe = iconBtn(
  "close",
  "",
  () => {
    q.value = "";
    search();
    q.focus();
  },
  "wipe",
);
