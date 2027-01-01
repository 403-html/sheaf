// The first check for mail is over, and its mail is on the page. The message about it goes away too fast to wait for it.
export const ready = (page) => page.locator("#status:not(.on)", { hasText: /^\W*Checked/ }).waitFor({ timeout: 25000 });
