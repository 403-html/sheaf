<div align="center">

<img src="internal/web/static/logo.svg" width="88" alt="">

# Sheaf

**A desktop mail client that groups look-alike mail.**<br>
You decide once for a whole pattern, not for each mail.

[![check](https://github.com/403-html/sheaf/actions/workflows/check.yml/badge.svg)](https://github.com/403-html/sheaf/actions/workflows/check.yml)

[Install](#install) · [Guide](docs/guide.md) · [Rules](docs/rules.md) · [Privacy](docs/privacy.md) · [Development](docs/development.md)

<img src="docs/pictures/hero.png" alt="Sheaf from an angle: a list of mail patterns, with one row, its menu and an undo message above it">

</div>

## What it does

Most mail comes from machines, and only a number, a name or a date changes. Sheaf finds the part that stays the same and shows one row for all of these mails.

- **Patterns.** One row for 1,100 build messages. Archive them once, or always.
- **People first.** Mail from real people has its own group, with one row for each person.
- **Protected mail.** Security codes, bank, work and your own groups stay safe from rules.
- **Suspicious mail.** Fake senders get a warning, and no links or files that you can click.
- **Undo for each move.** Nothing is deleted for good. A log shows each move and can take it back.
- **All your accounts together.** One rule can work for all of them.
- **No AI, no telemetry.** Sheaf talks to your mail servers, and passwords stay in the system keyring.

## How it works

1. Add an IMAP account. Sheaf reads the header lines of your inbox and makes the groups.
2. Choose what happens to a row: archive, spam, or a protected group. "Always" makes a rule.
3. Each scan applies your rules to new mail. What is left needs you.

![An open mail next to the list](docs/pictures/mail.png)

## Install

There are no ready downloads yet. You need [Go](https://go.dev/dl/), and no C compiler.

```sh
git clone https://github.com/403-html/sheaf.git && cd sheaf
tools/install
```

This builds Sheaf and puts it in your app menu. `tools/install remove` takes it out again, and your mail and settings stay.

| System | State |
|---|---|
| Linux | Works. Needs GTK 4 and WebKitGTK 6.0 (Ubuntu: `libgtk-4-1 libwebkitgtk-6.0-4`) |
| Windows | Builds with `tools/desktop windows amd64`. Not tested yet |
| macOS | Builds with `tools/desktop darwin arm64`. Not tested yet |

### Commands

| Command | What it does |
|---|---|
| `sheaf` | Opens the window |
| `sheaf demo` | Opens the window with made-up mail. It needs no account |
| `sheaf scan` | Scans and applies your rules without the window, for a timer |
| `sheaf rules.sheaf` | Opens the import of a `.sheaf` file |

## Documentation

| Page | Content |
|---|---|
| [Guide](docs/guide.md) | First start, groups, writing, search, keys, folders, export and import |
| [Rules and groups](docs/rules.md) | How patterns, rules and protected groups work |
| [Privacy and safety](docs/privacy.md) | What Sheaf reads, saves and connects to, and how undo works |
| [Development](docs/development.md) | Commands, code, tests and languages |

## Limits

- Microsoft 365 and Outlook.com do not work yet. They need another type of sign-in.
- Rules and groups work on the inbox. Other folders are live lists.

## License

Sheaf has no license yet, so all rights are reserved.
