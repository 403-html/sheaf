import { api } from "../core/api.js";
import { app } from "../core/state.js";

export const loadContacts = () => {
  app.contacts ??= api("contacts").catch(() => {
    app.contacts = null;
    return [];
  });
};
export const named = (c) => {
  const n = (c.name ?? "").replace(/["\\;]/g, "").trim();
  return !n || n === c.addr ? c.addr : `${/[^\p{L}\p{N} .'-]/u.test(n) ? `"${n}"` : n} <${c.addr}>`;
};
