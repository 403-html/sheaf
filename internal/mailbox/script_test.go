package mailbox

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
)

// script is a mail server that answers as a test says. The key is the start of a command, the value is the answer.
// Lines before the last one are data. The last one is the state, for example "NO not allowed".
type script struct {
	caps    string
	folders []string // as in the answer to LIST: (marks) "delim" "name"
	answers map[string]string
	silent  string // the start of a command that gets no answer
	mu      sync.Mutex
	said    []string
}

func (s *script) open(t *testing.T) *Session {
	t.Helper()
	return dial(t, s.listen(t))
}

func (s *script) listen(t *testing.T) (port int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

func (s *script) serve(conn net.Conn) {
	defer conn.Close()
	fmt.Fprintf(conn, "* OK [%s] ready\r\n", s.known())
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		tag, command, _ := strings.Cut(lines.Text(), " ")
		s.mu.Lock()
		s.said = append(s.said, command)
		s.mu.Unlock()
		if s.silent != "" && strings.HasPrefix(command, s.silent) {
			continue
		}
		fmt.Fprint(conn, strings.ReplaceAll(s.answer(command), "TAG", tag))
	}
}

func (s *script) answer(command string) string {
	best := ""
	for start := range s.answers {
		if strings.HasPrefix(command, start) && len(start) > len(best) {
			best = start
		}
	}
	lines := strings.Split(s.answers[best], "\n")
	if best == "" {
		lines = s.usual(command)
	}
	out := ""
	for _, line := range lines[:len(lines)-1] {
		out += "* " + line + "\r\n"
	}
	return out + "TAG " + lines[len(lines)-1] + "\r\n"
}

func (s *script) known() string { return strings.TrimSpace("CAPABILITY IMAP4rev1 " + s.caps) }

func (s *script) usual(command string) (lines []string) {
	switch verb, _, _ := strings.Cut(command, " "); verb {
	case "CAPABILITY":
		lines = []string{s.known()}
	case "LIST":
		for _, folder := range s.folders {
			lines = append(lines, "LIST "+folder)
		}
	case "SELECT", "EXAMINE":
		lines = []string{"0 EXISTS", "OK [UIDVALIDITY 1] ok"}
	}
	return append(lines, "OK done")
}

// heard tells if the server got a command that starts like this.
func (s *script) heard(start string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, command := range s.said {
		if strings.HasPrefix(command, start) {
			return true
		}
	}
	return false
}

const user = "user"

func dial(t *testing.T, port int) *Session {
	t.Helper()
	session, err := Open(Config{Host: "127.0.0.1", Port: port, Security: "insecure", Username: user, Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(session.Close)
	return session
}

// mem is a server that keeps mails, with the folders of the demo.
func mem(t *testing.T, caps ...imap.Cap) (*demo.Server, *Session) {
	t.Helper()
	server, err := demo.Start(caps...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	if err := server.AddUser(user); err != nil {
		t.Fatal(err)
	}
	return server, dial(t, server.Port)
}
