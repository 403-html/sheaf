# Privacy and safety

## Privacy

- The app connects only to the mail servers that you add, with TLS. An unsubscribe click also connects to the sender.
- When you add an account, the app looks up the servers for your address: at your provider, in the Mozilla list (autoconfig.thunderbird.net) and in DNS. It sends the domain only.
- A scan reads header lines only, with one exception. For spam without an unsubscribe header, it reads the newest mail of each sender to find a link. It opens no link.
- The app reads a mail body when you open the mail, and keeps it in memory only.
- If a mail cannot be sent and the server does not take it as a draft, Sheaf keeps it in `sheaf.db`. The next scan that works moves it to Drafts.
- Mail HTML runs in a sandbox without scripts. Remote images load only when you ask, because they tell the sender that you read the mail.
- Suspicious mail and spam have no links, remote images or downloads.
- A Sheaf from the Releases page asks GitHub for a new version at the start and once a day. The request has no data about you, your mail or your version. As with each request, GitHub sees your IP address. Sheaf downloads the new version only if you click the button or switch on "Update automatically".
- There is no AI and no telemetry.
- On your computer, passwords are in the system keyring. Headers, rules and the undo log are in `sheaf.db` in your user config folder (Linux: `~/.config/sheaf`).
- The window talks to a small server inside Sheaf. It listens only on this computer (port 8425, `-port` changes it) and needs a key from the system keyring.

## Your mail is safe

- The app never deletes mail permanently. It moves mail to the archive, or to the trash when you click Delete. Many providers empty the trash after some time.
- The undo log is written before each move. Undo puts mail back where it was. The bin icon on its page removes old entries. This moves no mail, but you cannot undo those moves after it.
- These mails never move automatically: suspicious senders, people, work (HR, contracts, job applications), banks, health, government, school and security mail.
- Clicks on Archive, Spam and Delete wait 2.5 seconds, then go to the mail server together. "Undo" before that changes nothing on the server.
- "Change group", "Sender is OK", "Not a person" and the removal of rules use the same queue. The page shows the result at once.
- "Not spam" moves mail to the inbox. The undo log does not include this move.
- "Delete always" rules work only in the spam folder. They move spam to the trash, and undo puts it back.
- Starred mail stays in the inbox. Settings, Layout has a switch for this. Mail without a Message-ID also stays, because undo could not find it.
- New stars are off. You can remove a star, and Settings, Layout has a switch to add new ones.
- When you remove an account, its local data and its password go too. Mail stays on the server.
- The app refuses a server that supports neither MOVE nor UIDPLUS.

## Dangerous websites

- Settings, Layout, Safety: Sheaf can warn if a link or the sender of an opened mail is on a public list of dangerous websites. It is off at first. The lists are downloaded in full, so no link leaves your computer.
  - Official lists: [CERT Polska](https://cert.pl/en/warning-list/) and [165 Taiwan](https://data.gov.tw/en/datasets/176455) (Open Government Data License 1.0). A match turns off the links and files of the mail.
  - Community list: [PhishDestroy](https://github.com/phishdestroy/destroylist) (MIT). It is wrong more often, so a match shows only a warning.
