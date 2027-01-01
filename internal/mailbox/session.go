package mailbox

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// GmailCap marks a Gmail server. Tests change it.
var GmailCap imap.Cap = "X-GM-EXT-1"

// Gmail reports whether the server has the Gmail search extension.
func (s *Session) Gmail() bool { return s.c.Caps().Has(GmailCap) }

// The longest waits for an answer. Tests change them.
var (
	stepTimeout = 3 * time.Minute
	aliveTime   = 5 * time.Second
	byeTime     = time.Second
)

// Chunk is the number of mails in one command.
const Chunk = 200

// How a connection is made safe.
const (
	TLS      = "tls"
	StartTLS = "starttls"
)

// Config names the only server a session may connect to.
type Config struct {
	Host     string
	Port     int
	Security string // tls, starttls, or insecure (demo and tests only)
	Username string
	Password string
	OnMail   func() // only for Watch
}

type Session struct {
	c        *imapclient.Client
	timer    *time.Timer
	watching atomic.Bool
}

// ErrLogin means that the server refused the user or the password.
var ErrLogin = errors.New("login failed")

// ErrDropped means that the connection broke during the login. The password can be good.
var ErrDropped = errors.New("the mail server closed the connection during the login. The app tries again at the next scan")

// helloTime is the longest wait for a safe connection. Tests change it.
var helloTime = 30 * time.Second //nomutant:arithmetic-base no test waits so long

// pauses are the waits before a new try. Some servers drop logins that come too fast.
var pauses = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

// Open connects and logs in. It tries again only if the connection broke.
func Open(cfg Config) (*Session, error) {
	session, err := open(cfg)
	for _, wait := range pauses {
		if !errors.Is(err, ErrDropped) {
			break
		}
		time.Sleep(wait)
		session, err = open(cfg)
	}
	return session, err
}

func open(cfg Config) (*Session, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	var client *imapclient.Client
	var err error
	session := &Session{}
	opt := session.options(cfg.OnMail)
	switch cfg.Security {
	case TLS:
		client, err = imapclient.DialTLS(addr, opt)
	case StartTLS:
		client, err = dialStartTLS(cfg.Host, addr, opt)
	case "insecure":
		client, err = imapclient.DialInsecure(addr, opt)
	default:
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	// Closing the connection releases a call that waits for a dead server.
	session.c, session.timer = client, time.AfterFunc(stepTimeout, func() { client.Close() })
	if err := client.Login(cfg.Username, cfg.Password).Wait(); err != nil {
		session.Close()
		if answer := new(imap.Error); !errors.As(err, &answer) {
			return nil, ErrDropped // no answer from the server, so the password is not refused
		}
		return nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	return session, nil
}

// dialStartTLS limits the time. The library waits forever if the server is silent after its OK.
func dialStartTLS(host, addr string, opt *imapclient.Options) (*imapclient.Client, error) {
	conn, err := net.DialTimeout("tcp", addr, helloTime)
	if err != nil {
		return nil, err
	}
	late := time.AfterFunc(helloTime, func() { conn.Close() })
	defer late.Stop()
	safe := *opt
	safe.TLSConfig = &tls.Config{ServerName: host}
	return imapclient.NewStartTLS(conn, &safe)
}

func (s *Session) step() { s.timer.Reset(stepTimeout) }

// Cut ends the connection now, without a LOGOUT, so a waiting call returns.
func (s *Session) Cut() { s.c.Close() }

// Alive asks an open connection for an answer.
func (s *Session) Alive() bool {
	s.step()
	late := time.AfterFunc(aliveTime, func() { s.c.Close() })
	defer late.Stop()
	return s.c.Noop().Wait() == nil
}

// Close says LOGOUT first. Else some servers count the connection as open for a while.
func (s *Session) Close() {
	s.timer.Stop()
	late := time.AfterFunc(byeTime, func() { s.c.Close() })
	defer late.Stop()
	if s.c.State() != imap.ConnStateLogout {
		_ = s.c.Logout().Wait() // the connection closes next in any case
	}
	s.c.Close()
}

// ErrUnsafe means the server can not move mail without a risk of loss.
var ErrUnsafe = errors.New("this server supports neither MOVE nor UIDPLUS, so a safe move is not possible")

func (s *Session) CanMove() error {
	if caps := s.c.Caps(); caps.Has(imap.CapMove) || caps.Has(imap.CapUIDPlus) {
		return nil
	}
	return ErrUnsafe
}

// Ping finds a lost connection before a step that must run only once.
func (s *Session) Ping() error { s.step(); return s.c.Noop().Wait() }

func (s *Session) options(onMail func()) *imapclient.Options {
	if onMail == nil {
		return &imapclient.Options{}
	}
	return &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{
		Mailbox: func(change *imapclient.UnilateralDataMailbox) {
			if change.NumMessages != nil && s.watching.Load() {
				onMail()
			}
		},
	}}
}
