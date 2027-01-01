# Development

Sheaf is a Go program. Its page is plain JavaScript in a window from [Wails](https://wails.io), without a build step. You need Go, and Node for the checks and the page tests. A C compiler is not needed.

## Commands

```sh
git config core.hooksPath tools/hooks   # once after you clone
npm ci                                  # once, the tools for development
npx playwright install chromium         # once, the browser for the tests
npm run format                          # formats the page code and Markdown
go run . demo                           # made-up mail, the page opens in the browser
tools/desktop                           # builds the program with its window
tools/desktop windows amd64             # the same for another system
tools/check                             # format, vet for all systems, tests
go build -o sheaf . && e2e/run          # page tests in a real browser, with made-up mail
e2e/run basics find                     # only these page tests
```

## Page tests without a browser window

`npm test` runs the tests in `internal/web/pagetest` with [Vitest](https://vitest.dev). They open the real `index.html` in happy-dom, and only the server is not real: a test says what it answers. `npx vitest` stays open and runs the tests again when you save a file.

There is no layout. A test that needs a size or a position is a story, and a whole journey of the user goes to `e2e`.

## Stories

`npm run stories` opens [Storybook](https://storybook.js.org) with the parts of the design system, in the dark and the light theme. The stories are in `internal/web/stories`. Nothing of them goes into the app.

Each story is also a test in a real browser. `play` says what must be true: a menu stays in the window, or Close is in the corner. `npm test` runs them with the other tests, and `npx vitest run --project stories` runs only them. The stories under "Page" show the real page in a frame. `appIn` in `app.js` gives it a size and a made-up server.

## Coverage

`tools/coverage` runs the Go tests and fails if a line has no test. The page tests of `e2e` do not count. `tools/check` and GitHub run it too. A branch that only hands on an error needs no test. If a line cannot have one, say why, on the line or above it:

```go
if err != nil { // uncovered: the same read worked a moment ago
```

Such a comment above a function counts for the whole function. A reason that is not needed is a mistake too.

## Mutation tests

`tools/mutants.mjs` puts small mistakes in the lines that you changed since `origin/main`, and runs the tests. If all tests pass with a mistake, they do not check that line well. GitHub runs it for each commit of a pull request. A new commit stops the old run.

```sh
tools/mutants.mjs                       # Go and the page
tools/mutants.mjs page main             # only the page, since main
```

Write a test that finds the mistake. If no test can, name the mistake and say why: `//nomutant:conditionals-negation why` in Go, `// Stryker disable next-line ConditionalExpression: why` in the page. Lines without any test are only counted.

## Code rules

`node tools/lint.mjs` checks names, size, complexity, magic numbers and the direction between the packages, with golangci-lint and ESLint. It gets golangci-lint by itself, into `build/tools`.

## Downloads

`tools/package linux`, `windows` or `mac` makes the files in `dist/`. `windows` needs [NSIS](https://nsis.sourceforge.io), and `mac` needs a Mac. `tools/try-setup` tests the installer, only on GitHub. On GitHub, the "build" workflow makes all of them, starts the programs for Linux, Windows and macOS with made-up mail, and keeps a picture of each window for 3 days.

It runs when a build file changes, or by hand. macOS minutes count ten times in a private repository. A version tag also puts the files on the Releases page:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

## Updates

A release has the file `update.txt`: a list of its files with checksums, signed with the private key in the GitHub secret `UPDATE_KEY`. The public key is `PubKey` in `internal/update/update.go`, and is no secret. Installed programs take only files from a list with the right signature and a higher version. If the private key is lost, they cannot update any more, so keep a copy.

`tools/try-update` makes two versions with a key only for the test, and lets the old one update itself. GitHub runs it on Linux, Windows and macOS.

## Where to look

| Folder                          | Content                                                                                           |
| ------------------------------- | ------------------------------------------------------------------------------------------------- |
| `internal/pattern`              | Subject patterns and grouping                                                                     |
| `internal/classify`             | Suspicious, protected, automated                                                                  |
| `internal/mailbox`              | Mail servers: read, move, send                                                                    |
| `internal/markup`               | Text formatting: Markdown of the editor, HTML of mails                                            |
| `internal/store`                | SQLite: headers, rules, undo log                                                                  |
| `internal/discover`             | Mail servers of an address, and safe requests to public servers                                   |
| `internal/groups`               | Which mail is in which row and group                                                              |
| `internal/core`                 | What all features share: connections, lists, moves, the lock                                      |
| `internal/moves`                | Archive, delete, spam, undo                                                                       |
| `internal/rules`                | Rules, built-in groups, sweeps                                                                    |
| `internal/compose`              | Write, send, drafts, unsubscribe                                                                  |
| `internal/search`               | Lists, folders, search, conversations                                                             |
| `internal/shelves`              | Groups as folders at the provider                                                                 |
| `internal/sites`                | Lists of dangerous websites                                                                       |
| `internal/news`                 | New mail, and what is new since the last visit                                                    |
| `internal/app`                  | Connects the features: scan, state, accounts                                                      |
| `internal/web`                  | Local page. Design system: `static/tokens.css`, `static/base/ui.js`, and the stories in `stories` |
| `internal/update`, `updates.go` | New versions: signature, check, download                                                          |
| `internal/demo`                 | Made-up mail on a local IMAP server                                                               |
| `window.go`                     | The window, the tray icon and the start with the computer                                         |
| `desktop`                       | Icon, menu entry and file type for Linux                                                          |
| `e2e`                           | Page tests. `e2e/pictures/make.mjs` makes the pictures of these docs                              |

After a change in `go.mod`, run `tools/licenses`. It collects the licenses of the libraries again.

## The engine

Each package uses only the packages below it. `.golangci.yml` checks this.

```text
web          answers the calls of the page
   |
app          connects the features, and does what needs more than one of them
   |
moves  rules  compose  search  shelves  sites  news        one package for each feature
   |
core         connections, lists, moves, the lock
   |
groups       rows and groups, without a server or a database
   |
classify  pattern  store  mailbox  markup  discover  memo          the base
```

A feature does not import another feature. It is a type that holds the shared `*core.Core`, for example `rules.Rules`. `app.App` holds all of them, so `App` has all their methods.

One task at a time changes mail: it calls `Begin`. A method with `Step` in its name runs inside of such a task.

## The page

The code of the page is in `internal/web/static`. Each folder uses only the folders below it.

```text
main.js      starts the page and connects the parts
   |
list  reader  compose  rules  settings  search  frame      one folder for each feature
   |
core         state, queue, groups, calls to the server
   |
base         texts, formats, and the parts of the design system
```

A feature does not import another feature. It asks through `page` in `core/state.js`, for example `page.open(id)`, and `main.js` fills that object. What all parts know is in `app`, in the same file.

## Languages

The texts of the page are in `internal/web/static/l10n/`, one [Fluent](https://projectfluent.org) file per language.
To add a language, copy `en.ftl`, translate it, and add one line to `LANGS` in `l10n.js`.
`go test ./internal/web` fails if a text or a server message has no translation.

## Changes

`CLAUDE.md` has the rules for branches, commits and pull requests. A hook checks the text of each commit, and GitHub runs the same checks as `tools/check`, the page tests, and a build for each system.
