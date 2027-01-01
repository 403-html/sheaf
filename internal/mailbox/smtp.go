package mailbox

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// sendLimit is the time for a mail. A slow line needs more for files.
func sendLimit(size int) time.Duration { return sendTime + time.Duration(size/slowLine)*time.Second }

// dialSMTP connects and logs in. Close the client after use.
func dialSMTP(cfg Config, size int) (*smtp.Client, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: dialTime}
	var conn net.Conn
	var err error
	if cfg.Security == TLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, nil)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	if err := conn.SetDeadline(time.Now().Add(sendLimit(size))); err != nil { // uncovered: only a connection that is closed refuses a time limit
		conn.Close()
		return nil, err
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return nil, err
	}
	switch cfg.Security {
	case TLS, "insecure":
	case StartTLS:
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			client.Close()
			return nil, err
		}
	default:
		client.Close()
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if ok, methods := client.Extension("AUTH"); ok {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if list := strings.Fields(strings.ToUpper(methods)); !slices.Contains(list, "PLAIN") && slices.Contains(list, "LOGIN") {
			auth = &loginAuth{cfg.Username, cfg.Password}
		}
		if err := client.Auth(auth); err != nil {
			client.Close()
			return nil, fmt.Errorf("SMTP login failed: %w", err)
		}
	}
	return client, nil
}

// CheckSMTP tests the login. It sends nothing.
func CheckSMTP(cfg Config) error {
	client, err := dialSMTP(cfg, 0)
	if err != nil {
		return err
	}
	return client.Quit()
}

// Send gives the mail to the SMTP server. An error means that it was not sent.
func Send(cfg Config, mail *Mail, raw []byte) error {
	client, err := dialSMTP(cfg, len(raw))
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, limit := client.Extension("SIZE"); ok {
		if limitBytes, _ := strconv.Atoi(limit); limitBytes > 0 && len(raw) > limitBytes {
			return errors.New("the mail is too big for this server")
		}
	}
	if err := client.Mail(mail.From.Address); err != nil {
		return err
	}
	for _, to := range slices.Concat(mail.To, mail.Cc, mail.Bcc) {
		if err := client.Rcpt(to.Address); err != nil {
			return fmt.Errorf("%s: %w", to.Address, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(raw); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	_ = client.Quit() // the server already accepted the mail
	return nil
}

// loginAuth is for servers without PLAIN. The connection already uses TLS.
type loginAuth struct{ user, password string }

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("no login without TLS")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(from)), "user") {
		return []byte(a.user), nil
	}
	return []byte(a.password), nil
}
