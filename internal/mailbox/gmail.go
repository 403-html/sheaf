package mailbox

import "github.com/emersion/go-imap/v2"

// GmailCap marks a Gmail server. Tests change it.
var GmailCap imap.Cap = "X-GM-EXT-1"

// Gmail reports whether the server has the Gmail search extension.
func (s *Session) Gmail() bool { return s.c.Caps().Has(GmailCap) }
