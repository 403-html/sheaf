// What the page knows and shows now. Each part of the page can change it.
export const app = {
  restarting: false, // the user wants the new version, as soon as nothing can get lost
  outgoing: 0, // mails that the user sent and that can still come back
  state: null,
  account: 0,
  busy: 0,
  mails: { items: [], total: 0 },
  current: null,
  cursor: -1,
  query: "",
  seek: "",
  request: 0,
  images: false,
  maker: null, // the open pattern editor
  pager: undefined,
  loading: 0,
  compose: null,
  leaves: [],
  sorts: null,
  // A search starts with the best match on top. A click on a header changes only this search.
  seekSorts: {},
  cameFrom: "", // the list that opened the group, for the back button
  // The mail server also searches the text and the headers of the mails. That is slower, so its
  // results come later. They go below the other results, but above mails that are only similar.
  inside: { at: "" },
  // Back from a group, the list shows the same place, and the row that was open.
  leftAt: null,
  backAt: null,
  queue: [],
  scanning: false,
  // Clicks on "read" and "star" show at once and go to the server together, without a message.
  marks: new Map(),
  picked: new Map(), // settings that an answer with the state can be too old for
  asking: null,
  // People for the "To" field. The list comes once, and again after each sent mail.
  contacts: null,
  arrivedIn: "",
  // The button in the top bar: when the last scan was, what the app does now, or what went wrong. A click scans.
  doing: "",
  builtinEdit: "",
  dragged: null, // the list, the id, and where it goes: before the id "at", or last
  // The form stays the same element, so a redraw keeps the typed text.
  addForm: null,
};

// The parts that draw or load again. main.js fills this, so the parts need no import of each other.
export const page = {};

export const $ = (selector) => document.querySelector(selector);
export const PAGE = 200;
export const selected = new Set();
export const chosen = new Set(); // mails, and rows of a group list
export const sum = (numbers) =>
  app.account ? (numbers[app.account] ?? 0) : Object.values(numbers).reduce((total, number) => total + number, 0);
export const count = (rows, what) => rows.reduce((total, row) => total + sum(row[what]), 0);
