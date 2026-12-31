package app

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"github.com/403-html/sheaf/internal/classify"
)

// Setup is the mail server setup for one address. The user sees it before use.
type Setup struct {
	Username     string `json:"username"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Security     string `json:"security"`
	SMTPHost     string `json:"smtpHost"`
	SMTPPort     int    `json:"smtpPort"`
	SMTPSecurity string `json:"smtpSecurity"`
	Source       string `json:"source"`     // provider, mozilla, dns or guess
	NoPassword   bool   `json:"noPassword"` // needs a browser sign-in (OAuth)
}

// lookup holds the network calls, so that tests can replace them.
type lookup struct {
	get  func(ctx context.Context, url string) ([]byte, error)
	srv  func(ctx context.Context, service, domain string) (string, int)
	mx   func(ctx context.Context, domain string) string
	host func(ctx context.Context, name string) bool
}

var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// Discover finds the servers for an address. Only the domain leaves this computer.
func Discover(ctx context.Context, address string) (*Setup, error) {
	return netLookup().discover(ctx, address)
}

func (l *lookup) discover(ctx context.Context, address string) (*Setup, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil {
		return nil, errors.New("The address is not valid")
	}
	at := strings.LastIndex(a.Address, "@")
	domain, err := idna.Lookup.ToASCII(strings.ToLower(a.Address[at+1:]))
	if err != nil || !strings.Contains(domain, ".") || !hostName.MatchString(domain) {
		return nil, errors.New("The address is not valid")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	const ispdb = "https://autoconfig.thunderbird.net/v1.1/"
	file := func(source, u string) func() *Setup {
		return func() *Setup {
			b, err := l.get(ctx, u)
			if err != nil {
				return nil
			}
			return parseSetup(b, a.Address, source)
		}
	}
	// All run at the same time. The first one in this order wins.
	tries := []func() *Setup{
		file("provider", "https://autoconfig."+domain+"/mail/config-v1.1.xml"),
		file("provider", "https://"+domain+"/.well-known/autoconfig/mail/config-v1.1.xml"),
		file("mozilla", ispdb+domain),
		func() *Setup { return l.fromSRV(ctx, a.Address, domain) },
		func() *Setup {
			// A custom domain at a big provider shows it in the MX entry.
			mx := classify.Domain("x@" + l.mx(ctx, domain))
			if mx == "" || mx == domain || !hostName.MatchString(mx) {
				return nil
			}
			return file("mozilla", ispdb+mx)()
		},
		func() *Setup { return l.guess(ctx, a.Address, domain) },
	}
	res := make([]chan *Setup, len(tries))
	for i, f := range tries {
		res[i] = make(chan *Setup, 1)
		go func() { res[i] <- f() }()
	}
	for _, c := range res {
		if s := <-c; s != nil {
			return s, nil
		}
	}
	return nil, errors.New("No settings found. Enter the server yourself")
}

type serverXML struct {
	Type     string   `xml:"type,attr"`
	Hostname string   `xml:"hostname"`
	Port     int      `xml:"port"`
	Socket   string   `xml:"socketType"`
	Username string   `xml:"username"`
	Auth     []string `xml:"authentication"`
}

func parseSetup(b []byte, address, source string) *Setup {
	var c struct {
		XMLName  xml.Name `xml:"clientConfig"`
		Provider struct {
			In  []serverXML `xml:"incomingServer"`
			Out []serverXML `xml:"outgoingServer"`
		} `xml:"emailProvider"`
	}
	if xml.Unmarshal(b, &c) != nil {
		return nil
	}
	at := strings.LastIndex(address, "@")
	fill := strings.NewReplacer("%EMAILADDRESS%", address, "%EMAILLOCALPART%", address[:at], "%EMAILDOMAIN%", address[at+1:]).Replace
	// Servers without encryption never count. A password login wins over OAuth.
	best := func(list []serverXML, typ string) (out *serverXML, password bool) {
		for i := range list {
			s := &list[i]
			s.Hostname = strings.ToLower(strings.TrimSpace(fill(s.Hostname)))
			s.Socket = map[string]string{"SSL": "tls", "STARTTLS": "starttls"}[strings.ToUpper(strings.TrimSpace(s.Socket))]
			if !strings.EqualFold(s.Type, typ) || s.Socket == "" || s.Port < 1 || s.Port > 65535 || !hostName.MatchString(s.Hostname) {
				continue
			}
			pw := len(s.Auth) == 0
			for _, m := range s.Auth {
				pw = pw || strings.HasPrefix(strings.TrimSpace(m), "password") || strings.TrimSpace(m) == "plain"
			}
			if out == nil || pw && !password || pw == password && s.Socket == "tls" && out.Socket != "tls" {
				out, password = s, pw
			}
		}
		return
	}
	in, password := best(c.Provider.In, "imap")
	if in == nil {
		return nil
	}
	s := &Setup{Username: strings.TrimSpace(fill(in.Username)), Host: in.Hostname, Port: in.Port, Security: in.Socket, Source: source, NoPassword: !password}
	if s.Username == "" {
		s.Username = address
	}
	if out, _ := best(c.Provider.Out, "smtp"); out != nil {
		s.SMTPHost, s.SMTPPort, s.SMTPSecurity = out.Hostname, out.Port, out.Socket
	} else {
		s.SMTPHost, s.SMTPPort, s.SMTPSecurity = guessSMTP(s.Host)
	}
	return s
}

func (l *lookup) fromSRV(ctx context.Context, address, domain string) *Setup {
	s := &Setup{Username: address, Security: "tls", Source: "dns"}
	if s.Host, s.Port = l.srv(ctx, "imaps", domain); s.Host == "" {
		s.Security = "starttls"
		if s.Host, s.Port = l.srv(ctx, "imap", domain); s.Host == "" {
			return nil
		}
	}
	s.SMTPSecurity = "tls"
	if s.SMTPHost, s.SMTPPort = l.srv(ctx, "submissions", domain); s.SMTPHost == "" {
		s.SMTPSecurity = "starttls"
		if s.SMTPHost, s.SMTPPort = l.srv(ctx, "submission", domain); s.SMTPHost == "" {
			s.SMTPHost, s.SMTPPort, s.SMTPSecurity = guessSMTP(s.Host)
		}
	}
	return s
}

func (l *lookup) guess(ctx context.Context, address, domain string) *Setup {
	for _, p := range []string{"imap.", "mail."} {
		if l.host(ctx, p+domain) {
			s := &Setup{Username: address, Host: p + domain, Port: 993, Security: "tls", Source: "guess"}
			s.SMTPHost, s.SMTPPort, s.SMTPSecurity = guessSMTP(s.Host)
			if p == "imap." && !l.host(ctx, s.SMTPHost) {
				s.SMTPHost = s.Host
			}
			return s
		}
	}
	return nil
}

func netLookup() *lookup {
	c := publicClient(false)
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 4 {
			return errors.New("redirect refused")
		}
		return nil
	}
	return &lookup{
		get: func(ctx context.Context, u string) ([]byte, error) {
			if p, err := url.Parse(u); err != nil || p.Scheme != "https" {
				return nil, errors.New("https only")
			}
			req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Mozilla/5.0")
			res, err := c.Do(req)
			if err != nil {
				return nil, err
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				return nil, fmt.Errorf("status %d", res.StatusCode)
			}
			return io.ReadAll(io.LimitReader(res.Body, 256<<10))
		},
		srv: func(ctx context.Context, service, domain string) (string, int) {
			_, rs, err := net.DefaultResolver.LookupSRV(ctx, service, "tcp", domain)
			if err != nil || len(rs) == 0 {
				return "", 0
			}
			h := strings.ToLower(strings.TrimSuffix(rs[0].Target, "."))
			if !hostName.MatchString(h) { // a single dot means "no such service"
				return "", 0
			}
			return h, int(rs[0].Port)
		},
		mx: func(ctx context.Context, domain string) string {
			rs, err := net.DefaultResolver.LookupMX(ctx, domain)
			if err != nil || len(rs) == 0 {
				return ""
			}
			return strings.ToLower(strings.TrimSuffix(rs[0].Host, "."))
		},
		host: func(ctx context.Context, name string) bool {
			a, err := net.DefaultResolver.LookupHost(ctx, name)
			return err == nil && len(a) > 0
		},
	}
}
