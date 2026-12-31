package demo

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
)

// SMTP accepts mails and keeps them in memory. Nothing leaves this computer.
type SMTP struct {
	Port int
	ln   net.Listener
	mu   sync.Mutex
	got  []string
	rcpt []string
}

func StartSMTP() (*SMTP, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &SMTP{Port: ln.Addr().(*net.TCPAddr).Port, ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s, nil
}

func (s *SMTP) Close() { s.ln.Close() }

// Got returns the accepted mails and all recipients.
func (s *SMTP) Got() (mails, rcpt []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(mails, s.got...), append(rcpt, s.rcpt...)
}

func (s *SMTP) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	fmt.Fprint(c, "220 demo\r\n")
	for {
		l, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.TrimSpace(l)); {
		case strings.HasPrefix(cmd, "EHLO"):
			fmt.Fprint(c, "250-demo\r\n250-8BITMIME\r\n250 AUTH PLAIN\r\n")
		case strings.HasPrefix(cmd, "AUTH"):
			fmt.Fprint(c, "235 ok\r\n")
		case strings.HasPrefix(cmd, "RCPT") && strings.Contains(cmd, "@BAD.EXAMPLE"):
			fmt.Fprint(c, "550 no such user\r\n")
		case strings.HasPrefix(cmd, "RCPT"):
			s.mu.Lock()
			s.rcpt = append(s.rcpt, strings.TrimSpace(l[len("RCPT TO:"):]))
			s.mu.Unlock()
			fmt.Fprint(c, "250 ok\r\n")
		case cmd == "DATA":
			fmt.Fprint(c, "354 go\r\n")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.got = append(s.got, b.String())
			s.mu.Unlock()
			fmt.Fprint(c, "250 ok\r\n")
		case cmd == "QUIT":
			fmt.Fprint(c, "221 bye\r\n")
			return
		default:
			fmt.Fprint(c, "250 ok\r\n")
		}
	}
}
