package markup

import (
	"strings"
	"testing"
)

func TestRich(t *testing.T) {
	for text, want := range map[string]string{
		"**Hi** *you*":                   "<p><strong>Hi</strong> <em>you</em></p>",
		"***both***":                     "<p><strong><em>both</em></strong></p>",
		"*a **b** c*":                    "<p><em>a <strong>b</strong> c</em></p>",
		"**a *b* c**":                    "<p><strong>a <em>b</em> c</strong></p>",
		"[Go](https://x.y/?a&b)":         `<p><a href="https://x.y/?a&amp;b">Go</a></p>`,
		"[a **b**](https://x.y)":         `<p><a href="https://x.y">a <strong>b</strong></a></p>`,
		"[https://bank.pl](https://x.y)": `<p><a href="https://x.y">https://bank.pl</a></p>`,
		"- a\n- **b**":                   "<ul><li>a</li><li><strong>b</strong></li></ul>",
		"1. a\n2. b":                     `<ol start="1"><li>a</li><li>b</li></ol>`,
		"# Ż <b>":                        "<h1>Ż &lt;b&gt;</h1>",
		"`a*b*c`":                        "<p><code>a*b*c</code></p>",
		"*a * b*":                        "<p><em>a * b</em></p>",
		`**a\** b**`:                     "<p><strong>a** b</strong></p>",
		`\*no\*`:                         "<p>*no*</p>",
		"zażółć **gęślą** jaźń":          "<p>zażółć <strong>gęślą</strong> jaźń</p>",
	} {
		if got, used := Rich(text); strings.TrimSpace(got) != want || !used {
			t.Errorf("%q\n got %s\nwant %s", text, got, want)
		}
	}
	// Normal text stays a plain mail.
	for _, text := range []string{"Hi\n\n30. grudnia\n-- \nOla", "2*3*4 and 5 * 6 * 7", "a_b_c", "> **old**\n> - x", "see https://x.y/a*b", "[x](javascript:alert(1))", "**", "* ", "", "****", "`", "[]()", "*a", "<b>x</b>"} {
		if host, used := Rich(text); used || strings.Contains(host, "javascript:alert(1)\"") {
			t.Errorf("%q has formatting: %s", text, host)
		}
	}
}

func TestSource(t *testing.T) {
	for text, want := range map[string]string{
		`<div>Hi <b>Ola</b>,</div><div><br></div><div>see <a href="https://x.y/a">this</a></div>`: "Hi **Ola**,\n\nsee [this](https://x.y/a)",
		`<p>a<strong> b </strong>c</p><p>d<br>e</p>`:                                              "a **b** c\n\nd\ne",
		`<ul><li>one</li><li><p>two</p></li></ul><ol><li>x</li><li>y</li></ol>`:                   "- one\n- two\n\n1. x\n2. y",
		`<blockquote><p>q</p><p>r</p></blockquote>`:                                               "> q\n> \n> r",
		`<span style="font-weight: 700">x</span> <a href="mailto:a@b.c">a@b.c</a>`:                "**x** a@b.c",
		`<style>p{}</style><h2><b>T</b></h2>2 *x* 3`:                                              "## T\n\n2 \\*x\\* 3",
		`<b style="font-weight:normal">doc</b>`:                                                   "doc",
		`<p>a <em>b</em> <i>c</i> <i>d <em>e</em></i></p>`:                                        "a *b* *c* *d e*",
		`<p>a<!-- note --></p><p style="display:none">no</p>`:                                     "a",
		`<p><b> </b>a</p><h3></h3><blockquote> </blockquote><p>b</p>`:                             "a\n\nb",
		"<pre>a\n\x01b   c</pre>":                                                                 "a\nb   c",
		`<a href="https://x.y/(a)">b</a>`:                                                         "[b](https://x.y/%28a%29)",
		`<a href="https://x.y/">https://x.y</a>`:                                                  "https://x.y",
		`<a href="javascript:x">b</a>`:                                                            "b",
		`<section>a</section><address>b</address>`:                                                "a\nb",
		`<h6>T</h6>`:           "### T",
		`<p><b>a<br>b</b></p>`: "**a**\n**b**",
	} {
		if got, lost := Source("old", text); got != want || lost {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
	if text, lost := Source("**Hi**\r\n", ""); text != "**Hi**\r\n" || lost {
		t.Error("a mail without HTML keeps its text:", text, lost)
	}
	if text, lost := Source("**Hi**\r\n", "<p><strong>Hi</strong></p>\r\n"); text != "**Hi**\r\n" || lost {
		t.Error("the own mail keeps its text:", text, lost)
	}
	if text, lost := Source("", `<table><tr><td>a</td><td>b</td></tr></table><img src=x>`); text != "a b" || !lost {
		t.Errorf("%q %v", text, lost)
	}
}

func FuzzRich(fuzz *testing.F) {
	fuzz.Add("**a *b* `c` [d](https://e.f) \\* ***")
	fuzz.Fuzz(func(t *testing.T, text string) {
		host, _ := Rich(text)
		if strings.Contains(host, "<script") {
			t.Fatal(host)
		}
		Source("x", text)
	})
}
