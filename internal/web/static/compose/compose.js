import { bare } from "../base/format.js";
import { locale, srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, toast, toastBox } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { unsafeMail } from "../core/links.js";
import { folder, inDrafts, isMine, roleIn, sourceOf } from "../core/route.js";
import { $, app, page } from "../core/state.js";
import { loadContacts } from "./contacts.js";

// The mail as text. If it is not the same as at the start, there is something to save.
const stampOf = (d) => JSON.stringify([d.to, d.cc, d.bcc, d.subject, d.text, d.files.map((f) => f.name + f.size)]);
export const has = (d) => stampOf(d) !== d.start;
const written = (d) => {
  const { start, files, copied, lost, noFiles, sign, quoted, sending, saving, savedAt, alone, small, ...mail } = d;
  const f = new FormData();
  const old = (k) => files.map((x) => x[k]).filter((n) => n !== undefined);
  f.append("mail", JSON.stringify({ ...mail, keep: old("keep"), take: old("take") }));
  for (const x of files) if (x.file) f.append("file", x.file, x.name);
  return f;
};
const endCompose = () => {
  app.compose = null;
  $("#draft").dataset.stamp = "";
};
// Saves and goes on writing. The next save replaces this draft.
export async function saveDraft() {
  const d = app.compose;
  if (!d || d.sending || d.saving || leaving || !has(d) || blank(d)) return;
  const files = d.files;
  const stamp = stampOf(d);
  d.saving = api("draft/save", written(d));
  showSave();
  try {
    const r = await d.saving;
    if (r.note) toast(srv(r.note), { bad: true });
    if (app.compose !== d) return;
    // Without the new draft, a second save would make a copy.
    if (!r.draft) {
      toast(tr("draft-saved"));
      endCompose();
      page.renderList();
      return page.renderRead();
    }
    d.draft = r.draft;
    d.start = stamp;
    d.savedAt = Date.now();
    files.forEach((f, keep) => {
      delete f.file;
      delete f.take;
      f.keep = keep;
    });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    d.saving = null;
    showSave();
  }
  if (inDrafts()) await page.refresh();
}
export function showSave() {
  const d = app.compose;
  const form = $("#draft form.compose");
  if (!d || !form) return;
  $("#draft .keep").disabled = !!d.saving || !has(d) || blank(d);
  $("#draft .writer").disabled = !!(d.replyTo || d.draft || d.saving);
  $("#draft .saved").textContent = d.saving
    ? tr("draft-saving")
    : d.savedAt
      ? tr("draft-saved-at", {
          time: new Date(d.savedAt).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" }),
        })
      : "";
}
let leaving = null;
// The answer is "save", "drop", or "" to go on writing. The account of the mail gets the draft.
function askSave(d, error) {
  return new Promise((done) => {
    let answer = "";
    const a = app.state.accounts.find((x) => x.id === d.account);
    const title = tr(d.draft ? "leave-changes" : "leave-draft");
    const pick = (v) => () => {
      answer = v;
      box.close();
    };
    const save = el("button", { type: "button", class: "btn", onclick: pick("save") }, tr("leave-save"));
    const box = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        onclose: () => {
          box.remove();
          done(answer);
        },
      },
      el(
        "div",
        { class: "bar" },
        el("h1", { class: "cut" }, title),
        el("span", { class: "grow" }),
        iconBtn("close", tr("leave-stay"), pick("")),
      ),
      el(
        "div",
        { class: "busybox" },
        error && el("div", { class: "alarm" }, icon("suspicious"), el("div", {}, error)),
        el("div", {}, tr("leave-where", { account: a?.fromAddr || a?.name || "" })),
        el("div", { class: "dim" }, tr(d.draft ? "leave-old" : "leave-gone")),
        el(
          "div",
          { class: "opt" },
          el("button", { type: "button", class: "textbtn", onclick: pick("drop") }, tr("leave-drop")),
          el("button", { type: "button", class: "btn quiet", onclick: pick("") }, tr("leave-stay")),
          save,
        ),
      ),
    );
    document.body.append(box);
    box.showModal();
    save.focus();
  });
}
const blank = (d) => !d.draft && !d.files.length && ![d.to, d.cc, d.bcc, d.subject, d.text].some((x) => x?.trim());
// Leaving asks before it saves. If saving fails, it asks again and shows why.
export function leaveCompose() {
  return (leaving ??= (async () => {
    const d = app.compose;
    if (!d) return true;
    if (d.sending) return false;
    await d.saving?.catch(() => {});
    await null; // the save above ends first
    if (app.compose !== d) return !app.compose;
    for (let error = ""; has(d) && !blank(d);) {
      const answer = await askSave(d, error);
      if (!answer) return false;
      if (answer === "drop") break;
      $("#draft form").inert = true;
      try {
        const r = await api("draft/save", written(d));
        toast(srv(r.note) || tr("draft-saved"), { bad: !!r.note });
        break;
      } catch (e) {
        error = srv(e.message);
        $("#draft form").inert = false;
      }
    }
    endCompose();
    if (inDrafts()) await page.refresh();
    return true;
  })().finally(() => {
    leaving = null;
  }));
}
export async function dropCompose() {
  const d = app.compose;
  if (d.saving) return;
  if (
    ((has(d) && !blank(d)) || d.draft) &&
    !(await ask(
      tr("discard-ask"),
      [el("div", {}, tr(d.draft ? "discard-trash" : "leave-gone"))],
      tr("discard"),
      () => true,
      true,
    ))
  )
    return;
  if (toastBox.className === "bad") toast("");
  try {
    if (d.draft) {
      await api("draft/drop", { ID: d.draft });
      toast(tr("done-deleted", { n: 1 }));
    }
  } catch (e) {
    return toast(srv(e.message), { bad: true });
  }
  endCompose();
  inDrafts() ? await page.refresh() : page.render();
}
export async function write(d = {}) {
  if (!app.state.accounts.length || !(await leaveCompose())) return false;
  const again = d.start !== undefined;
  // The editor takes all the space at first. A mail that opens later goes next to it.
  app.compose = {
    account: app.account || app.state.accounts[0].id,
    to: "",
    cc: "",
    bcc: "",
    subject: "",
    text: "",
    replyTo: 0,
    draft: 0,
    forward: 0,
    files: [],
    sign: "",
    ...d,
    alone: true,
    small: false,
  };
  if (!again && !d.draft && !d.copied) {
    app.compose.sign = signOf(app.compose.account);
    app.compose.text = app.compose.sign + app.compose.text;
  }
  if (!again) app.compose.start = stampOf(app.compose);
  loadContacts();
  $("#draft").dataset.stamp = "";
  page.renderList();
  page.renderRead();
  const f = $("#draft form");
  if (!d.draft && !d.copied) {
    f.text.setSelectionRange(0, 0);
    f.text.scrollTop = 0;
  }
  (d.replyTo || app.compose.to ? f.text : f.to).focus();
  return true;
}
// The signature is a normal part of the text, so the user can change it in each mail.
const signOf = (id) => {
  const s = (app.state.prefs["sign:" + id] ?? "").trim();
  return s && "\n\n-- \n" + s;
};
// Another account brings its own signature, if the old one is still as it was.
export function signAgain(d, id) {
  const next = signOf(id);
  const old = d.sign;
  const clean = !has(d);
  const at = old ? d.text.lastIndexOf(old) : d.quoted ? d.text.lastIndexOf(d.quoted) : d.text.length;
  d.account = id;
  if (at < 0 || next === old || d.copied) return;
  d.text = d.text.slice(0, at) + next + d.text.slice(at + old.length);
  d.sign = next;
  if (clean) d.start = stampOf(d);
  const t = $("#draft form").text;
  t.value = d.text;
  t.setSelectionRange(0, 0);
  showSave();
}
export function reply(all) {
  const m = app.current;
  const b = m?.body;
  if (!b || unsafeMail(m)) return;
  const me = app.state.accounts.find((a) => a.id === m.account);
  const mine = [me.fromAddr, me.username].map((x) => x.toLowerCase());
  const own = mine.includes(m.addr.toLowerCase());
  const to = own ? b.to : b.replyTo;
  const seen = new Set([...mine, ...to.map(bare)]);
  const cc = all ? [...(own ? [] : b.to), ...b.cc].filter((x) => !seen.has(bare(x)) && seen.add(bare(x))) : [];
  const day = new Date(m.date * 1000).toLocaleString(locale(), {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
  write({
    account: m.account,
    to: to.join(", "),
    cc: cc.join(", "),
    subject: /^(re|aw|odp)\s*:/i.test(m.subject) ? m.subject : "Re: " + m.subject,
    replyTo: m.id,
    text:
      `\n\n${day}, ${own ? me.fromAddr : m.name || m.addr}:\n` +
      b.text
        .trim()
        .split(/\r?\n/)
        .map((l) => ">" + (l.startsWith(">") ? "" : " ") + l)
        .join("\n"),
  });
}
export async function forward() {
  const m = app.current;
  const b = m?.body;
  if (!b || copying || unsafeMail(m)) return;
  copying = true;
  try {
    const { text, lost } = await sourceOf(m);
    const line = (k, v) => v && `${k === "Cc" ? k : tr(k)}: ${v}`;
    const from = m.name && m.name !== m.addr && !isMine(m) ? `${m.name} <${m.addr}>` : m.addr;
    const quoted =
      [
        "",
        "",
        `---------- ${tr("forwarded")} ----------`,
        line("col-from", from),
        line("col-date", new Date(m.date * 1000).toLocaleString(locale(), { dateStyle: "long", timeStyle: "short" })),
        line("col-subject", m.subject),
        line("to", b.to.join(", ")),
        line("Cc", b.cc.join(", ")),
      ]
        .filter((x, i) => i < 2 || x)
        .join("\n") +
      "\n\n" +
      text;
    if (app.current === m)
      await write({
        account: m.account,
        subject: /^(fwd?|wg|pd)\s*:/i.test(m.subject) ? m.subject : "Fwd: " + m.subject,
        text: quoted,
        quoted,
        lost,
        forward: m.id,
        files: b.files.map((f, take) => ({ take, name: f.name, size: f.size })),
      });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    copying = false;
  }
}
let copying = false;
export async function similar() {
  const m = app.current;
  const b = m?.body;
  const line = (l) => l.join(", ");
  if (!b || copying || !isMine(m)) return;
  copying = true;
  const slow = setTimeout(() => toast(tr("copy-wait")), 400);
  try {
    await write({
      account: m.account,
      copied: m.date,
      to: line(b.to),
      cc: line(b.cc),
      bcc: line(b.bcc),
      subject: m.subject,
      ...(await sourceOf(m)),
      noFiles: b.files.length > 0,
    });
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    clearTimeout(slow);
    copying = false;
  }
}
// The server keeps the mail for some seconds, so the user can still stop it. It also goes out if the page is closed.
export async function send() {
  const d = app.compose;
  const btn = $("#draft .send");
  if (!d || d.sending || d.saving || leaving) return;
  btn.disabled = d.sending = true;
  let r;
  try {
    r = await api("send", written(d));
  } catch (e) {
    toast(srv(e.message), { bad: true });
    btn.disabled = d.sending = false;
    return;
  }
  d.sending = false;
  endCompose();
  page.renderList();
  page.renderRead();
  let stopped = false;
  toast(tr("sending-now"), {
    stay: true,
    time: r.ms,
    undo: async () => {
      try {
        stopped = await api("send/stop", { ID: r.id });
      } catch (e) {
        return toast(srv(e.message), { bad: true });
      }
      stopped ? reopen(d, tr("send-stopped")) : toast(tr("send-late"), { bad: true });
    },
  });
  try {
    const done = await api("send/wait?id=" + r.id);
    if (stopped) return;
    app.contacts = null;
    toast(srv(done.note) || tr("sent"), { bad: !!done.note });
    if ((d.draft && inDrafts()) || roleIn(folder()) === "sent") await page.refresh();
  } catch (e) {
    if (!stopped) reopen(d, srv(e.message), true);
  }
}
// Brings a mail back to the editor. If another mail is open there, the message keeps a way back.
async function reopen(d, text, bad) {
  if (await write(d)) toast(text, { bad });
  else toast(text, { bad: true, act: [tr("write-on"), () => reopen(d, text, bad)] });
}
