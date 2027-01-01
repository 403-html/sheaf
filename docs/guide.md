# Guide

- [First start](#first-start)
- [The groups](#the-groups)
- [Read and write](#read-and-write)
- [Search](#search)
- [Keys](#keys)
- [Unsubscribe](#unsubscribe)
- [Folders at your provider](#folders-at-your-provider)
- [Take your settings with you](#take-your-settings-with-you)
- [The window](#the-window)

## First start

1. Open Settings > Accounts and add your mail account. Sheaf finds the servers for most addresses.
2. Many providers need an app password, and some need IMAP switched on. The form shows where to find them.
3. Sheaf reads the header lines of your inbox and makes the groups. The first scan of a large inbox can take some minutes.

Sheaf works with each IMAP provider that supports MOVE or UIDPLUS. It scans when the mail server reports new mail, and every 5 minutes. Each scan applies your rules.

To look around first, run `sheaf demo`. It uses made-up mail and no account.

## The groups

| Group      | Mail in it                                                     |
| ---------- | -------------------------------------------------------------- |
| Patterns   | Mails that look alike: only a number, a name or a date changes |
| People     | Mail from real people, one row for each person                 |
| Protected  | Security, work, bank and other mail that rules must not move   |
| Suspicious | Senders that look fake                                         |
| Mixed      | Several mails from a sender, with no pattern                   |
| Single     | One mail from a sender                                         |
| Spam       | Spam from your providers and from your rules                   |

"Whole inbox" has all your mail, whatever the group. [Rules and groups](rules.md) tells how mail gets into a group.

- A small arrow with a number next to a group tells how many unread mails came since you last opened it.

## Read and write

![An open mail next to the list](pictures/mail.png)

- The head of a mail shows the recipients, the group and the place. A click on the recipients shows all details: answer address, sending domain, signature, server checks and mail ID.
- A right click on a group or a mail shows all actions.
- Click an address in a mail to write to it, find its mail or copy it. Addresses in HTML mails are not clickable yet.
- Format a mail with the buttons, or with Markdown: `**bold**`, `*italic*`, `[text](link)`, `- list`. The eye shows a preview. Other mail programs get normal HTML. A mail without formatting goes as plain text.
- Other mail opens next to your draft, so you can copy from it. Drag the dots in the corner to put the mail or the draft on another side. A click on them swaps the two. Drag the line between them to change the size.
- In a small window, the arrow makes the draft a bar at the bottom. Click the bar to go on.
- "Save draft" (Ctrl + S) saves the mail and keeps it open. Each save replaces the older copy.
- When you close a mail with text in it, Sheaf asks if it must save it as a draft. Drafts go to the drafts folder of your mail server. An older copy of a draft goes to the trash.
- "Send similar" on your own mail opens a copy with the same people and text, but without the files. It is saved as a draft only if you change it.
- One mail can have 20 MB of files.
- Drag the line between the list and the open mail to change the width. A double click resets it.
- Writing: "To" suggests people that you know. After "Send" you have 10 seconds to undo. The mail also goes out if you close Sheaf. If it cannot go out, it comes back to the editor, or to your drafts.
- Forward (key `f`) takes the text and the files. Print (key `p`, or Ctrl + P) opens one clean page. Suspicious mail and spam have neither.
- Settings, Accounts, Signature: each account has its own. It is a normal part of the text, so you can change it in each mail.

## Search

The search ignores case and accents. The order is: sender, title, text of the mail, headers, then similar words (typos, missing letters). Equal results show the newest first. The mail server searches the text and the headers, so these results come later.

## Keys

| Key          | Action                               |
| ------------ | ------------------------------------ |
| `c` `r` `a`  | Write, reply, reply all              |
| `Ctrl+Enter` | Send                                 |
| `j` `k`      | Next, previous                       |
| `o`          | Open                                 |
| `x`          | Select                               |
| `e`          | Archive                              |
| `#`          | Delete (move to the trash)           |
| `!`          | Spam (move to the spam folder)       |
| `s` `u`      | Remove star (or add), read or unread |
| `/` `.`      | Search, scan                         |
| `Esc`        | Close                                |

## Unsubscribe

The list shows senders that you can leave, from the inbox and from spam.

- One click: the app sends the standard request (RFC 8058) or a mail. Else it opens the page of the sender.
- "Risky" means spam from a sender that your mail server did not verify. An unsubscribe can tell a spammer that you read the mail, so the app asks first.
- A sender that looks fake never gets an unsubscribe button.

## Folders at your provider

- You sort mail with groups, not with folders. You can open your folders, but not change them here: they are dimmed, because they only show how your mail server looks. Sent, Drafts, Archive and Trash are one list each, for all accounts. Settings, Layout has a switch for each of these lines. Archive, Trash and Folders are off at the start.
- Settings, Accounts, "Same folders at your providers" works for all accounts. It moves the mail of each protected group to a folder at your provider, and can delete the old folders. Their other mail goes to the inbox first. If the provider does not let a folder go, it stays there empty. The tidy structure stays, also in other mail programs. In Gmail, groups become labels, and the mail leaves the inbox. "Keep these folders up to date" repeats it for new mail at each scan. It is off until you turn it on.
- Rules and groups work on the inbox. Other folders are live lists.
- A "/" in a group name works in Sheaf, but a new folder needs another name. The form warns you while you type.

## Take your settings with you

Settings > Transfer makes a `.sheaf` file with your settings, groups and rules. It has no mail, no accounts and no passwords, but it has the addresses in your rules. Import adds a file to what you have, and shows the changes first. A double click on a `.sheaf` file opens the import (Linux, and Windows with the installer).

## The window

- Links and the print page open in your browser. Files are saved in your downloads folder.
- Settings > Layout: start with the computer, and keep running when you close the window.
- Updates: a button at the top right shows when there is a new version. One click downloads it, the next one restarts Sheaf. If a mail is open for writing, the restart waits until you send or close it. Settings > Layout, "Update automatically" does the download for you. When the new version is ready, Sheaf asks for the restart each time you open the window, until you restart. After the `.deb`, the button opens the download page, because only an administrator can replace that program.
- When you use another window, the title shows how many new mails came.
