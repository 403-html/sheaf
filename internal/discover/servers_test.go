package discover

import (
	"context"
	"net"
	"testing"
)

func TestGuessSMTP(t *testing.T) {
	type server struct {
		host     string
		port     int
		security string
	}
	for imap, want := range map[string]server{
		"imap.gmx.net":           {"mail.gmx.net", 465, "tls"},
		"imap.gmx.com":           {"mail.gmx.com", 465, "tls"},
		"imap.mail.me.com":       {"smtp.mail.me.com", 587, "starttls"},
		"imap.web.de":            {"smtp.web.de", 587, "starttls"},
		"secureimap.t-online.de": {"securesmtp.t-online.de", 465, "tls"},
		"imap.own.example":       {"smtp.own.example", 465, "tls"},
		"mail.own.example":       {"mail.own.example", 465, "tls"},
	} {
		host, port, security := GuessSMTP(imap)
		if got := (server{host, port, security}); got != want {
			t.Errorf("%s: %v", imap, got)
		}
	}
}

// The settings of a mail server must not come over an open connection.
func TestSettingsNeedHTTPS(t *testing.T) {
	if _, err := netLookup(PublicClient(false), net.DefaultResolver).get(context.Background(), "http://own.example/config.xml"); err == nil || err.Error() != "https only" {
		t.Error(err)
	}
}
