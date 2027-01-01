package discover

import (
	"context"
	"errors"
	"testing"
)

const conf = `<clientConfig version="1.1"><emailProvider id="x">
<incomingServer type="pop3"><hostname>pop.x.example</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
<incomingServer type="imap"><hostname>plain.x.example</hostname><port>143</port><socketType>plain</socketType></incomingServer>
<incomingServer type="imap"><hostname>in.%EMAILDOMAIN%</hostname><port>143</port><socketType>STARTTLS</socketType><username>%EMAILLOCALPART%</username><authentication>password-cleartext</authentication></incomingServer>
<outgoingServer type="smtp"><hostname>out.x.example</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
</emailProvider></clientConfig>`

const oauth = `<clientConfig><emailProvider><incomingServer type="imap"><hostname>outlook.example</hostname><port>993</port><socketType>SSL</socketType><authentication>OAuth2</authentication></incomingServer></emailProvider></clientConfig>`

func TestDiscover(t *testing.T) {
	files := map[string]string{
		"https://autoconfig.own.example/mail/config-v1.1.xml":      conf,
		"https://autoconfig.thunderbird.net/v1.1/own.example":      oauth,
		"https://autoconfig.thunderbird.net/v1.1/big-host.example": oauth,
		"https://autoconfig.html.example/mail/config-v1.1.xml":     "<html>not found</html>",
	}
	oneLookup := &lookup{
		get: func(_ context.Context, address string) ([]byte, error) {
			if folder, ok := files[address]; ok {
				return []byte(folder), nil
			}
			return nil, errors.New("404")
		},
		srv: func(_ context.Context, text, domain string) (string, int) {
			if domain == "srv.example" && text == "imaps" {
				return "imap.host.example", 993
			}
			return "", 0
		},
		mx: func(_ context.Context, domain string) string {
			if domain == "custom.example" {
				return "mx1.big-host.example"
			}
			return ""
		},
		host: func(_ context.Context, name string) bool { return name == "mail.html.example" },
	}
	for _, test := range []struct {
		addr string
		want Setup
	}{
		{"me@own.example", Setup{"me", "in.own.example", 143, "starttls", "out.x.example", 465, "tls", "provider", false}},
		{"me@srv.example", Setup{"me@srv.example", "imap.host.example", 993, "tls", "smtp.host.example", 465, "tls", "dns", false}},
		{"me@custom.example", Setup{"me@custom.example", "outlook.example", 993, "tls", "outlook.example", 465, "tls", "mozilla", true}},
		{"me@html.example", Setup{"me@html.example", "mail.html.example", 993, "tls", "mail.html.example", 465, "tls", "guess", false}},
	} {
		setup, err := oneLookup.discover(context.Background(), test.addr)
		if err != nil || *setup != test.want {
			t.Errorf("%s: %+v %v", test.addr, setup, err)
		}
	}
	for _, bad := range []string{"", "me", "me@localhost", "me@a.example/../x", "me@none.example"} {
		if setup, err := oneLookup.discover(context.Background(), bad); err == nil {
			t.Errorf("%q: %+v", bad, setup)
		}
	}
}
