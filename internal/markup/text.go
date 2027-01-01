package markup

import (
	"errors"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

var leave = regexp.MustCompile(`(?i)(unsubscri|opt[- ]?out|stop receiving|email preferences|abmelden|abbestellen|austragen|newsletter abbest|wypisz|wypisać|rezygn|zrezygn|désabonn|désinscri|darse de baja|cancelar suscrip|annulla iscri|disiscri|afmelden|uitschrijven)`)

var textLink = regexp.MustCompile(`https?://[^\s<>"]+`)

// FindUnsub looks for an unsubscribe link in the text of a mail.
func FindUnsub(htm, text string) string {
	if htm != "" {
		return unsubInHTML(htm)
	}
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		address := strings.TrimRight(textLink.FindString(lines[i]), ".,;:!?)")
		if address != "" && WebLink(address) && (leave.MatchString(lines[i]) || i > 0 && leave.MatchString(lines[i-1])) {
			return address
		}
	}
	return ""
}

func unsubInHTML(htm string) (found string) {
	href, label := "", ""
	tokens := html.NewTokenizer(strings.NewReader(htm))
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		token := tokens.Token()
		isLink := token.Data == "a"
		switch {
		case kind == html.StartTagToken && isLink:
			href, label = strings.TrimSpace(attrOf(token.Attr, "href")), ""
		case kind == html.TextToken:
			label += token.Data
		case kind == html.EndTagToken && isLink:
			if WebLink(href) && (leave.MatchString(label) || leave.MatchString(href)) {
				found = href // the last one is normally in the footer
			}
			href = ""
		}
	}
	return found
}

func attrOf(list []html.Attribute, key string) string {
	i := slices.IndexFunc(list, func(attr html.Attribute) bool { return attr.Key == key })
	if i < 0 {
		return ""
	}
	return list[i].Val
}

// WebLink accepts absolute http and https links only.
func WebLink(target string) bool {
	address, err := url.Parse(target)
	return err == nil && (address.Scheme == "https" || address.Scheme == "http") && address.Host != ""
}

var (
	sourceSpace = regexp.MustCompile(`[ \t\r\n]+`) // a line of the source is only a space for the reader
	aroundLine  = regexp.MustCompile(` *\n *`)
	manyLines   = regexp.MustCompile(`\n\s*\n+`)
)

// Plain turns HTML into text, for replies.
func Plain(htm string) string {
	tokens := html.NewTokenizer(strings.NewReader(htm))
	var builder strings.Builder
	skip := 0
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if !errors.Is(tokens.Err(), io.EOF) { // uncovered: a text in memory has no other error
				return ""
			}
			break
		}
		tok := tokens.Token()
		switch kind {
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			switch tok.Data {
			case "script", "style", "title":
				if kind == html.StartTagToken {
					skip++
				} else if skip > 0 {
					skip--
				}
			case "p", "br", "div", "tr", "li", "h1", "h2", "h3", "h4", "table", "blockquote":
				builder.WriteString("\n")
			}
		case html.TextToken:
			if skip == 0 {
				builder.WriteString(sourceSpace.ReplaceAllString(tok.Data, " "))
			}
		}
	}
	lines := aroundLine.ReplaceAllString(builder.String(), "\n")
	return strings.TrimSpace(manyLines.ReplaceAllString(lines, "\n\n"))
}
