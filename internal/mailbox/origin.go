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

func originOf(header message.Header) Origin {
	origin := Origin{SignedBy: []string{}, Checks: []Check{}, MessageID: clean(header.Get("Message-Id"))}
	path := clean(header.Get("Return-Path"))
	if match := inBrackets.FindStringSubmatch(path); match != nil {
		path = match[1]
	}
	if _, domain, ok := strings.Cut(path, "@"); ok {
		origin.SentBy = strings.ToLower(domain)
	}
	for fields := header.FieldsByKey("Dkim-Signature"); fields.Next(); {
		if match := signDomain.FindStringSubmatch(fields.Value()); match != nil {
			if domain := strings.ToLower(clean(match[1])); !slices.Contains(origin.SignedBy, domain) && len(origin.SignedBy) < 4 {
				origin.SignedBy = append(origin.SignedBy, domain)
			}
		}
	}
	origin.List = clean(decode(header.Get("List-Id")))
	// Only the first header comes from the receiving server.
	server, rest, _ := strings.Cut(comment.ReplaceAllString(header.Get("Authentication-Results"), " "), ";")
	for _, match := range checkResult.FindAllStringSubmatch(rest, -1) {
		check := Check{strings.ToUpper(match[1]), strings.ToLower(match[2])}
		if !slices.ContainsFunc(origin.Checks, func(known Check) bool { return known.Name == check.Name }) {
			origin.Checks = append(origin.Checks, check)
		}
	}
	if names := strings.Fields(clean(server)); len(names) > 0 && len(origin.Checks) > 0 {
		origin.CheckedBy = names[0]
	}
	return origin
}
