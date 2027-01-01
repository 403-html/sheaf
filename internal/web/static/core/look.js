import { pageOf } from "../base/format.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { app } from "./state.js";

const WIDE = 1080; // pixels, the same as in the CSS

export const pref = (name, value) => {
  app.state.prefs[name] = value;
  api("pref", { Name: name, Value: value }).catch(() => {});
};
// Settings of the layout. Our groups come first, not the list of the provider.
const LOOK = {
  theme: "dark",
  density: "normal",
  size: "normal",
  reader: "beside",
  start: pageOf(GROUP.PATTERNS),
  off: ["archive", "trash", "folders"],
  stars: false,
  quick: false,
  ask: true,
  ours: false,
};
export const look = () => {
  try {
    return { ...LOOK, ...JSON.parse(app.state?.prefs.look ?? "{}") };
  } catch {
    return LOOK;
  }
};
export const home = () => look().start;
export const wide = () => innerWidth > WIDE && look().reader === "beside"; // the list stays next to the mail
