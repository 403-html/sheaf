package mailbox

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// flaky drops the first logins, then answers.
func flaky(t *testing.T, drops int32, answer string) (port int, logins *atomic.Int32) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	logins = new(atomic.Int32)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fmt.Fprint(c, "* OK [CAPABILITY IMAP4rev1 MOVE] ready\r\n")
				in := bufio.NewScanner(c)
				for in.Scan() {
					tag, rest, _ := strings.Cut(in.Text(), " ")
					if strings.HasPrefix(strings.ToUpper(rest), "LOGIN") {
						if logins.Add(1) <= drops {
							c.(*net.TCPConn).SetLinger(0) // a reset, like the real case
							return
						}
						fmt.Fprintf(c, "%s %s\r\n", tag, answer)
						continue
					}
					fmt.Fprintf(c, "* CAPABILITY IMAP4rev1 MOVE\r\n%s OK done\r\n", tag)
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, logins
}

func TestDroppedLogin(t *testing.T) {
	old := pauses
	pauses = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { pauses = old }()
	for _, c := range []struct {
		drops  int32
		answer string
		want   error
		logins int32
	}{{1, "OK in", nil, 2}, {9, "OK in", ErrDropped, 3}, {0, "NO wrong password", ErrLogin, 1}} {
		port, n := flaky(t, c.drops, c.answer)
		s, err := Open(Config{Host: "127.0.0.1", Port: port, Security: "insecure", Username: "a", Password: "b"})
		if s != nil {
			s.Close()
		}
		if !errors.Is(err, c.want) || c.want == nil && err != nil || n.Load() != c.logins {
			t.Errorf("%+v: got %v after %d logins", c, err, n.Load())
		}
	}
}
