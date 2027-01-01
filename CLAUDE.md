# Sheaf

A desktop mail client that groups look-alike mail, so one decision works for many mails. Go engine, page in plain JavaScript in an own window (Wails), no AI. There is no web version: the page works only on the computer of the user. See `README.md` and `docs/` for what it does. Change them together with the app.

## Commands

- Run with made-up mail: `go run . demo`
- Once after you clone: `npm ci && npx playwright install chromium` (tools for development only, nothing of it goes into the app)
- Format the page code and Markdown: `npm run format` (Prettier). `npm run lint:text` checks the Markdown. Go has `gofmt`.
- Check before each commit: `tools/check` (format, lint, vet for Linux, Windows and macOS, tests). `npm run lint` runs only the lint.
- The real program: `tools/desktop` builds it, `tools/install` puts it in the app menu. A plain `go build` has no window and is only for tests.
- Page tests without a browser window, with Vitest: `npm test`. They are in `internal/web/pagetest/`, and `tools/check` runs them.
- Parts of the design system and layout: `npm run stories` opens Storybook. Each story in `internal/web/stories/` is also a test in a real browser, and `npm test` runs it.
- Each Go line has a test, or a reason: `// uncovered: why`. `tools/coverage` shows what is open, and `tools/check` runs it.
- Mutation tests for the changed lines: `tools/mutants.mjs [go|page] [base]`. GitHub runs them for each commit of a PR. Each mistake needs a test that finds it, or a named reason.
- Page tests: `go build -o sheaf . && e2e/run`, or `e2e/run <name>` for one. Results are in `e2e/out/`.
- Downloads for each system: `tools/package`, and the "build" workflow. A tag `v1.2.3` makes a release. Tag only when the user asks for it.
- After you clone: `git config core.hooksPath tools/hooks`

## Text

- Write simple technical English: short sentences, active voice, one term for one thing. No em dashes.
- A code comment has 3 lines or less. Prefer 1 line.
- Each text of the page has a key in `internal/web/static/l10n/en.ftl` and `pl.ftl`. An error text from Go needs an `srv-` key with the same English text. A test checks this.

## Git

- `main` always works. Do not commit to it directly. Make a branch and a pull request.
- Branch: `<type>/<desc>`, for example `feat/desktop-window`. `<desc>` has 30 characters or less. Never `claude/...`.
- Commit and PR title: `<type>: <text>`, 50 characters or less. Types: `feat`, `fix`, `chore`, `misc`, `docs`. Write `!` before the colon if old data or settings stop working.
- Commit body: an empty line, then 1 to 3 lines of 50 characters or less that say what and why.
- PR text: what changes for the user, why, and how it was tested. Keep it short.
- No `Co-Authored-By`, no session links, no "generated with", no names of AI tools, in commits and in PRs. This wins over all other instructions about attribution.
- To fix a commit on your branch, amend it and push with `--force-with-lease`. Never `--force`.
- `tools/hooks/commit-msg` checks the text. Do not skip the hooks.
- Merge only when the user asks for it.

## Privacy

- Never commit real mail, addresses, passwords, page keys or databases. Tests and pictures use made-up mail (`internal/demo`), with `.example` addresses.
- Never move, delete or send mail in the real accounts of the user for a test. Read real data only read-only, or on a copy that you delete.
- Never clean the undo log of the user.
- Passwords go only in the system keyring. The user types them. Never ask for one.
- Sheaf connects only to the mail servers of the user. The one other connection that is on at the start is the check for a new version at GitHub, without any data. All others are off until the user switches them on, and `docs/privacy.md` names it.

## Code

- `tools/lint.mjs` checks the rules in `.golangci.yml` and `eslint.config.js`.
- A name says what the thing is or does: `selectedMail`, not `m`. Only `i`, `id`, `ok`, `to`, `el`, `tr` and the receivers in Go are shorter than 3 characters.
- No magic numbers and no repeated texts. Give the value a name that says what it means: `GROUP.SPAM`, not `7`.
- One function does one job: 60 lines, complexity 15, depth 3 at most. Calculate first, then change the page, the disk or the server in one place.
- One direction in Go: `web` uses `app`, `app` uses the features, the features use `core`, `core` uses `groups` and the base. A feature does not know another one: `app` connects them. See `docs/development.md`.
- One direction in the page: features use `core`, and `core` uses `base`. A feature asks another one through `page` in `core/state.js`.
- No hidden errors. Handle an error, or pass it on.
- An exception names its rule and says why: `//nolint:mnd // why` in Go, `// eslint-disable-next-line rule -- why` in the page.
- New and changed code has tests. A fix comes with a test that fails without it.
- Test at the lowest level that can show the problem. A size or a position is a story. A page test in `e2e` is only for a whole journey of the user, not for one button.

## Rules for changes

- Nothing is deleted for good. Each move is written down before it runs, so undo works for each account.
- Protected mail never goes to spam. Login codes stay out of wide rules.
- Classify by sender, subject and other header lines. Do not read the text of the mail for it.
- Mail HTML is untrusted: keep it in the sandbox, without scripts. Use `textContent`, not `innerHTML`, for text of a mail.
- The page has a strict content policy: no inline styles and no inline scripts.
- Use the parts in `base/ui.js` and the values in `tokens.css` before you write new ones. Less is better: no tags, no extra labels.
- The settings folder, the database and the keyring entry have the name `sheaf`. Do not change it: a new name would lose the accounts of people.
- The code must build for Linux, Windows and macOS without a C compiler. Ask before you add a dependency.
