import { pageOf } from "../base/format.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { app } from "./state.js";

const WIDE = 1080; // pixels, the same as in the CSS

export async function savePref(name, value) {
  const pick = { value, saved: false };
  app.picked.set(name, pick);
  app.state.prefs[name] = value;
  try {
    await api("pref", { Name: name, Value: value });
    pick.saved = true;
  } catch (error) {
    if (app.picked.get(name) === pick) app.picked.delete(name);
    throw error;
  }
}
export const pref = (name, value) => {
  savePref(name, value).catch(() => {}); // the next start shows the old value, and nothing else is lost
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
