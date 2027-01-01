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
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	logins = new(atomic.Int32)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				fmt.Fprint(conn, "* OK [CAPABILITY IMAP4rev1 MOVE] ready\r\n")
				lines := bufio.NewScanner(conn)
				for lines.Scan() {
					tag, rest, _ := strings.Cut(lines.Text(), " ")
					if strings.HasPrefix(strings.ToUpper(rest), "LOGIN") {
						if logins.Add(1) <= drops {
							conn.(*net.TCPConn).SetLinger(0) // a reset, like the real case
							return
						}
						fmt.Fprintf(conn, "%s %s\r\n", tag, answer)
						continue
					}
					fmt.Fprintf(conn, "* CAPABILITY IMAP4rev1 MOVE\r\n%s OK done\r\n", tag)
				}
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, logins
}

func TestDroppedLogin(t *testing.T) {
	old := pauses
	pauses = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { pauses = old }()
	for _, test := range []struct {
		drops  int32
		answer string
		want   error
		logins int32
	}{{1, "OK in", nil, 2}, {9, "OK in", ErrDropped, 3}, {0, "NO wrong password", ErrLogin, 1}} {
		port, calls := flaky(t, test.drops, test.answer)
		session, err := Open(Config{Host: "127.0.0.1", Port: port, Security: "insecure", Username: "a", Password: "b"})
		if session != nil {
			session.Close()
		}
		if !errors.Is(err, test.want) || test.want == nil && err != nil || calls.Load() != test.logins {
			t.Errorf("%+v: got %v after %d logins", test, err, calls.Load())
		}
	}
}
