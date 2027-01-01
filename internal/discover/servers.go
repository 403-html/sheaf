package discover

import (
	"strings"

	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	MaxPort        = 65535
	portIMAP       = 993
	portSMTPS      = 465
	portSubmission = 587
)

func GuessSMTP(imap string) (host string, port int, security string) {
	switch imap {
	case "imap.gmx.net":
		return "mail.gmx.net", portSMTPS, mailbox.TLS
	case "imap.gmx.com":
		return "mail.gmx.com", portSMTPS, mailbox.TLS
	case "imap.mail.me.com":
		return "smtp.mail.me.com", portSubmission, mailbox.StartTLS
	case "imap.web.de":
		return "smtp.web.de", portSubmission, mailbox.StartTLS
	case "secureimap.t-online.de":
		return "securesmtp.t-online.de", portSMTPS, mailbox.TLS
	}
	if rest, ok := strings.CutPrefix(imap, "imap."); ok {
		return "smtp." + rest, portSMTPS, mailbox.TLS
	}
	return imap, portSMTPS, mailbox.TLS // many servers use one name for both
}
