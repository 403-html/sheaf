import { tr } from "../base/l10n.js";

export const REMOTE = 100; // mails per load, from the database and from a mail server
const sentWith = (body) =>
  body instanceof FormData
    ? { method: "POST", body }
    : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
export async function api(path, body, signal) {
  const answer = await fetch("api/" + path, body === undefined ? { signal } : sentWith(body)).catch(() => {
    throw new Error(tr("offline"));
  });
  const text = await answer.text();
  let value;
  try {
    value = JSON.parse(text);
  } catch {
    throw new Error(text || answer.statusText);
  }
  if (!answer.ok) throw new Error(value.error);
  return value;
}
