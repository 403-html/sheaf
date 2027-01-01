// Made-up data, as the server gives it. A test says only what it needs.
import { GROUP } from "../static/base/values.js";
import { app, chosen, selected } from "../static/core/state.js";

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
export const mail = (id, more) => ({
  id,
  key: "a",
  group: GROUP.PEOPLE,
  account: 1,
  addr: "anna@y.example",
  name: "Anna",
  subject: `Mail ${id}`,
  date: id,
  seen: true,
  folder: "",
  ...more,
});
// Opens a page of the app, without the event for it.
export const visit = (address) => {
  location.hash = "#" + encodeURIComponent(address);
};
export function start(state) {
  location.hash = "";
  chosen.clear();
  selected.clear();
  document.querySelector("dialog")?.close();
  app.queue = [];
  Object.assign(app, {
    state: usual(state),
    account: 0,
    mails: { items: [], total: 0 },
    current: null,
    sorts: null,
    seekSorts: {},
    seek: "",
    cameFrom: "",
    query: "",
    compose: null,
    scanning: false,
    busy: 0,
    doing: "",
  });
}
