package core

import (
	"net/url"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
)

// Unsub tells how to leave a sender.
type Unsub struct {
	Method string `json:"method"` // post (one click), mail, or link (opens in the browser)
	Host   string `json:"host"`
	URL    string `json:"url"` // for link only
	Risky  bool   `json:"risky"`
	Target string `json:"-"`
}

// UnsubOf reads the header. Senders that look fake never get a button.
func UnsubOf(msg *classify.Msg, group int) *Unsub {
	if group == groups.Suspicious || msg.DMARCFail {
		return nil
	}
	web, mailto := unsubTargets(msg.Unsub)
	// A verified sender is a real company. All other spam only learns that you exist.
	unsub := &Unsub{Risky: group == groups.Spam && !msg.AuthPass}
	switch {
	case web != "" && msg.UnsubPost && strings.HasPrefix(web, "https:"):
		unsub.Method, unsub.Target = "post", web
	case mailto != "":
		unsub.Method, unsub.Target = "mail", mailto
	case web != "":
		unsub.Method, unsub.Target, unsub.URL = "link", web, web
	default:
		return nil
	}
	if link, err := url.Parse(unsub.Target); err == nil {
		unsub.Host = link.Hostname()
		if unsub.Method == "mail" {
			unsub.Host = link.Opaque[strings.LastIndex(link.Opaque, "@")+1:]
		}
	}
	return unsub
}

// unsubTargets finds the best web link and the first address. A secure link wins.
func unsubTargets(header string) (web, mailto string) {
	for _, entry := range strings.Split(header, "<") {
		target, _, isClosed := strings.Cut(entry, ">")
		target = strings.TrimSpace(target)
		switch {
		case !isClosed:
		case strings.HasPrefix(strings.ToLower(target), "mailto:") && mailto == "":
			mailto = target
		case mailbox.WebLink(target) && (web == "" || strings.HasPrefix(web, "http:")):
			web = target
		}
	}
	return web, mailto
}
