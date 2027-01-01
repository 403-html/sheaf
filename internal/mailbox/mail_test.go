package mailbox

import (
	"net/mail"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/markup"
)

func TestBuildRich(t *testing.T) {
	src := "**Hi** Ola\n\n\n- a\n- b\n\n> old"
	for _, files := range [][]File{nil, {{Name: "a.txt", Data: []byte("a")}}} {
		oneMail := &Mail{From: &mail.Address{Address: "a@b.c"}, To: []*mail.Address{{Address: "d@e.f"}}, Text: src, Files: files}
		raw, err := oneMail.Build(false)
		body := ParseBody(raw)
		if err != nil || !strings.Contains(string(raw), "multipart/alternative") || !strings.Contains(body.HTML, "<strong>Hi</strong>") || !strings.Contains(body.HTML, "border-left") || len(body.Files) != len(files) {
			t.Fatal(err, string(raw))
		}
		if text, lost := markup.Source(body.Text, body.HTML); strings.ReplaceAll(text, "\r\n", "\n") != src || lost {
			t.Fatalf("%q", text)
		}
		oneMail.Plain = true
		if raw, _ = oneMail.Build(false); strings.Contains(string(raw), "text/html") {
			t.Fatal(string(raw))
		}
		oneMail.Plain, oneMail.Text = false, "Hi"
		if raw, _ = oneMail.Build(false); strings.Contains(string(raw), "text/html") {
			t.Fatal(string(raw))
		}
	}
}
