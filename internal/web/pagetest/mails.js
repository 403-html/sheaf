// Made-up data, as the server gives it. A test says only what it needs.
import { app } from "../static/core/state.js";

export const account = (id, name, more) => ({ id, name, folders: [], lastScan: 1, lastError: "", ...more });
export const group = (number, counts, more) => ({
  key: `${number}-${more?.reasons ?? ""}`,
  group: number,
  reasons: [],
  counts,
  unread: {},
  starred: {},
  sender: "news@shop.example",
  name: "Shop",
  pattern: "",
  examples: ["Hello"],
  decisions: {},
  ...more,
});
export const usual = (state) => ({
  accounts: [account(1, "Work"), account(2, "Private")],
  prefs: {},
  builtins: [],
  rows: [],
  batches: [],
  fresh: {},
  unsubs: 0,
  ...state,
});
export const button = (place, text) =>
  [...place.querySelectorAll("button")].find((one) =>
    (one.getAttribute("aria-label") ?? one.textContent).startsWith(text),
  );
export function start(state) {
  location.hash = "";
  document.querySelector("dialog")?.close();
  app.queue = [];
  Object.assign(app, {
    state: usual(state),
    account: 0,
    query: "",
    compose: null,
    scanning: false,
    busy: 0,
    doing: "",
  });
}
