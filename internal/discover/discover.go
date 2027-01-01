package discover

import (
	"cmp"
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
	"slices"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	findTime = 8 * time.Second
	maxSetup = 256 << 10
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

var HostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// Discover finds the servers for an address. Only the domain leaves this computer.
func Discover(ctx context.Context, address string) (*Setup, error) {
	return netLookup(PublicClient(false), net.DefaultResolver).discover(ctx, address)
}

func (l *lookup) discover(ctx context.Context, address string) (*Setup, error) {
	parsed, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil {
		return nil, errors.New("The address is not valid")
	}
	split := strings.LastIndex(parsed.Address, "@")
	domain, err := idna.Lookup.ToASCII(strings.ToLower(parsed.Address[split+1:]))
	if err != nil || !strings.Contains(domain, ".") || !HostName.MatchString(domain) {
		return nil, errors.New("The address is not valid")
	}
	ctx, cancel := context.WithTimeout(ctx, findTime)
	defer cancel()

	const ispdb = "https://autoconfig.thunderbird.net/v1.1/"
	file := func(source, target string) func() *Setup {
		return func() *Setup {
			data, err := l.get(ctx, target)
			if err != nil {
				return nil
			}
			return parseSetup(data, parsed.Address, source)
		}
	}
	// All run at the same time. The first one in this order wins.
	tries := []func() *Setup{
		file("provider", "https://autoconfig."+domain+"/mail/config-v1.1.xml"),
		file("provider", "https://"+domain+"/.well-known/autoconfig/mail/config-v1.1.xml"),
		file("mozilla", ispdb+domain),
		func() *Setup { return l.fromSRV(ctx, parsed.Address, domain) },
		func() *Setup {
			// A custom domain at a big provider shows it in the MX entry.
			mailDomain := classify.Domain("x@" + l.mx(ctx, domain))
			if mailDomain == "" || mailDomain == domain || !HostName.MatchString(mailDomain) {
				return nil
			}
			return file("mozilla", ispdb+mailDomain)()
		},
		func() *Setup { return l.guess(ctx, parsed.Address, domain) },
	}
	res := make([]chan *Setup, len(tries))
	for i, try := range tries {
		res[i] = make(chan *Setup, 1)
		go func() { res[i] <- try() }()
	}
	for _, answers := range res {
		if setup := <-answers; setup != nil {
			return setup, nil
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

func parseSetup(data []byte, address, source string) *Setup {
	var config struct {
		XMLName  xml.Name `xml:"clientConfig"`
		Provider struct {
			In  []serverXML `xml:"incomingServer"`
			Out []serverXML `xml:"outgoingServer"`
		} `xml:"emailProvider"`
	}
	if xml.Unmarshal(data, &config) != nil {
		return nil
	}
	split := strings.LastIndex(address, "@")
	fill := strings.NewReplacer("%EMAILADDRESS%", address, "%EMAILLOCALPART%", address[:split], "%EMAILDOMAIN%", address[split+1:]).Replace
	host := bestServer(config.Provider.In, "imap", fill)
	if host == nil {
		return nil
	}
	setup := &Setup{Username: cmp.Or(strings.TrimSpace(fill(host.Username)), address), Host: host.Hostname, Port: host.Port, Security: host.Socket, Source: source, NoPassword: !host.takesPassword()}
	if out := bestServer(config.Provider.Out, "smtp", fill); out != nil {
		setup.SMTPHost, setup.SMTPPort, setup.SMTPSecurity = out.Hostname, out.Port, out.Socket
	} else {
		setup.SMTPHost, setup.SMTPPort, setup.SMTPSecurity = GuessSMTP(setup.Host)
	}
	return setup
}

// bestServer never takes a server without encryption. A password login wins over OAuth, then TLS wins.
func bestServer(list []serverXML, typ string, fill func(string) string) (best *serverXML) {
	for i := range list {
		server := &list[i]
		server.Hostname = strings.ToLower(strings.TrimSpace(fill(server.Hostname)))
		server.Socket = map[string]string{"SSL": mailbox.TLS, "STARTTLS": mailbox.StartTLS}[strings.ToUpper(strings.TrimSpace(server.Socket))]
		isGood := strings.EqualFold(server.Type, typ) && server.Socket != "" && server.Port >= 1 && server.Port <= MaxPort && HostName.MatchString(server.Hostname)
		if isGood && (best == nil || server.beats(best)) {
			best = server
		}
	}
	return best
}

func (s *serverXML) beats(other *serverXML) bool {
	if s.takesPassword() != other.takesPassword() {
		return s.takesPassword()
	}
	return s.Socket == mailbox.TLS && other.Socket != mailbox.TLS
}

func (s *serverXML) takesPassword() bool {
	return len(s.Auth) == 0 || slices.ContainsFunc(s.Auth, func(method string) bool {
		method = strings.TrimSpace(method)
		return strings.HasPrefix(method, "password") || method == "plain"
	})
}

func (l *lookup) fromSRV(ctx context.Context, address, domain string) *Setup {
	setup := &Setup{Username: address, Security: mailbox.TLS, Source: "dns"}
	if setup.Host, setup.Port = l.srv(ctx, "imaps", domain); setup.Host == "" {
		setup.Security = mailbox.StartTLS
		if setup.Host, setup.Port = l.srv(ctx, "imap", domain); setup.Host == "" {
			return nil
		}
	}
	setup.SMTPSecurity = mailbox.TLS
	if setup.SMTPHost, setup.SMTPPort = l.srv(ctx, "submissions", domain); setup.SMTPHost == "" {
		setup.SMTPSecurity = mailbox.StartTLS
		if setup.SMTPHost, setup.SMTPPort = l.srv(ctx, "submission", domain); setup.SMTPHost == "" {
			setup.SMTPHost, setup.SMTPPort, setup.SMTPSecurity = GuessSMTP(setup.Host)
		}
	}
	return setup
}

func (l *lookup) guess(ctx context.Context, address, domain string) *Setup {
	for _, prefix := range []string{"imap.", "mail."} {
		if l.host(ctx, prefix+domain) {
			setup := &Setup{Username: address, Host: prefix + domain, Port: portIMAP, Security: mailbox.TLS, Source: "guess"}
			setup.SMTPHost, setup.SMTPPort, setup.SMTPSecurity = GuessSMTP(setup.Host)
			if prefix == "imap." && !l.host(ctx, setup.SMTPHost) {
				setup.SMTPHost = setup.Host
			}
			return setup
		}
	}
	return nil
}

// names is the part of net.Resolver that a lookup needs.
type names interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupHost(ctx context.Context, name string) ([]string, error)
}

func netLookup(client *http.Client, names names) *lookup {
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 4 {
			return errors.New("redirect refused")
		}
		return nil
	}
	return &lookup{
		get: func(ctx context.Context, address string) ([]byte, error) {
			if link, err := url.Parse(address); err != nil || link.Scheme != "https" {
				return nil, errors.New("https only")
			}
			req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Mozilla/5.0")
			res, err := client.Do(req)
			if err != nil {
				return nil, err
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("status %d", res.StatusCode)
			}
			return io.ReadAll(io.LimitReader(res.Body, maxSetup))
		},
		srv: func(ctx context.Context, service, domain string) (string, int) {
			_, servers, err := names.LookupSRV(ctx, service, "tcp", domain)
			if err != nil || len(servers) == 0 {
				return "", 0
			}
			host := strings.ToLower(strings.TrimSuffix(servers[0].Target, "."))
			if !HostName.MatchString(host) { // a single dot means "no such service"
				return "", 0
			}
			return host, int(servers[0].Port)
		},
		mx: func(ctx context.Context, domain string) string {
			servers, err := names.LookupMX(ctx, domain)
			if err != nil || len(servers) == 0 {
				return ""
			}
			return strings.ToLower(strings.TrimSuffix(servers[0].Host, "."))
		},
		host: func(ctx context.Context, name string) bool {
			addresses, err := names.LookupHost(ctx, name)
			return err == nil && len(addresses) > 0
		},
	}
}
