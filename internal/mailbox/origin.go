package mailbox

import (
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-message"
)

// Origin says how a mail came here. It is for display only.
type Origin struct {
	MessageID string   `json:"messageId"`
	SentBy    string   `json:"sentBy"`   // domain that gets the bounces
	SignedBy  []string `json:"signedBy"` // domains of the DKIM signatures, not verified here
	List      string   `json:"list"`
	Checks    []Check  `json:"checks"`
	CheckedBy string   `json:"checkedBy"` // the server that wrote the checks
}

// Check is one result, for example spf and pass.
type Check struct {
	Name   string `json:"name"`
	Result string `json:"result"`
}

var (
	checkResult = regexp.MustCompile(`(?i)(?:^|[;\s])(spf|dkim|dmarc)\s*=\s*([a-z]+)`)
	signDomain  = regexp.MustCompile(`(?i)(?:^|;)\s*d\s*=\s*([^;\s]+)`)
	inBrackets  = regexp.MustCompile(`<([^<>]*)>`)
	comment     = regexp.MustCompile(`\([^()]*\)`)
)

func originOf(h message.Header) Origin {
	o := Origin{SignedBy: []string{}, Checks: []Check{}, MessageID: clean(h.Get("Message-Id"))}
	path := clean(h.Get("Return-Path"))
	if m := inBrackets.FindStringSubmatch(path); m != nil {
		path = m[1]
	}
	if _, d, ok := strings.Cut(path, "@"); ok {
		o.SentBy = strings.ToLower(d)
	}
	for f := h.FieldsByKey("Dkim-Signature"); f.Next(); {
		if m := signDomain.FindStringSubmatch(f.Value()); m != nil {
			if d := strings.ToLower(clean(m[1])); !slices.Contains(o.SignedBy, d) && len(o.SignedBy) < 4 {
				o.SignedBy = append(o.SignedBy, d)
			}
		}
	}
	o.List = clean(decode(h.Get("List-Id")))
	// Only the first header comes from the receiving server.
	by, rest, _ := strings.Cut(comment.ReplaceAllString(h.Get("Authentication-Results"), " "), ";")
	for _, m := range checkResult.FindAllStringSubmatch(rest, -1) {
		c := Check{strings.ToUpper(m[1]), strings.ToLower(m[2])}
		if !slices.ContainsFunc(o.Checks, func(x Check) bool { return x.Name == c.Name }) {
			o.Checks = append(o.Checks, c)
		}
	}
	if f := strings.Fields(clean(by)); len(f) > 0 && len(o.Checks) > 0 {
		o.CheckedBy = f[0]
	}
	return o
}
