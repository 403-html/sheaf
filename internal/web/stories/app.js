// The whole page of the app in a frame, with a made-up server. The frame has a size of its own, like a window.
import { expect, waitFor } from "storybook/test";

import { account, builtin, content, group, mail, usual } from "../pagetest/mails.js";
import { el } from "../static/base/ui.js";
import { GROUP } from "../static/base/values.js";

const MAILS = 1200;
const ROWS = 14;
const WAIT = { timeout: 5000 };
const SHOPS = ["Shop", "Parcels", "Tech Digest", "Energy of the city, with a very long name", "Forum"];

const rowsOf = (number) =>
  Array.from({ length: ROWS }, (_, i) =>
    group(
      number,
      { 1: i + 1, 2: 1 },
      {
        key: `k${number}-${i}`,
        name: `${SHOPS[i % SHOPS.length]} ${i}`,
        sender: `news${i}@shop.example`,
        pattern: number === GROUP.PATTERNS ? "Order * is on its way" : "",
        unread: { 1: 1 },
        starred: { 1: i % 2 },
        newest: MAILS - i,
        latest: "Your order is on its way",
      },
    ),
  );
const mails = Array.from({ length: MAILS }, (_, i) =>
  mail(i + 1, {
    name: `${SHOPS[i % SHOPS.length]} ${i}`,
    addr: "orders-and-news@a-shop-with-a-long-name.example",
    subject: `Mail ${i}: your order is on its way`,
    date: MAILS - i,
  }),
);
const people = { fromAddr: "me@work.example", username: "me@work.example", host: "mail.work.example", port: 993 };
const state = (more) =>
  usual({
    accounts: [account(1, "Work", people), account(2, "Private", people)],
    rows: [GROUP.PATTERNS, GROUP.PEOPLE, GROUP.SPAM, GROUP.PROTECTED].flatMap(rowsOf),
    prefs: { intro: "2" },
    builtins: ["Security", "Bank", "HR", "People", "Suspicious", "Starred"].map((name) => builtin(name)),
    batches: [
      {
        id: 1,
        account: 1,
        title: "Shop: Your order",
        automatic: false,
        to: 0,
        at: 1,
        moved: 3,
        undone: 0,
        folder: "Archive",
      },
    ],
    sites: { on: true, lists: [{ name: "CERT Polska", count: 5, at: 1, error: "" }] },
    used: {},
    logSize: {},
    ...more,
  });
const listing = (query) => {
  const offset = Number(query.get("offset") ?? 0);
  return { total: MAILS, items: mails.slice(offset, offset + Number(query.get("limit"))) };
};
const serverWith = (more) => {
  const known = state(more);
  const answers = {
    state: () => known,
    mails: listing,
    contacts: () => [],
    // The page can load the state again at any time, and then a saved setting must still be there.
    pref: (_, body) => {
      const { Name, Value } = JSON.parse(body);
      known.prefs = { ...known.prefs, [Name]: Value };
    },
    progress: () => "",
    queued: () => 0,
    scan: () => ({ new: 0, archived: 0, spam: 0, deleted: 0, errors: [] }),
    news: () => new Promise(() => {}), // no new mail comes
    "pattern/preview": () => ({ items: mails.slice(0, 3), total: 3 }),
    "sweep/preview": () => ({ items: mails.slice(0, 3), total: 3 }),
  };
  return (name, query, body) => {
    if (answers[name]) return answers[name](query, body);
    if (/^mail\/\d+$/.test(name)) return content({ text: "Hello\n\nYour order is on its way." });
    if (/^mail\/\d+\/thread$/.test(name)) return [];
    if (/^account\/\d+\/folders$/.test(name))
      return { id: 1, all: ["INBOX", "Archive", "Junk", "Shopping"], archive: "Archive", spam: ["Junk"], rulesOff: [] };
    return null;
  };
};

/** The page in a window of this size. "state" changes what the server knows. */
export const appIn = ({ width, height, address = "", state: more }) => {
  const frame = el("iframe", { title: "Sheaf", width, height, src: "/frame/page.html#" + encodeURIComponent(address) });
  Object.assign(frame, { server: serverWith(more), problems: [] });
  return frame;
};

/** What a test does in the page. All waits end with an error if nothing comes. */
export async function opened(canvasElement) {
  const frame = canvasElement.querySelector("iframe");
  const view = () => frame.contentWindow;
  const all = (selector) => [...view().document.querySelectorAll(selector)];
  const isShown = (node) => node?.getClientRects().length > 0;
  const find = (selector, text = "") =>
    all(selector).find((node) => isShown(node) && (node.getAttribute("aria-label") ?? node.textContent).includes(text));
  const wait = (selector, text) =>
    waitFor(() => {
      const node = find(selector, text);
      expect(node, `${selector} ${text ?? ""}`).toBeTruthy();
      return node;
    }, WAIT);
  const gone = (selector) => waitFor(() => expect(find(selector), selector).toBeUndefined(), WAIT);
  const click = async (selector, text) => (await wait(selector, text)).click();
  const goTo = async (address) => {
    view().location.hash = encodeURIComponent(address);
    await wait("#list .bar, #list .sheet");
    await settled();
  };
  const settled = () =>
    new Promise((done) => view().requestAnimationFrame(() => view().requestAnimationFrame(() => setTimeout(done))));
  const size = async (width, height) => {
    Object.assign(frame, { width, height });
    await settled();
  };
  const place = (selector) => find(selector).getBoundingClientRect();
  await wait("#status", "Checked");
  return { frame, view: view(), all, find, wait, gone, click, goTo, size, place, settled };
}

/** Nothing in this part, in its lists, or on the page is wider than its place. */
export const fits = ({ all, view }, selector) => {
  for (const node of all(`${selector}, ${selector} .scroll`))
    expect(node.scrollWidth, `${selector} ${view.location.hash}`).toBeLessThanOrEqual(node.clientWidth + 1);
  expect(view.document.body.scrollWidth).toBeLessThanOrEqual(view.innerWidth);
};
