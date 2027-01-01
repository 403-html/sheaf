// Package markup changes text between the small Markdown of the editor and the HTML of mails.
package markup

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

const (
	bold    = "**"
	maxHead = 3 // the page shows three sizes of a heading
)

// Rich makes HTML from the small Markdown of the editor. used is false if the
// text has no formatting, and then a plain mail is enough. Quotes do not count.
func Rich(text string) (out string, used bool) {
	page := &writer{lines: strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")}
	for i := 0; i < len(page.lines); {
		switch line := page.lines[i]; {
		case strings.TrimSpace(line) == "":
			i++
		case isQuote(line):
			i = page.quote(i)
		case heading.MatchString(line):
			page.heading(line)
			i++
		case listEnd(page.lines, i) > i:
			i = page.list(i, listEnd(page.lines, i))
		default:
			i = page.paragraph(i)
		}
	}
	return page.out.String(), page.used
}

func isQuote(line string) bool { return strings.HasPrefix(line, ">") }

// writer turns lines into HTML. Each block returns the number of the next line.
type writer struct {
	lines []string
	out   strings.Builder
	used  bool
}

func (w *writer) piece(text string) {
	markup, used := inline(text)
	w.used = w.used || used
	w.out.WriteString(markup)
}

func (w *writer) quote(i int) int {
	var inside []string
	for ; i < len(w.lines) && isQuote(w.lines[i]); i++ {
		inside = append(inside, strings.TrimPrefix(w.lines[i][1:], " "))
	}
	markup, _ := Rich(strings.Join(inside, "\n"))
	w.out.WriteString("<blockquote>" + markup + "</blockquote>\n")
	return i
}

func (w *writer) heading(line string) {
	match := heading.FindStringSubmatch(line)
	fmt.Fprintf(&w.out, "<h%d>", len(match[1]))
	w.piece(match[2])
	fmt.Fprintf(&w.out, "</h%d>\n", len(match[1]))
	w.used = true
}

func (w *writer) list(i, end int) int {
	tag, start := "ul", "<ul>"
	if match := number.FindStringSubmatch(w.lines[i]); match != nil {
		tag, start = "ol", `<ol start="`+match[1]+`">`
	}
	w.out.WriteString(start)
	for ; i < end; i++ {
		_, item, _ := strings.Cut(strings.TrimSpace(w.lines[i]), " ")
		w.out.WriteString("<li>")
		w.piece(item)
		w.out.WriteString("</li>")
	}
	w.out.WriteString("</" + tag + ">\n")
	w.used = true
	return end
}

func (w *writer) paragraph(start int) int {
	w.out.WriteString("<p>")
	next := start
	for ; next < len(w.lines); next++ {
		if line := w.lines[next]; strings.TrimSpace(line) == "" || next > start && (isQuote(line) || heading.MatchString(line) || listEnd(w.lines, next) > next) {
			break
		}
		if next > start {
			w.out.WriteString("<br>\n")
		}
		w.piece(w.lines[next])
	}
	w.out.WriteString("</p>\n")
	return next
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
	next := i
	for next < len(lines) && kind.MatchString(lines[next]) {
		next++
	}
	if kind == number && next == i+1 {
		return i
	}
	return next
}

func space(text string) bool { return text == "" || strings.ContainsAny(text[:1], " \t") }

func letter(char byte) bool {
	return char >= '0' && char <= '9' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= 0x80 || char == '_'
}

// inline handles **bold**, *italic*, `code`, [text](link) and bare links.
func inline(text string) (out string, used bool) {
	var builder strings.Builder
	for i := 0; i < len(text); {
		inWord := i > 0 && letter(text[i-1])
		markup, size := formatted(text[i:], inWord)
		used = used || size > 0
		if size == 0 {
			markup, size = bareLink(text[i:], inWord)
		}
		if size == 0 {
			markup, size = html.EscapeString(text[i:i+1]), 1
		}
		builder.WriteString(markup)
		i += size
	}
	return strings.ReplaceAll(builder.String(), "\u200b", ""), used
}

// formatted reads one formatted piece at the start. size is 0 if there is none.
func formatted(text string, inWord bool) (markup string, size int) {
	switch {
	case len(text) > 1 && text[0] == '\\' && strings.IndexByte("*`[", text[1]) >= 0:
		return text[1:2], 2
	case strings.HasPrefix(text, bold) && !space(text[len(bold):]):
		return wrapped(text, bold, "strong")
	case text[0] == '*' && !inWord:
		return wrapped(text, "*", "em")
	case text[0] == '`':
		if end := strings.IndexByte(text[1:], '`'); end > 0 {
			return "<code>" + html.EscapeString(text[1:1+end]) + "</code>", end + 2
		}
	case text[0] == '[':
		if match := link.FindStringSubmatch(text); match != nil {
			label, _ := inline(noLink.Replace(match[1]))
			return `<a href="` + html.EscapeString(match[2]) + `">` + label + "</a>", len(match[0])
		}
	}
	return "", 0
}

func wrapped(text, mark, tag string) (markup string, size int) {
	inner := text[len(mark):]
	if space(inner) {
		return "", 0
	}
	end := closing(inner, mark)
	if end <= 0 {
		return "", 0
	}
	markup, _ = inline(inner[:end])
	return "<" + tag + ">" + markup + "</" + tag + ">", end + 2*len(mark)
}

func bareLink(text string, inWord bool) (markup string, size int) {
	found := webURL.FindString(text)
	if found == "" || inWord {
		return "", 0
	}
	address := html.EscapeString(found)
	return `<a href="` + address + `">` + noLink.Replace(address) + `</a>`, len(found)
}

var (
	link = regexp.MustCompile(`^\[([^\]\n]+)\]\(((?:https?://|mailto:)[^\s()<>"]+)\)`)
	// A link inside the text of a link is not possible.
	noLink = strings.NewReplacer("://", ":\u200b//")
)

// closing finds the end mark. It must follow a character that is not a space.
func closing(text, mark string) int {
	for index := 1; index+len(mark) <= len(text); index++ {
		if text[index-1] == '\\' {
			continue
		}
		if mark == "*" && strings.HasPrefix(text[index:], "**") {
			end := closing(text[index+2:], "**")
			if end <= 0 {
				return -1
			}
			index += end + 2*len(bold) - 1
			continue
		}
		if !strings.HasPrefix(text[index:], mark) || strings.ContainsAny(text[index-1:index], " \t") {
			continue
		}
		if mark == "**" && strings.HasPrefix(text[index:], "***") {
			index++ // "***": the first star ends the italic text inside
		}
		if after := index + len(mark); mark == "*" && after < len(text) && letter(text[after]) {
			continue
		}
		return index
	}
	return -1
}

// Styled adds the few styles that mail programs need.
func Styled(markup string) string {
	return strings.ReplaceAll(markup, "<blockquote>", `<blockquote style="margin:0 0 0 .8ex;border-left:2px solid #ccc;padding-left:1ex">`)
}

// Source gives the text for the editor, from the two forms of a mail. lost is true if the mail
// has pictures or tables, because the editor cannot keep them.
func Source(plain, htm string) (text string, lost bool) {
	if htm == "" {
		return plain, false
	}
	// The app wrote this mail, so its text is the source.
	flat := func(raw string) string { return strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n")) }
	if markup, _ := Rich(plain); flat(Styled(markup)) == flat(htm) {
		return plain, false
	}
	doc, err := xhtml.Parse(strings.NewReader(htm))
	if err != nil { // uncovered: a text in memory always has a tree
		return plain, true
	}
	source := reader{}
	text = lay(source.read(doc, mood{}))
	return text, source.lost
}

type reader struct{ lost bool }

type mood struct{ bold, italic, pre bool }

const (
	line = "\x01" // a new line starts here
	para = "\x02" // a new paragraph starts here
)

// lay turns the marks into line breaks.
func lay(text string) string {
	data := []byte{}
	endsWith := func(ending string) bool {
		return len(data) == 0 || strings.HasSuffix(string(data[max(0, len(data)-2):]), ending)
	}
	for i := 0; i < len(text); i++ {
		switch char := text[i]; {
		case char == line[0]:
			if !endsWith("\n") {
				data = append(data, '\n')
			}
		case char == para[0]:
			for !endsWith("\n\n") {
				data = append(data, '\n')
			}
		case char == ' ' && endsWith("\n"):
		default:
			data = append(data, char)
		}
	}
	return strings.TrimSpace(blanks.ReplaceAllString(string(data), "\n\n"))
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

func (r *reader) read(node *xhtml.Node, state mood) string {
	if node.Type == xhtml.TextNode {
		return readText(node.Data, state.pre)
	}
	if node.Type != xhtml.ElementNode && node.Type != xhtml.DocumentNode {
		return ""
	}
	style := strings.ToLower(attrOf(node.Attr, "style"))
	if hidden.MatchString(style) {
		return ""
	}
	switch node.Data {
	case "script", "style", "title", "head":
		return ""
	case "br":
		return "\n"
	case "img":
		r.lost = true
		return ""
	case "table":
		r.lost = true
	}
	inside := state.in(node.Data, style)
	isHead := headSize(node.Data) > 0
	mark := state.markTo(inside, isHead)
	inside.bold = inside.bold || isHead // a heading is bold already
	content := r.children(node, inside)
	if mark != "" {
		content = around(content, mark)
	}
	return block(node, content)
}

// markTo is what stands around a text that changes the mood.
func (m mood) markTo(next mood, isHead bool) (mark string) {
	if next.bold && !m.bold && !isHead {
		mark = bold
	}
	if next.italic && !m.italic {
		mark += "*"
	}
	return mark
}

func readText(text string, pre bool) string {
	text = strings.ReplaceAll(text, "\u00a0", " ")
	if pre {
		text = strings.NewReplacer("\r", "", line, "", para, "").Replace(text)
	} else {
		text = spaces.ReplaceAllString(text, " ")
	}
	if _, used := inline(text); used {
		text = marks.Replace(text)
	}
	return text
}

// headSize is 1 to 6 for a heading, and 0 for all other tags.
func headSize(tag string) int {
	if len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6' {
		return int(tag[1] - '0')
	}
	return 0
}

// in is the mood inside of a tag.
func (m mood) in(tag, style string) mood {
	out := m
	switch tag {
	case "b", "strong":
		out.bold = true
	case "i", "em":
		out.italic = true
	case "pre":
		out.pre = true
	}
	if heavy.MatchString(style) {
		out.bold = true
	} else if light.MatchString(style) && !m.bold {
		out.bold = false
	}
	out.italic = out.italic || slant.MatchString(style)
	return out
}

func (r *reader) children(node *xhtml.Node, state mood) string {
	var builder strings.Builder
	item := 0
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text := r.read(child, state)
		if child.Data == "li" && child.Type == xhtml.ElementNode {
			item++
			sign := "- "
			if node.Data == "ol" {
				sign = fmt.Sprintf("%d. ", item)
			}
			text = line + sign + strings.TrimLeft(lay(text), " ") + line
		}
		builder.WriteString(text)
	}
	return builder.String()
}

// block puts the content of a tag on its own lines, if the tag asks for it.
func block(node *xhtml.Node, content string) string {
	if size := headSize(node.Data); size > 0 {
		if text := strings.TrimSpace(spaces.ReplaceAllString(content, " ")); text != "" {
			return para + strings.Repeat("#", min(maxHead, size)) + " " + text + para
		}
		return para
	}
	switch node.Data {
	case "a":
		return linkText(attrOf(node.Attr, "href"), content)
	case "blockquote":
		if text := lay(content); text != "" {
			return para + "> " + strings.ReplaceAll(text, "\n", "\n> ") + para
		}
		return para
	case "p", "ul", "ol", "table", "hr", "pre":
		return para + content + para
	case "div", "tr", "section", "article", "address", "dt", "dd":
		return line + content + line
	case "td", "th":
		return content + " "
	}
	return content
}

// linkText writes a link, or only its text if the address says the same.
func linkText(href, content string) string {
	label := strings.TrimSpace(spaces.ReplaceAllString(content, " "))
	href = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(strings.TrimSpace(href))
	full := "[" + label + "](" + href + ")"
	if label == "" || label == href || label+"/" == href || "mailto:"+label == href || link.FindString(full) != full {
		return content
	}
	return full
}

// around puts the mark next to the words, on each line.
func around(text, mark string) string {
	back := mark
	return cell.ReplaceAllStringFunc(text, func(whole string) string {
		content := strings.TrimSpace(whole)
		if content == "" {
			return whole
		}
		start := strings.Index(whole, content)
		return whole[:start] + mark + content + back + whole[start+len(content):]
	})
}

var cell = regexp.MustCompile(`[^\n\x01\x02]+`)
