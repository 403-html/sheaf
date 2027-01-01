// What a person must know about the password, per mail provider.
import { el } from "./ui.js";
import { tr } from "./l10n.js";
const HELP = {
  "imap.gmail.com": ["help-gmail", "https://myaccount.google.com/apppasswords"],
  "imap.mail.me.com": ["help-app", "https://account.apple.com"],
  "imap.mail.yahoo.com": ["help-yahoo", ""],
  "imap.gmx.net": ["help-gmx", ""],
  "imap.wp.pl": ["help-wp", "https://poczta.wp.pl"],
  "poczta.o2.pl": ["help-wp", "https://poczta.o2.pl"],
  "imap.poczta.onet.pl": ["help-onet", "https://pomoc.poczta.onet.pl/hasla-do-aplikacji/5m492k4"],
  "poczta.interia.pl": ["help-interia", "https://poczta.interia.pl"],
  "imap.fastmail.com": ["help-app", "https://app.fastmail.com"],
  "mail.infomaniak.com": ["help-app", "https://manager.infomaniak.com"],
  "imap.mailbox.org": ["help-second", ""],
  "posteo.de": ["help-second", ""],
};
Object.assign(HELP, {
  "imap.gmx.com": HELP["imap.gmx.net"],
  "imap.web.de": HELP["imap.gmx.net"],
  "imap.aol.com": HELP["imap.mail.yahoo.com"],
});
// Providers without a normal mail server for other programs.
const CLOSED = {
  "no-tuta": /@(tuta\.(com|io)|tutanota\.(com|de)|tutamail\.com|keemail\.me)$/i,
  "no-proton": /@(proton\.me|protonmail\.com|pm\.me)$/i,
};
export const closed = (address) => {
  const host = Object.keys(CLOSED).find((pattern) => CLOSED[pattern].test(address));
  return host ? tr(host) : "";
};
export function help(host, app) {
  const [text, url] = HELP[host] ?? [app ? "help-probably" : "help-normal", ""];
  return [
    tr(text),
    url && " ",
    url && el("a", { href: url, target: "_blank", rel: "noopener noreferrer" }, new URL(url).host),
  ].filter(Boolean);
}
