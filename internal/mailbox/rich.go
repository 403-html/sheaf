package mailbox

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
	var builder strings.Builder
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	write := func(piece string) {
		markup, isRich := inline(piece)
		used = used || isRich
		builder.WriteString(markup)
	}
	for i := 0; i < len(lines); {
		next := i
		switch line := lines[i]; {
		case strings.TrimSpace(line) == "":
			i++
		case strings.HasPrefix(line, ">"):
			var quote []string
			for ; next < len(lines) && strings.HasPrefix(lines[next], ">"); next++ {
				quote = append(quote, strings.TrimPrefix(lines[next][1:], " "))
			}
			markup, _ := Rich(strings.Join(quote, "\n"))
			builder.WriteString("<blockquote>" + markup + "</blockquote>\n")
			i = next
		case heading.MatchString(line):
			match := heading.FindStringSubmatch(line)
			fmt.Fprintf(&builder, "<h%d>", len(match[1]))
			write(match[2])
			fmt.Fprintf(&builder, "</h%d>\n", len(match[1]))
			used = true
			i++
		case listEnd(lines, i) > i:
			tag, end := "ul", listEnd(lines, i)
			if match := number.FindStringSubmatch(line); match != nil {
				tag = "ol"
				builder.WriteString(`<ol start="` + match[1] + `">`)
			} else {
				builder.WriteString("<ul>")
			}
			for ; i < end; i++ {
				_, item, _ := strings.Cut(strings.TrimSpace(lines[i]), " ")
				builder.WriteString("<li>")
				write(item)
				builder.WriteString("</li>")
			}
			builder.WriteString("</" + tag + ">\n")
			used = true
		default:
			builder.WriteString("<p>")
			for ; next < len(lines); next++ {
				follow := lines[next]
				if strings.TrimSpace(follow) == "" || next > i && (strings.HasPrefix(follow, ">") || heading.MatchString(follow) || listEnd(lines, next) > next) {
					break
				}
				if next > i {
					builder.WriteString("<br>\n")
				}
				write(follow)
			}
			builder.WriteString("</p>\n")
			i = next
		}
	}
	return builder.String(), used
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
	wrap := func(tag, inner string) {
		markup, _ := inline(inner)
		builder.WriteString("<" + tag + ">" + markup + "</" + tag + ">")
		used = true
	}
	for i := 0; i < len(text); {
		rest, word := text[i:], i > 0 && letter(text[i-1])
		if len(rest) > 1 && rest[0] == '\\' && strings.IndexByte("*`[", rest[1]) >= 0 {
			builder.WriteByte(rest[1])
			used = true
			i += 2
			continue
		}
		if strings.HasPrefix(rest, "**") && !space(rest[2:]) {
			if end := closing(rest[2:], "**"); end > 0 {
				wrap("strong", rest[2:2+end])
				i += end + 2*len(bold)
				continue
			}
		} else if rest[0] == '*' && !word && !space(rest[1:]) {
			if end := closing(rest[1:], "*"); end > 0 {
				wrap("em", rest[1:1+end])
				i += end + 2
				continue
			}
		}
		if rest[0] == '`' {
			if end := strings.IndexByte(rest[1:], '`'); end > 0 {
				builder.WriteString("<code>" + html.EscapeString(rest[1:1+end]) + "</code>")
				used = true
				i += end + 2
				continue
			}
		}
		if rest[0] == '[' {
			if match := link.FindStringSubmatch(rest); match != nil {
				builder.WriteString(`<a href="` + html.EscapeString(match[2]) + `">`)
				markup, _ := inline(noLink.Replace(match[1]))
				builder.WriteString(markup + "</a>")
				used = true
				i += len(match[0])
				continue
			}
		}
		if address := webURL.FindString(rest); address != "" && !word {
			address = html.EscapeString(address)
			builder.WriteString(`<a href="` + address + `">` + noLink.Replace(address) + `</a>`)
			i += len(webURL.FindString(rest))
			continue
		}
		builder.WriteString(html.EscapeString(rest[:1]))
		i++
	}
	return strings.ReplaceAll(builder.String(), "\u200b", ""), used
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

// styled adds the few styles that mail programs need.
func styled(markup string) string {
	return strings.ReplaceAll(markup, "<blockquote>", `<blockquote style="margin:0 0 0 .8ex;border-left:2px solid #ccc;padding-left:1ex">`)
}

// Source gives the text for the editor. lost is true if the mail has pictures
// or tables, because the editor cannot keep them.
func (b *Body) Source() (text string, lost bool) {
	if b.HTML == "" {
		return b.Text, false
	}
	// The app wrote this mail, so its text is the source.
	flat := func(raw string) string { return strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n")) }
	if markup, _ := Rich(b.Text); flat(styled(markup)) == flat(b.HTML) {
		return b.Text, false
	}
	doc, err := xhtml.Parse(strings.NewReader(b.HTML))
	if err != nil {
		return b.Text, true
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
		text := strings.ReplaceAll(node.Data, "\u00a0", " ")
		if state.pre {
			text = strings.NewReplacer("\r", "", line, "", para, "").Replace(text)
		} else {
			text = spaces.ReplaceAllString(text, " ")
		}
		if _, used := inline(text); used {
			text = marks.Replace(text)
		}
		return text
	}
	if node.Type != xhtml.ElementNode && node.Type != xhtml.DocumentNode {
		return ""
	}
	attr := func(key string) string {
		for _, one := range node.Attr {
			if one.Key == key {
				return one.Val
			}
		}
		return ""
	}
	style, was := strings.ToLower(attr("style")), state
	if hidden.MatchString(style) {
		return ""
	}
	head := len(node.Data) == 2 && node.Data[0] == 'h' && node.Data[1] >= '1' && node.Data[1] <= '6'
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
	case "b", "strong":
		state.bold = true
	case "i", "em":
		state.italic = true
	case "pre":
		state.pre = true
	}
	if heavy.MatchString(style) {
		state.bold = true
	} else if light.MatchString(style) && !was.bold {
		state.bold = false
	}
	if slant.MatchString(style) {
		state.italic = true
	}
	mark := ""
	if state.bold && !was.bold && !head {
		mark = "**"
	}
	if state.italic && !was.italic {
		mark += "*"
	}
	if head {
		state.bold = true // a heading is bold already
	}
	var builder strings.Builder
	item := 0
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Data == "li" && child.Type == xhtml.ElementNode {
			item++
			sign := "- "
			if node.Data == "ol" {
				sign = fmt.Sprintf("%d. ", item)
			}
			builder.WriteString(line + sign + strings.TrimLeft(lay(r.read(child, state)), " ") + line)
			continue
		}
		builder.WriteString(r.read(child, state))
	}
	content := builder.String()
	if mark != "" {
		content = around(content, mark)
	}
	switch {
	case head:
		if text := strings.TrimSpace(spaces.ReplaceAllString(content, " ")); text != "" {
			return para + strings.Repeat("#", min(maxHead, int(node.Data[1]-'0'))) + " " + text + para
		}
		return para
	case node.Data == "a":
		href, label := strings.TrimSpace(attr("href")), strings.TrimSpace(spaces.ReplaceAllString(content, " "))
		href = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(href)
		full := "[" + label + "](" + href + ")"
		if label == "" || label == href || label+"/" == href || "mailto:"+label == href || link.FindString(full) != full {
			return content
		}
		return full
	case node.Data == "blockquote":
		text := lay(content)
		if text == "" {
			return para
		}
		return para + "> " + strings.ReplaceAll(text, "\n", "\n> ") + para
	}
	switch node.Data {
	case "p", "ul", "ol", "table", "hr", "pre":
		return para + content + para
	case "div", "tr", "section", "article", "address", "dt", "dd":
		return line + content + line
	case "td", "th":
		return content + " "
	}
	return content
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
