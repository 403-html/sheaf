// The groups of the app, with the same numbers as in internal/app/app.go.
export const GROUP = Object.freeze({
  SUSPICIOUS: 1,
  PROTECTED: 2,
  PATTERNS: 3,
  MIXED: 4,
  SINGLE: 5,
  PEOPLE: 6,
  SPAM: 7,
  OTHER: 8, // mail in any other folder
});

// The usual ports of mail servers.
export const PORT = Object.freeze({ IMAP_TLS: 993, IMAP: 143, SMTP_TLS: 465, SMTP: 587 });
