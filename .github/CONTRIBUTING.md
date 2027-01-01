# Help with Sheaf

- **Something is broken, or you have an idea:** open an [issue](https://github.com/403-html/sheaf/issues/new/choose).
- **A small fix:** open a pull request.
- **A large change or a new dependency:** open an issue first, so you do not work for nothing.

## Pull requests

1. Run `git config core.hooksPath tools/hooks` after you clone.
2. Make a branch: `<type>/<desc>`, for example `fix/long-passwords`. Types: `feat`, `fix`, `chore`, `misc`, `docs`.
3. Run `tools/check`. If you change the page, also run the page tests.
4. Title: `<type>: <text>`, 50 characters or less. It becomes the commit in `main`.

Never put real mail, addresses or passwords in code, tests or pictures. Use `.example` addresses.

[Development](../docs/development.md) has the commands and the code. [`CLAUDE.md`](../CLAUDE.md) has all the rules.
