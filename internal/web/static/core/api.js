import { tr } from "../base/l10n.js";

export const REMOTE = 100; // mails per load, from the database and from a mail server
export async function api(path, body, signal) {
  const r = await fetch(
    "api/" + path,
    body === undefined
      ? { signal }
      : body instanceof FormData
        ? { method: "POST", body }
        : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  ).catch(() => {
    throw new Error(tr("offline"));
  });
  const text = await r.text();
  let v;
  try {
    v = JSON.parse(text);
  } catch {
    throw new Error(text || r.statusText);
  }
  if (!r.ok) throw new Error(v.error);
  return v;
}
