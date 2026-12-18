// Package sanitize turns untrusted feed text into plain, terminal-safe text.
//
// Feed content comes from servers we do not control. Before it is printed or
// written as JSON, every text field goes through Text, which removes HTML
// markup, decodes entities, and strips terminal escape sequences, control
// characters and bidirectional overrides that could rewrite or disguise what
// the user sees.
package sanitize

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

const ellipsis = "\u2026"

// Text returns s as a single line of plain text, safe to print to a terminal.
func Text(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = stripTags(s)
	s = html.UnescapeString(s)
	s = stripEscapes(s)
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

// Truncate shortens s to at most max runes, ending with an ellipsis when it
// cuts. It prefers to cut at the last space so words stay whole.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)[:max-1]
	cut := string(runes)
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ") + ellipsis
}

// stripTags removes HTML tags and comments, and drops the contents of script
// and style elements. A '<' that does not start markup is kept. Each removed
// tag, other than inline elements such as <b>, becomes a space so that words
// on either side of a tag such as <br> or </p> stay separate. An unterminated
// tag is dropped along with everything after it.
func stripTags(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for {
		i := nextTagStart(s)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		s = s[i:]

		if strings.HasPrefix(s, "<!--") {
			b.WriteByte(' ')
			end := strings.Index(s, "-->")
			if end < 0 {
				return b.String()
			}
			s = s[end+len("-->"):]
			continue
		}

		end := strings.IndexByte(s, '>')
		if end < 0 {
			return b.String()
		}
		name, closing := tagName(s[:end+1])
		s = s[end+1:]
		if !inlineElements[name] {
			b.WriteByte(' ')
		}

		if !closing && (name == "script" || name == "style") {
			closing := "</" + name
			j := strings.Index(strings.ToLower(s), closing)
			if j < 0 {
				return b.String()
			}
			s = s[j:]
			if k := strings.IndexByte(s, '>'); k >= 0 {
				s = s[k+1:]
			} else {
				return b.String()
			}
		}
	}
}

// nextTagStart returns the index of the next '<' that starts markup: one
// followed by a letter, '/', '!' or '?'. A '<' followed by anything else, as
// in "5 < 6", is ordinary text. It returns -1 if there is none.
func nextTagStart(s string) int {
	for i := 0; i < len(s)-1; i++ {
		if s[i] != '<' {
			continue
		}
		c := s[i+1]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '/' || c == '!' || c == '?' {
			return i
		}
	}
	return -1
}

// tagName returns the lowercase element name of a tag such as
// <script type="x"> or </b>, and whether it is a closing tag. It returns ""
// for other markup such as <!DOCTYPE> or <?xml?>.
func tagName(tag string) (name string, closing bool) {
	name = strings.TrimPrefix(tag, "<")
	if rest, ok := strings.CutPrefix(name, "/"); ok {
		name, closing = rest, true
	}
	end := strings.IndexFunc(name, func(r rune) bool {
		isASCIIAlnum := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		return !isASCIIAlnum
	})
	if end >= 0 {
		name = name[:end]
	}
	return strings.ToLower(name), closing
}

// inlineElements are HTML elements that sit inside a run of text, so removing
// them must not add a space: "<b>close</b>." stays "close.".
var inlineElements = map[string]bool{
	"a": true, "abbr": true, "b": true, "cite": true, "code": true, "em": true,
	"font": true, "i": true, "mark": true, "q": true, "s": true, "small": true,
	"span": true, "strong": true, "sub": true, "sup": true, "time": true, "u": true,
}

// stripEscapes removes ANSI escape sequences (CSI, OSC and two-byte forms),
// C0 and C1 control characters, DEL, and bidirectional control characters.
// Tabs and newlines become spaces.
func stripEscapes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == 0x1b:
			i += escapeLen(s[i:])
			continue
		case r == 0x9b: // C1 CSI, the one-character form of ESC [.
			i += size + csiLen(s[i+size:])
			continue
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteByte(' ')
		case unicode.IsControl(r) || isBidiControl(r):
			// dropped
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// escapeLen returns the byte length of the escape sequence at the start of s,
// which begins with ESC.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		return 2 + csiLen(s[2:])
	case ']', 'P', '_', '^': // OSC, DCS, APC, PM: terminated by BEL or ESC \.
		for i := 2; i < len(s); i++ {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
		return len(s)
	default: // Two-byte sequence such as ESC c.
		return 2
	}
}

// csiLen returns the byte length of a CSI sequence body: parameter and
// intermediate bytes, then one final byte in the range 0x40 to 0x7e.
func csiLen(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x40 && s[i] <= 0x7e {
			return i + 1
		}
	}
	return len(s)
}

// isBidiControl reports whether r is a Unicode bidirectional formatting
// character, which can make displayed text differ from its logical order.
func isBidiControl(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f || r == 0x061c
}
