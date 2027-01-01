package mailbox

import (
	"bufio"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"testing"
	"time"
)

// post is a mail server for sending. It offers "extra" and answers as the test says.
func post(t *testing.T, extra string, answers map[string]string) (port int, heard func() string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	said := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var all strings.Builder
		defer func() { said <- all.String() }()
		fmt.Fprint(conn, "220 ready\r\n")
		inText := false
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			line := lines.Text()
			all.WriteString(line + "\n")
			verb, _, _ := strings.Cut(line, " ")
			switch answer := answers[verb]; {
			case inText && line != ".":
			case answer != "":
				fmt.Fprint(conn, answer+"\r\n")
			case verb == "EHLO":
				fmt.Fprintf(conn, "250-hello\r\n250 %s\r\n", extra)
			case verb == "DATA":
				inText = true
				fmt.Fprint(conn, "354 go\r\n")
			default:
				inText = false
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, func() string { return <-said }
}

func letter() *Mail {
	one := func(name string) []*mail.Address { return []*mail.Address{{Address: name + "@x.example"}} }
	return &Mail{From: one("me")[0], To: one("to"), Cc: one("cc"), Bcc: one("bcc")}
}

func TestSend(t *testing.T) {
	const login = "AUTH PLAIN LOGIN"
	accepts := map[string]string{"AUTH": "235 ok"}
	for name, test := range map[string]struct {
		extra   string
		answers map[string]string
		want    string // a part of the error
		isSent  bool
	}{
		"sent":                    {login, accepts, "", true},
		"without a login":         {"8BITMIME", nil, "", true},
		"the last size that fits": {"SIZE 5", nil, "", true},
		"no limit":                {"SIZE 0", nil, "", true},
		"too big":                 {"SIZE 4", nil, "too big", false},
		"a wrong password":        {login, map[string]string{"AUTH": "535 wrong"}, "SMTP login failed", false},
		"no secret without TLS":   {"AUTH LOGIN", nil, "no login without TLS", false},
		"a refused sender":        {"8BITMIME", map[string]string{"MAIL": "550 not you"}, "not you", false},
		"a refused address":       {"8BITMIME", map[string]string{"RCPT": "550 no such user"}, "to@x.example: 550", false},
		"a refused text":          {"8BITMIME", map[string]string{".": "554 spam"}, "554", false},
	} {
		t.Run(name, func(t *testing.T) {
			port, heard := post(t, test.extra, test.answers)
			err := Send(Config{Host: "127.0.0.1", Port: port, Security: "insecure", Username: "me", Password: "secret"}, letter(), []byte("Hello"))
			if (err == nil) != (test.want == "") || err != nil && !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v", err)
			}
			said := heard()
			if gotText := strings.Contains(said, "\nHello\n"); gotText != (test.isSent || test.answers["."] != "") {
				t.Error("the server got the text:", gotText)
			}
			for _, who := range []string{"to", "cc", "bcc"} {
				if test.isSent && !strings.Contains(said, "RCPT TO:<"+who+"@x.example>") {
					t.Error("no mail for", who)
				}
			}
		})
	}
}

// A connection that is not safe must not get the password.
func TestNoUnsafeLogin(t *testing.T) {
	for _, security := range []string{TLS, StartTLS, "", "none"} {
		port, heard := post(t, "AUTH PLAIN", map[string]string{"STARTTLS": "502 no", "AUTH": "235 ok"})
		if err := CheckSMTP(Config{Host: "127.0.0.1", Port: port, Security: security, Username: "me", Password: "secret"}); err == nil {
			t.Errorf("%q: no error", security)
		}
		if said := heard(); strings.Contains(said, "AUTH") {
			t.Errorf("%q: the password went out: %s", security, said)
		}
		server := &script{answers: map[string]string{"STARTTLS": "NO never"}}
		if _, err := open(Config{Host: "127.0.0.1", Port: server.listen(t), Security: security, Username: "me", Password: "secret"}); err == nil || server.heard("LOGIN") {
			t.Errorf("%q: %v, %q", security, err, server.said)
		}
	}
}

// A silent server must not block all other work.
func TestSilentStartTLS(t *testing.T) {
	old := helloTime
	helloTime = 50 * time.Millisecond
	t.Cleanup(func() { helloTime = old })
	server := &script{}
	start := time.Now()
	_, err := open(Config{Host: "127.0.0.1", Port: server.listen(t), Security: StartTLS, Username: "me", Password: "secret"})
	if err == nil || !server.heard("STARTTLS") || time.Since(start) > 5*time.Second {
		t.Error(err, server.said, time.Since(start))
	}
}

func TestLoginAuth(t *testing.T) {
	auth := &loginAuth{"me", "secret"}
	if way, first, err := auth.Start(&smtp.ServerInfo{TLS: true}); way != "LOGIN" || first != nil || err != nil {
		t.Error(way, first, err)
	}
	for question, want := range map[string]string{"Username:": "me", "User Name": "me", "Password:": "secret"} {
		if got, err := auth.Next([]byte(question), true); string(got) != want || err != nil {
			t.Errorf("%s: %q, %v", question, got, err)
		}
	}
	if got, err := auth.Next([]byte("ok"), false); got != nil || err != nil {
		t.Error("an answer after the end:", got, err)
	}
}
