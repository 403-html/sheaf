import { api } from "../core/api.js";
import { app } from "../core/state.js";

export const loadContacts = () => {
  app.contacts ??= api("contacts").catch(() => {
    app.contacts = null;
    return [];
  });
};
export const named = (mail) => {
  const name = (mail.name ?? "").replace(/["\\;]/g, "").trim();
  return !name || name === mail.addr
    ? mail.addr
    : `${/[^\p{L}\p{N} .'-]/u.test(name) ? `"${name}"` : name} <${mail.addr}>`;
};
