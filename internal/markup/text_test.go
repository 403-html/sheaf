package markup

import "testing"

func TestPlain(t *testing.T) {
	for htm, want := range map[string]string{
		"<p>Hi</p><p>Anna</p>":                      "Hi\n\nAnna",
		"one<br>two":                                "one\ntwo",
		"<title>T</title><style>a{}</style>Text":    "Text",
		"</script>Text<script>run()</script> after": "Text after",
		"<p>a</p><p></p><p></p><p>b</p>":            "a\n\nb",
		"<b>bold</b>\n\tline":                       "bold line",
		"one\n<b>two</b>":                           "one two",
		"<div>\n  one\n</div>\n<div>two</div>":      "one\n\ntwo",
		"1 &lt; 2":                                  "1 < 2",
	} {
		if got := Plain(htm); got != want {
			t.Errorf("%q: %q, want %q", htm, got, want)
		}
	}
}

func TestWebLink(t *testing.T) {
	for link, want := range map[string]bool{"https://a.example/x": true, "http://a.example": true, "https:///x": false, "javascript:alert(1)": false, "/x": false, "mailto:a@b.example": false, "https://%zz": false} {
		if WebLink(link) != want {
			t.Errorf("%s: want %v", link, want)
		}
	}
}
