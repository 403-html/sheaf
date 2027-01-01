package pattern

import (
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"Re: Fwd: [acme/shop] Run failed: CI - feat/login (a1b2c3d)": "acme/shop run failed ci *",
		"AW: Ihre Rechnung Nr. 4711 vom 12. März 2026":               "ihre rechnung nr * vom *",
		"Report for 3 May 2026":                                      "report for *",
		"You may like this":                                          "you may like this",
		"build-42-failed on main":                                    "* failed on *",
		"Your 2FA is off":                                            "your 2fa is off",
		"See https://x.example/a?b=1 now":                            "see * now",
		"(SHOP-12) Status changed":                                   "* status changed",
		"u/Dave_ replied to your post in r/no":                       "* replied to your post in *",
		"u/_x-failed mentioned you in r/news.":                       "* mentioned you in *",
		"@anna invited you to r/a and/or tcp/ip":                     "* invited you to * and/or tcp/ip",
		"":                                                           "",
	} {
		if got := strings.Join(Parse(text), " "); got != want {
			t.Errorf("Parse(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestSignalWordsNeverMerge(t *testing.T) {
	for _, pair := range [][2]string{
		{"nightly build job has passed today", "nightly build job has failed today"},
		{"your weekly team report is ready", "your urgent team report is ready"},
		{"ihre neue nachricht ist jetzt da", "ihre neue rechnung ist jetzt da"},
		{"masz nową wiadomość w swoim panelu", "masz nową fakturę w swoim panelu"},
	} {
		if match, ok := Merge(Parse(pair[0]), Parse(pair[1])); ok {
			t.Errorf("merged %q into %q", pair, match)
		}
	}
	tpl := strings.Fields("deploy of ? is done")
	if !Match(tpl, Parse("Deploy of web is done")) || Match(tpl, Parse("Deploy of password is done")) {
		t.Error("a wildcard must accept normal words and reject signal words")
	}
}

func TestMergeLimit(t *testing.T) {
	parse := strings.Fields
	first, ok := Merge(parse("status of web is green"), parse("status of api is green"))
	if !ok || strings.Join(first, " ") != "status of ? is green" {
		t.Fatal(first, ok)
	}
	// The limit counts all differences, so merges can not drift apart.
	if _, ok := Merge(first, parse("status of api is blue")); ok {
		t.Error("two of five words differ")
	}
	if _, ok := Merge(parse("hello big world"), parse("hello small world")); ok {
		t.Error("one of three words differs")
	}
}

func TestSpamTag(t *testing.T) {
	for text, want := range map[string]bool{"[SPAM] Offer": true, "Re: ***SPAM*** Offer": true, "{Spam?} Offer": true, "[Suspected Spam] Offer": true, "SPAM: Offer": true,
		"Offer": false, "Your spam report": false, "[acme/spam-filter-service] Run failed": false} {
		if SpamTag(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
	if Clean("Re: [SPAM] Offer") != "offer" {
		t.Error("the tag must not change the pattern")
	}
}

func TestCovers(t *testing.T) {
	for _, test := range []struct {
		broad, narrow string
		want          bool
	}{
		{"* replied to your comment in ?", "? replied to your comment in r/poland", true},
		{"* replied to your comment in *", "* replied to your comment in ?", false},
		{"* replied to your comment in ?", "* replied to your comment in *", true},
		{"* replied to your post in ?", "? replied to your comment in r/poland", false},
		{"report of ? is ready", "report of web is ready", true},
		{"report of ? is ready", "report of password is ready", false},
		{"report * is ready", "report ? is ready", false},
	} {
		if got := Covers(strings.Fields(test.broad), strings.Fields(test.narrow)); got != test.want {
			t.Errorf("%q covers %q: %v", test.broad, test.narrow, got)
		}
	}
}

func TestHoles(t *testing.T) {
	for _, test := range []struct {
		pat      string
		subjects []string
		kinds    string
		example  string
	}{
		{"build * finished in * min", []string{"Build #4812 finished in 7 min"}, "number number", "4812"},
		{"report for *", []string{"Report for 3 May 2026", "Report for Monday"}, "date", "3 may 2026"},
		{"report for *", []string{"Report for 2026-05-03"}, "date", "2026-05-03"},
		{"invoice of * is ready", []string{"Invoice of 12.50 is ready"}, "number", "12.50"},
		{"new post in *", []string{"New post in r/golang", "New post in r/linux"}, "name", "r/golang"},
		{"run passed on *", []string{"Run passed on main"}, "branch", "main"},
		{"ci *", []string{"CI main (badd9e8)", "CI feat/login (12ab34c)", "CI main (1234567)"}, "branch", "main badd9e8"},
		{"see *", []string{"See https://x.example/a?b=1"}, "link", "https://x.example/a?b=1"},
		{"order * sent", []string{"Order AB-1234-X sent", "Order 77 sent"}, "id", "ab-1234-x"},
		{"seen by *", []string{"Seen by @anna", "Seen by main"}, "value", "@anna"},
		{"jira * changed to ?", []string{"JIRA SHOP-12 changed to Review"}, "id word", "shop-12"},
		{"weekly news **", []string{"Weekly news: ten tips for spring"}, "text", "ten tips for spring"},
		{Others, []string{"Five games you love"}, "text", "five games you love"},
		{"unknown *", nil, "value", ""},
	} {
		holes := Holes(strings.Fields(test.pat), test.subjects)
		var kinds []string
		for _, hole := range holes {
			kinds = append(kinds, hole.Kind)
		}
		if strings.Join(kinds, " ") != test.kinds {
			t.Error(test.pat, kinds)
		}
		if test.example != "" && (len(holes[0].Examples) == 0 || holes[0].Examples[0] != test.example) {
			t.Error(test.pat, holes[0].Examples)
		}
		for _, text := range test.subjects {
			if !strings.Contains(test.pat, Rest) && len(Parse(text)) != len(strings.Fields(test.pat)) {
				t.Error(text, Parse(text))
			}
		}
	}
}

func TestHoleShortensLongText(t *testing.T) {
	long := strings.Repeat("ł", maxExample)
	holes := Holes([]string{"order", Rest}, []string{"order " + long, "order " + long + "x"})
	if len(holes) != 1 || !slices.Equal(holes[0].Examples, []string{long, strings.Repeat("ł", maxExample-1) + "…"}) {
		t.Errorf("%+v", holes)
	}
}

func TestMergeNeedsSameLength(t *testing.T) {
	first := []string{"your", "order", "was", "sent"}
	if _, ok := Merge(first, first[:3]); ok {
		t.Error("another length is another pattern")
	}
	if got, ok := Merge(first, []string{"your", "order", "is", "sent"}); !ok || got[2] != Any {
		t.Error(got, ok)
	}
}
