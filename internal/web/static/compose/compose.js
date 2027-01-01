import { bare, dateOf } from "../base/format.js";
import { locale, srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, toast, toastBox } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { unsafeMail } from "../core/links.js";
import { folder, inDrafts, isMine, roleIn, sourceOf } from "../core/route.js";
import { $, app, page } from "../core/state.js";
import { loadContacts } from "./contacts.js";

const WAIT_NOTE = 400; // milliseconds, then a message says that it takes time

const savedText = ({ saving, savedAt }) => {
  if (saving) return tr("draft-saving");
  if (!savedAt) return "";
  const time = new Date(savedAt).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  return tr("draft-saved-at", { time });
};
// The mail as text. If it is not the same as at the start, there is something to save.
const stampOf = (mail) =>
  JSON.stringify([
    mail.to,
    mail.cc,
    mail.bcc,
    mail.subject,
    mail.text,
    mail.files.map((file) => file.name + file.size),
  ]);
export const has = (draft) => stampOf(draft) !== draft.start;
// The parts of a draft that the server knows. The rest is only for the page.
const SENT_PARTS = ["account", "to", "cc", "bcc", "subject", "text", "replyTo", "draft", "forward"];
const written = (draft) => {
  const { files } = draft;
  const mail = Object.fromEntries(SENT_PARTS.map((part) => [part, draft[part]]));
  const form = new FormData();
  const old = (key) => files.map((file) => file[key]).filter((value) => value !== undefined);
  form.append("mail", JSON.stringify({ ...mail, keep: old("keep"), take: old("take") }));
  for (const file of files) if (file.file) form.append("file", file.file, file.name);
  return form;
};
const endCompose = () => {
  app.compose = null;
  $("#draft").dataset.stamp = "";
};
// Saves and goes on writing. The next save replaces this draft.
export async function saveDraft() {
  const draft = app.compose;
  if (!draft || draft.sending || draft.saving || leaving || !has(draft) || blank(draft)) return;
  const files = draft.files;
  const stamp = stampOf(draft);
  draft.saving = api("draft/save", written(draft));
  showSave();
  try {
    const row = await draft.saving;
    if (row.note) toast(srv(row.note), { bad: true });
    if (app.compose !== draft) return;
    // Without the new draft, a second save would make a copy. That is better than to lose new text.
    if (!row.draft && stampOf(draft) === stamp) {
      toast(tr("draft-saved"));
      endCompose();
      page.renderList();
      return page.renderRead();
    }
    draft.start = stamp;
    draft.savedAt = Date.now();
    if (!row.draft) {
      if (files.every((file) => file.keep === undefined)) draft.draft = 0; // the old files come from the old draft
      return;
    }
    draft.draft = row.draft;
    files.forEach((file, keep) => {
      delete file.file;
      delete file.take;
      file.keep = keep;
    });
  } catch (error) {
    toast(srv(error.message), { bad: true });
  } finally {
    draft.saving = null;
    showSave();
  }
  if (inDrafts()) await page.refresh();
}
export function showSave() {
  const draft = app.compose;
  const form = $("#draft form.compose");
  if (!draft || !form) return;
  $("#draft .keep").disabled = !!draft.saving || !has(draft) || blank(draft);
  $("#draft .writer").disabled = !!(draft.replyTo || draft.draft || draft.saving);
  $("#draft .saved").textContent = savedText(draft);
}
let leaving = null;
// The answer is "save", "drop", or "" to go on writing. The account of the mail gets the draft.
function askSave(draft, error) {
  return new Promise((done) => {
    let answer = "";
    const account = app.state.accounts.find((one) => one.id === draft.account);
    const title = tr(draft.draft ? "leave-changes" : "leave-draft");
    const pick = (choice) => () => {
      answer = choice;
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
        el("div", {}, tr("leave-where", { account: account?.fromAddr || account?.name || "" })),
        el("div", { class: "dim" }, tr(draft.draft ? "leave-old" : "leave-gone")),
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
const blank = (draft) =>
  !draft.draft &&
  !draft.files.length &&
  ![draft.to, draft.cc, draft.bcc, draft.subject, draft.text].some((text) => text?.trim());
// Leaving asks before it saves. If saving fails, it asks again and shows why.
export function leaveCompose() {
  return (leaving ??= (async () => {
    const draft = app.compose;
    if (!draft) return true;
    if (draft.sending) return false;
    await draft.saving?.catch(() => {});
    await null; // the save above ends first
    if (app.compose !== draft) return !app.compose;
    for (let error = ""; has(draft) && !blank(draft);) {
      const answer = await askSave(draft, error);
      if (!answer) return false;
      if (answer === "drop") break;
      $("#draft form").inert = true;
      try {
        const row = await api("draft/save", written(draft));
        toast(srv(row.note) || tr("draft-saved"), { bad: !!row.note });
        break;
      } catch (problem) {
        error = srv(problem.message);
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
  const draft = app.compose;
  if (draft.saving) return;
  if (
    ((has(draft) && !blank(draft)) || draft.draft) &&
    !(await ask({
      title: tr("discard-ask"),
      body: [el("div", {}, tr(draft.draft ? "discard-trash" : "leave-gone"))],
      yes: tr("discard"),
      danger: true,
    }))
  )
    return;
  if (toastBox.className === "bad") toast("");
  try {
    if (draft.draft) {
      await api("draft/drop", { ID: draft.draft });
      toast(tr("done-deleted", { n: 1 }));
    }
  } catch (error) {
    return toast(srv(error.message), { bad: true });
  }
  endCompose();
  if (inDrafts()) await page.refresh();
  else page.render();
}
export async function write(draft = {}) {
  if (!app.state.accounts.length || !(await leaveCompose())) return false;
  const again = draft.start !== undefined;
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
    ...draft,
    alone: true,
    small: false,
  };
  if (!again && !draft.draft && !draft.copied) {
    app.compose.sign = signOf(app.compose.account);
    app.compose.text = app.compose.sign + app.compose.text;
  }
  if (!again) app.compose.start = stampOf(app.compose);
  loadContacts();
  $("#draft").dataset.stamp = "";
  page.renderList();
  page.renderRead();
  const form = $("#draft form");
  if (!draft.draft && !draft.copied) {
    form.text.setSelectionRange(0, 0);
    form.text.scrollTop = 0;
  }
  (draft.replyTo || app.compose.to ? form.text : form.to).focus();
  return true;
}
// The signature is a normal part of the text, so the user can change it in each mail.
const signOf = (id) => {
  const sign = (app.state.prefs["sign:" + id] ?? "").trim();
  return sign && "\n\n-- \n" + sign;
};
// Another account brings its own signature, if the old one is still as it was.
export function signAgain(draft, id) {
  const next = signOf(id);
  const old = draft.sign;
  const clean = !has(draft);
  const mark = old || draft.quoted;
  const place = mark ? draft.text.lastIndexOf(mark) : draft.text.length;
  draft.account = id;
  if (place < 0 || next === old || draft.copied) return;
  draft.text = draft.text.slice(0, place) + next + draft.text.slice(place + old.length);
  draft.sign = next;
  if (clean) draft.start = stampOf(draft);
  const field = $("#draft form").text;
  field.value = draft.text;
  field.setSelectionRange(0, 0);
  showSave();
}
export function reply(all) {
  const mail = app.current;
  const body = mail?.body;
  if (!body || unsafeMail(mail)) return;
  const ownAccount = app.state.accounts.find((account) => account.id === mail.account);
  const mine = [ownAccount.fromAddr, ownAccount.username].map((address) => address.toLowerCase());
  const own = mine.includes(mail.addr.toLowerCase());
  const to = own ? body.to : body.replyTo;
  const seen = new Set([...mine, ...to.map(bare)]);
  const copies = all
    ? [...(own ? [] : body.to), ...body.cc].filter((address) => !seen.has(bare(address)) && seen.add(bare(address)))
    : [];
  const day = dateOf(mail.date).toLocaleString(locale(), {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
  write({
    account: mail.account,
    to: to.join(", "),
    cc: copies.join(", "),
    subject: /^(re|aw|odp)\s*:/i.test(mail.subject) ? mail.subject : "Re: " + mail.subject,
    replyTo: mail.id,
    text:
      `\n\n${day}, ${own ? ownAccount.fromAddr : mail.name || mail.addr}:\n` +
      body.text
        .trim()
        .split(/\r?\n/)
        .map((line) => ">" + (line.startsWith(">") ? "" : " ") + line)
        .join("\n"),
  });
}
export async function forward() {
  const mail = app.current;
  const body = mail?.body;
  if (!body || copying || unsafeMail(mail)) return;
  copying = true;
  try {
    const { text, lost } = await sourceOf(mail);
    const line = (key, value) => value && `${key === "Cc" ? key : tr(key)}: ${value}`;
    const from = mail.name && mail.name !== mail.addr && !isMine(mail) ? `${mail.name} <${mail.addr}>` : mail.addr;
    const quoted =
      [
        "",
        "",
        `---------- ${tr("forwarded")} ----------`,
        line("col-from", from),
        line("col-date", dateOf(mail.date).toLocaleString(locale(), { dateStyle: "long", timeStyle: "short" })),
        line("col-subject", mail.subject),
        line("to", body.to.join(", ")),
        line("Cc", body.cc.join(", ")),
      ]
        .filter((entry, i) => i < 2 || entry)
        .join("\n") +
      "\n\n" +
      text;
    if (app.current === mail)
      await write({
        account: mail.account,
        subject: /^(fwd?|wg|pd)\s*:/i.test(mail.subject) ? mail.subject : "Fwd: " + mail.subject,
        text: quoted,
        quoted,
        lost,
        forward: mail.id,
        files: body.files.map((file, take) => ({ take, name: file.name, size: file.size })),
      });
  } catch (error) {
    toast(srv(error.message), { bad: true });
  } finally {
    copying = false;
  }
}
let copying = false;
export async function similar() {
  const mail = app.current;
  const body = mail?.body;
  const line = (people) => people.join(", ");
  if (!body || copying || !isMine(mail)) return;
  copying = true;
  const slow = setTimeout(() => toast(tr("copy-wait")), WAIT_NOTE);
  try {
    await write({
      account: mail.account,
      copied: mail.date,
      to: line(body.to),
      cc: line(body.cc),
      bcc: line(body.bcc),
      subject: mail.subject,
      ...(await sourceOf(mail)),
      noFiles: body.files.length > 0,
    });
  } catch (error) {
    toast(srv(error.message), { bad: true });
  } finally {
    clearTimeout(slow);
    copying = false;
  }
}
// The server keeps the mail for some seconds, so the user can still stop it. It also goes out if the page is closed.
export async function send() {
  const draft = app.compose;
  const btn = $("#draft .send");
  if (!draft || draft.sending || draft.saving || leaving) return;
  btn.disabled = draft.sending = true;
  let row;
  try {
    row = await api("send", written(draft));
  } catch (error) {
    toast(srv(error.message), { bad: true });
    btn.disabled = draft.sending = false;
    return;
  }
  draft.sending = false;
  endCompose();
  page.renderList();
  page.renderRead();
  app.outgoing++;
  let stopping = null; // the answer to "Undo" can come after the answer to "send/wait"
  const undo = () => (stopping = stopSend(row.id, draft));
  toast(tr("sending-now"), { stay: true, time: row.ms, undo });
  try {
    const done = await api("send/wait?id=" + row.id);
    if (await stopping) return;
    app.contacts = null;
    toast(srv(done.note) || tr("sent"), { bad: !!done.note });
    if ((draft.draft && inDrafts()) || roleIn(folder()) === "sent") await page.refresh();
  } catch (error) {
    if (!(await stopping)) await reopen(draft, srv(error.message), true);
  } finally {
    app.outgoing--;
  }
}
// True if the mail did not go out. Then it is in the editor again.
async function stopSend(id, draft) {
  try {
    if (await api("send/stop", { ID: id })) {
      await reopen(draft, tr("send-stopped"));
      return true;
    }
    toast(tr("send-late"), { bad: true });
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
  return false;
}
// Brings a mail back to the editor. If another mail is open there, the message keeps a way back.
async function reopen(draft, text, bad) {
  if (await write(draft)) toast(text, { bad });
  else toast(text, { bad: true, act: [tr("write-on"), () => reopen(draft, text, bad)] });
}
