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
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	server := &SMTP{Port: listener.Addr().(*net.TCPAddr).Port, ln: listener}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(conn)
		}
	}()
	return server, nil
}

func (s *SMTP) Close() { s.ln.Close() }

// Got returns the accepted mails and all recipients.
func (s *SMTP) Got() (mails, rcpt []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(mails, s.got...), append(rcpt, s.rcpt...)
}

func (s *SMTP) serve(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	fmt.Fprint(conn, "220 demo\r\n")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
		case strings.HasPrefix(cmd, "EHLO"):
			fmt.Fprint(conn, "250-demo\r\n250-8BITMIME\r\n250 AUTH PLAIN\r\n")
		case strings.HasPrefix(cmd, "AUTH"):
			fmt.Fprint(conn, "235 ok\r\n")
		case strings.HasPrefix(cmd, "RCPT") && strings.Contains(cmd, "@BAD.EXAMPLE"):
			fmt.Fprint(conn, "550 no such user\r\n")
		case strings.HasPrefix(cmd, "RCPT"):
			s.mu.Lock()
			s.rcpt = append(s.rcpt, strings.TrimSpace(line[len("RCPT TO:"):]))
			s.mu.Unlock()
			fmt.Fprint(conn, "250 ok\r\n")
		case cmd == "DATA":
			fmt.Fprint(conn, "354 go\r\n")
			var builder strings.Builder
			for {
				data, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if data == ".\r\n" {
					break
				}
				builder.WriteString(strings.TrimPrefix(data, "."))
			}
			s.mu.Lock()
			s.got = append(s.got, builder.String())
			s.mu.Unlock()
			fmt.Fprint(conn, "250 ok\r\n")
		case cmd == "QUIT":
			fmt.Fprint(conn, "221 bye\r\n")
			return
		default:
			fmt.Fprint(conn, "250 ok\r\n")
		}
	}
}
