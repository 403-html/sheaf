package mailbox

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

// Rich makes HTML from the small Markdown of the editor. used is false if the
// text has no formatting, and then a plain mail is enough. Quotes do not count.
func Rich(text string) (out string, used bool) {
	var b strings.Builder
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	write := func(s string) {
		h, u := inline(s)
		used = used || u
		b.WriteString(h)
	}
	for i := 0; i < len(lines); {
		n := i
		switch l := lines[i]; {
		case strings.TrimSpace(l) == "":
			i++
		case strings.HasPrefix(l, ">"):
			var q []string
			for ; n < len(lines) && strings.HasPrefix(lines[n], ">"); n++ {
				q = append(q, strings.TrimPrefix(lines[n][1:], " "))
			}
			h, _ := Rich(strings.Join(q, "\n"))
			b.WriteString("<blockquote>" + h + "</blockquote>\n")
			i = n
		case heading.MatchString(l):
			m := heading.FindStringSubmatch(l)
			fmt.Fprintf(&b, "<h%d>", len(m[1]))
			write(m[2])
			fmt.Fprintf(&b, "</h%d>\n", len(m[1]))
			used = true
			i++
		case listEnd(lines, i) > i:
			tag, end := "ul", listEnd(lines, i)
			if m := number.FindStringSubmatch(l); m != nil {
				tag = "ol"
				b.WriteString(`<ol start="` + m[1] + `">`)
			} else {
				b.WriteString("<ul>")
			}
			for ; i < end; i++ {
				_, item, _ := strings.Cut(strings.TrimSpace(lines[i]), " ")
				b.WriteString("<li>")
				write(item)
				b.WriteString("</li>")
			}
			b.WriteString("</" + tag + ">\n")
			used = true
		default:
			b.WriteString("<p>")
			for ; n < len(lines); n++ {
				l := lines[n]
				if strings.TrimSpace(l) == "" || n > i && (strings.HasPrefix(l, ">") || heading.MatchString(l) || listEnd(lines, n) > n) {
					break
				}
				if n > i {
					b.WriteString("<br>\n")
				}
				write(l)
			}
			b.WriteString("</p>\n")
			i = n
		}
	}
	return b.String(), used
}

var (
	heading = regexp.MustCompile(`^(#{1,3}) +(\S.*)$`)
	bullet  = regexp.MustCompile(`^\s*[-*] +\S`)
	number  = regexp.MustCompile(`^\s*(\d{1,3})\. +\S`)
	webURL  = regexp.MustCompile(`^https?://[^\s<>"]*[^\s<>".,;:!?)\]*]`)
)

// listEnd gives the line after the list. One line with a number is no list:
// it can be a date, such as "30. grudnia".
func listEnd(lines []string, i int) int {
	kind := bullet
	if number.MatchString(lines[i]) {
		kind = number
	}
	n := i
	for n < len(lines) && kind.MatchString(lines[n]) {
		n++
	}
	if kind == number && n == i+1 {
		return i
	}
	return n
}

func space(s string) bool { return s == "" || strings.ContainsAny(s[:1], " \t") }

func letter(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 || c == '_'
}

// inline handles **bold**, *italic*, `code`, [text](link) and bare links.
func inline(s string) (out string, used bool) {
	var b strings.Builder
	wrap := func(tag, in string) {
		h, _ := inline(in)
		b.WriteString("<" + tag + ">" + h + "</" + tag + ">")
		used = true
	}
	for i := 0; i < len(s); {
		r, word := s[i:], i > 0 && letter(s[i-1])
		if len(r) > 1 && r[0] == '\\' && strings.IndexByte("*`[", r[1]) >= 0 {
			b.WriteByte(r[1])
			used = true
			i += 2
			continue
		}
		if strings.HasPrefix(r, "**") && !space(r[2:]) {
			if n := closing(r[2:], "**"); n > 0 {
				wrap("strong", r[2:2+n])
				i += n + 4
				continue
			}
		} else if r[0] == '*' && !word && !space(r[1:]) {
			if n := closing(r[1:], "*"); n > 0 {
				wrap("em", r[1:1+n])
				i += n + 2
				continue
			}
		}
		if r[0] == '`' {
			if n := strings.IndexByte(r[1:], '`'); n > 0 {
				b.WriteString("<code>" + html.EscapeString(r[1:1+n]) + "</code>")
				used = true
				i += n + 2
				continue
			}
		}
		if r[0] == '[' {
			if m := link.FindStringSubmatch(r); m != nil {
				b.WriteString(`<a href="` + html.EscapeString(m[2]) + `">`)
				h, _ := inline(noLink.Replace(m[1]))
				b.WriteString(h + "</a>")
				used = true
				i += len(m[0])
				continue
			}
		}
		if u := webURL.FindString(r); u != "" && !word {
			u = html.EscapeString(u)
			b.WriteString(`<a href="` + u + `">` + noLink.Replace(u) + `</a>`)
			i += len(webURL.FindString(r))
			continue
		}
		b.WriteString(html.EscapeString(r[:1]))
		i++
	}
	return strings.ReplaceAll(b.String(), "\u200b", ""), used
}

var (
	link = regexp.MustCompile(`^\[([^\]\n]+)\]\(((?:https?://|mailto:)[^\s()<>"]+)\)`)
	// A link inside the text of a link is not possible.
	noLink = strings.NewReplacer("://", ":\u200b//")
)

// closing finds the end mark. It must follow a character that is not a space.
func closing(s, mark string) int {
	for n := 1; n+len(mark) <= len(s); n++ {
		if s[n-1] == '\\' {
			continue
		}
		if mark == "*" && strings.HasPrefix(s[n:], "**") {
			end := closing(s[n+2:], "**")
			if end <= 0 {
				return -1
			}
			n += end + 3
			continue
		}
		if !strings.HasPrefix(s[n:], mark) || strings.ContainsAny(s[n-1:n], " \t") {
			continue
		}
		if mark == "**" && strings.HasPrefix(s[n:], "***") {
			n++ // "***": the first star ends the italic text inside
		}
		if after := n + len(mark); mark == "*" && after < len(s) && letter(s[after]) {
			continue
		}
		return n
	}
	return -1
}

// styled adds the few styles that mail programs need.
func styled(h string) string {
	return strings.ReplaceAll(h, "<blockquote>", `<blockquote style="margin:0 0 0 .8ex;border-left:2px solid #ccc;padding-left:1ex">`)
}

// Source gives the text for the editor. lost is true if the mail has pictures
// or tables, because the editor cannot keep them.
func (b *Body) Source() (text string, lost bool) {
	if b.HTML == "" {
		return b.Text, false
	}
	// The app wrote this mail, so its text is the source.
	flat := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	if h, _ := Rich(b.Text); flat(styled(h)) == flat(b.HTML) {
		return b.Text, false
	}
	doc, err := xhtml.Parse(strings.NewReader(b.HTML))
	if err != nil {
		return b.Text, true
	}
	r := reader{}
	text = lay(r.read(doc, mood{}))
	return text, r.lost
}

type reader struct{ lost bool }

type mood struct{ bold, italic, pre bool }

const (
	line = "\x01" // a new line starts here
	para = "\x02" // a new paragraph starts here
)

// lay turns the marks into line breaks.
func lay(s string) string {
	b := []byte{}
	at := func(t string) bool { return len(b) == 0 || strings.HasSuffix(string(b[max(0, len(b)-2):]), t) }
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == line[0]:
			if !at("\n") {
				b = append(b, '\n')
			}
		case c == para[0]:
			for !at("\n\n") {
				b = append(b, '\n')
			}
		case c == ' ' && at("\n"):
		default:
			b = append(b, c)
		}
	}
	return strings.TrimSpace(blanks.ReplaceAllString(string(b), "\n\n"))
}

var (
	blanks = regexp.MustCompile(`[ ]*\n\s*\n\s*`)
	spaces = regexp.MustCompile(`[ \t\r\n\x01\x02]+`)
	heavy  = regexp.MustCompile(`font-weight:\s*(bold|[6-9]00)`)
	light  = regexp.MustCompile(`font-weight:\s*(normal|[1-5]00)`)
	slant  = regexp.MustCompile(`font-style:\s*italic`)
	hidden = regexp.MustCompile(`display:\s*none`)
	marks  = strings.NewReplacer("*", `\*`, "`", "\\`", "[", `\[`)
)

func (r *reader) read(n *xhtml.Node, m mood) string {
	if n.Type == xhtml.TextNode {
		s := strings.ReplaceAll(n.Data, "\u00a0", " ")
		if m.pre {
			s = strings.NewReplacer("\r", "", line, "", para, "").Replace(s)
		} else {
			s = spaces.ReplaceAllString(s, " ")
		}
		if _, used := inline(s); used {
			s = marks.Replace(s)
		}
		return s
	}
	if n.Type != xhtml.ElementNode && n.Type != xhtml.DocumentNode {
		return ""
	}
	attr := func(k string) string {
		for _, a := range n.Attr {
			if a.Key == k {
				return a.Val
			}
		}
		return ""
	}
	style, was := strings.ToLower(attr("style")), m
	if hidden.MatchString(style) {
		return ""
	}
	head := len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6'
	switch n.Data {
	case "script", "style", "title", "head":
		return ""
	case "br":
		return "\n"
	case "img":
		r.lost = true
		return ""
	case "table":
		r.lost = true
	case "b", "strong":
		m.bold = true
	case "i", "em":
		m.italic = true
	case "pre":
		m.pre = true
	}
	if heavy.MatchString(style) {
		m.bold = true
	} else if light.MatchString(style) && !was.bold {
		m.bold = false
	}
	if slant.MatchString(style) {
		m.italic = true
	}
	mark := ""
	if m.bold && !was.bold && !head {
		mark = "**"
	}
	if m.italic && !was.italic {
		mark += "*"
	}
	if head {
		m.bold = true // a heading is bold already
	}
	var b strings.Builder
	item := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Data == "li" && c.Type == xhtml.ElementNode {
			item++
			sign := "- "
			if n.Data == "ol" {
				sign = fmt.Sprintf("%d. ", item)
			}
			b.WriteString(line + sign + strings.TrimLeft(lay(r.read(c, m)), " ") + line)
			continue
		}
		b.WriteString(r.read(c, m))
	}
	s := b.String()
	if mark != "" {
		s = around(s, mark)
	}
	switch {
	case head:
		if t := strings.TrimSpace(spaces.ReplaceAllString(s, " ")); t != "" {
			return para + strings.Repeat("#", min(3, int(n.Data[1]-'0'))) + " " + t + para
		}
		return para
	case n.Data == "a":
		href, t := strings.TrimSpace(attr("href")), strings.TrimSpace(spaces.ReplaceAllString(s, " "))
		href = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(href)
		full := "[" + t + "](" + href + ")"
		if t == "" || t == href || t+"/" == href || "mailto:"+t == href || link.FindString(full) != full {
			return s
		}
		return full
	case n.Data == "blockquote":
		t := lay(s)
		if t == "" {
			return para
		}
		return para + "> " + strings.ReplaceAll(t, "\n", "\n> ") + para
	}
	switch n.Data {
	case "p", "ul", "ol", "table", "hr", "pre":
		return para + s + para
	case "div", "tr", "section", "article", "address", "dt", "dd":
		return line + s + line
	case "td", "th":
		return s + " "
	}
	return s
}

// around puts the mark next to the words, on each line.
func around(s, mark string) string {
	back := mark
	return cell.ReplaceAllStringFunc(s, func(t string) string {
		c := strings.TrimSpace(t)
		if c == "" {
			return t
		}
		at := strings.Index(t, c)
		return t[:at] + mark + c + back + t[at+len(c):]
	})
}

var cell = regexp.MustCompile(`[^\n\x01\x02]+`)
