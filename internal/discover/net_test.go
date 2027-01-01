package discover

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDNS struct {
	target string
	bad    error
}

func (f fakeDNS) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	return "", []*net.SRV{{Target: f.target, Port: 993}}, f.bad
}

func (f fakeDNS) LookupMX(context.Context, string) ([]*net.MX, error) {
	return []*net.MX{{Host: f.target}}, f.bad
}

func (f fakeDNS) LookupHost(context.Context, string) ([]string, error) {
	return []string{f.target}, f.bad
}

func TestNames(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		names     fakeDNS
		srv, mail string
		port      int
		hasHost   bool
	}{
		{fakeDNS{"IMAP.Host.example.", nil}, "imap.host.example", "imap.host.example", 993, true},
		{fakeDNS{".", nil}, "", "", 0, true},
		{fakeDNS{"x.example", errors.New("no such name")}, "", "", 0, false},
	} {
		find := netLookup(&http.Client{}, test.names)
		host, port := find.srv(ctx, "imaps", "host.example")
		if host != test.srv || port != test.port || find.mx(ctx, "host.example") != test.mail || find.host(ctx, "host.example") != test.hasHost {
			t.Errorf("%+v: %s %d %s", test, host, port, find.mx(ctx, "host.example"))
		}
	}
}

func TestSetupFile(t *testing.T) {
	ctx, turns := context.Background(), 0
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			_, _ = w.Write([]byte("settings"))
		case "/moved":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/open":
			http.Redirect(w, r, "http://open.example/", http.StatusFound)
		case "/loop":
			turns++
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	})
	find := netLookup(server.Client(), fakeDNS{})
	for path, want := range map[string]string{"/file": "settings", "/moved": "settings", "/open": "", "/loop": "", "/none": ""} {
		if data, err := find.get(ctx, server.URL+path); string(data) != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q %v", path, data, err)
		}
	}
	if turns != 5 {
		t.Error("turns:", turns)
	}
	for _, bad := range []string{"http://x.example/", "https://x.example/\x7f"} {
		if _, err := find.get(ctx, bad); err == nil {
			t.Error(bad)
		}
	}
}

func TestBestServer(t *testing.T) {
	same := func(text string) string { return text }
	server := func(host, socket, login string) serverXML {
		return serverXML{Type: "imap", Hostname: host, Port: 993, Socket: socket, Auth: []string{login}}
	}
	for want, list := range map[string][]serverXML{
		"tls":      {server("start", "STARTTLS", "plain"), server("tls", "SSL", "plain"), server("late", "SSL", "plain")},
		"password": {server("oauth", "SSL", "OAuth2"), server("password", "STARTTLS", "password-cleartext"), server("other", "SSL", "OAuth2")},
	} {
		if got := bestServer(list, "imap", same); got == nil || got.Hostname != want {
			t.Errorf("%s: %+v", want, got)
		}
	}
	if parseSetup([]byte(`<clientConfig><emailProvider></emailProvider></clientConfig>`), "me@x.example", "provider") != nil {
		t.Error("no server is no result")
	}
}

// A guess names the server for sending too, if it is there.
func TestGuess(t *testing.T) {
	for known, want := range map[string]string{"imap.x.example": "imap.x.example", "smtp.x.example": "smtp.x.example"} {
		find := &lookup{host: func(_ context.Context, name string) bool { return name == "imap.x.example" || name == known }}
		if got := find.guess(context.Background(), "me@x.example", "x.example"); got == nil || got.SMTPHost != want {
			t.Errorf("%s: %+v", known, got)
		}
	}
}
