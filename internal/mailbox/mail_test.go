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

func TestBuildHeader(t *testing.T) {
	people := func(names ...string) (out []*mail.Address) {
		for _, name := range names {
			out = append(out, &mail.Address{Address: name + "@x.example"})
		}
		return out
	}
	long := strings.Repeat("<old@x.example> ", maxRefs+5) + "<last@x.example>"
	letter := &Mail{From: people("me")[0], To: people("to"), Cc: people("cc"), Bcc: people("bcc"), Text: "Hi", InReplyTo: "last@x.example", References: long}
	for _, isDraft := range []bool{true, false} {
		raw, err := letter.Build(isDraft)
		if err != nil {
			t.Fatal(err)
		}
		head, err := mail.ReadMessage(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]bool{"To": true, "Cc": true, "Bcc": isDraft} {
			if got := strings.Contains(head.Header.Get(key), "<"+strings.ToLower(key)+"@x.example>"); got != want {
				t.Errorf("draft %v: %s is %q", isDraft, key, head.Header.Get(key))
			}
		}
		refs := strings.Fields(head.Header.Get("References"))
		if len(refs) != maxRefs || refs[len(refs)-1] != "<last@x.example>" {
			t.Error("the thread has", len(refs), "mails, the last is", refs[len(refs)-1])
		}
		if !strings.HasSuffix(letter.ID, "@x.example") {
			t.Error("the id shows another computer:", letter.ID)
		}
	}
	raw, err := (&Mail{From: people("me")[0], Text: "Hi"}).Build(true)
	if err != nil || strings.Contains(string(raw), "\nTo:") || strings.Contains(string(raw), "References:") {
		t.Error(string(raw), err)
	}
}
