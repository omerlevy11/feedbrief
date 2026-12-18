package sanitize

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain text unchanged", "Hello world", "Hello world"},
		{"strips tags", "<p>Hello <b>world</b></p>", "Hello world"},
		{"inline tags do not add spaces", "The vote was <b>close</b>. <a href=\"x\">Read</a><em>more</em>", "The vote was close. Readmore"},
		{"tags separate words", "one<br>two</p><p>three", "one two three"},
		{"drops script content", "a<script>alert('x')</script>b", "a b"},
		{"drops style content", "a<style type=\"text/css\">p{}</style>b", "a b"},
		{"drops uppercase script content", "a<SCRIPT>evil()</SCRIPT>b", "a b"},
		{"drops comments", "a<!-- hidden -->b", "a b"},
		{"unterminated tag dropped", "safe <img src=x onerror=", "safe"},
		{"keeps lone less-than", "5 < 6 and 7 > 3", "5 < 6 and 7 > 3"},
		{"keeps less-than without closing", "if a <= b", "if a <= b"},
		{"decodes entities", "Tom &amp; Jerry &quot;live&quot; &#8212; &lt;now&gt;", "Tom & Jerry \"live\" \u2014 <now>"},
		{"decoded markup stays as text", "&lt;b&gt;bold&lt;/b&gt;", "<b>bold</b>"},
		{"collapses whitespace", "  a \n\n\t b  ", "a b"},
		{"nbsp becomes space", "a&nbsp;&nbsp;b", "a b"},
		{"strips CSI color sequence", "\x1b[31mred\x1b[0m text", "red text"},
		{"strips CSI with params", "x\x1b[2J\x1b[1;1Hy", "xy"},
		{"strips OSC title set with BEL", "\x1b]0;pwned\x07title", "title"},
		{"strips OSC hyperlink with ST", "\x1b]8;;http://evil\x1b\\click\x1b]8;;\x1b\\", "click"},
		{"strips entity-encoded escape", "&#27;[31mred", "red"},
		{"strips lone ESC", "a\x1bb", "a"},
		{"strips C0 controls", "a\x00b\x07c\x08d", "abcd"},
		{"strips C1 CSI", "a\u009b31mb", "ab"},
		{"strips DEL", "a\x7fb", "ab"},
		{"strips bidi overrides", "abc\u202edcba\u202c", "abcdcba"},
		{"strips isolates", "a\u2066b\u2069", "ab"},
		{"replaces invalid UTF-8", "a\xffb", "ab"},
		{"keeps non-Latin text", "<p>\u05e9\u05dc\u05d5\u05dd \u4e16\u754c</p>", "\u05e9\u05dc\u05d5\u05dd \u4e16\u754c"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Text(tt.in); got != tt.want {
				t.Errorf("Text(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestTextOutputHasNoControlCharacters(t *testing.T) {
	var b strings.Builder
	for r := rune(0); r < 0x100; r++ {
		b.WriteRune(r)
	}
	b.WriteString("\u202a\u202b\u202d\u202e\u2067\u2068")

	got := Text(b.String())

	for _, r := range got {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			t.Fatalf("output contains control rune %U: %q", r, got)
		}
		if isBidiControl(r) {
			t.Fatalf("output contains bidi control %U: %q", r, got)
		}
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"short unchanged", "hello world", 20, "hello world"},
		{"exact length unchanged", "hello", 5, "hello"},
		{"cuts at word boundary", "the quick brown fox", 12, "the quick\u2026"},
		{"cuts mid-word when no space", "abcdefghij", 5, "abcd\u2026"},
		{"counts runes not bytes", "\u05e9\u05dc\u05d5\u05dd \u05e2\u05d5\u05dc\u05dd", 6, "\u05e9\u05dc\u05d5\u05dd\u2026"},
		{"zero max", "hello", 0, ""},
		{"max one", "hello", 1, "\u2026"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Truncate(tt.in, tt.max)
			if got != tt.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
			if n := utf8.RuneCountInString(got); n > tt.max {
				t.Errorf("result has %d runes, max %d", n, tt.max)
			}
		})
	}
}

func FuzzText(f *testing.F) {
	for _, seed := range []string{
		"<p>a &amp; b</p>",
		"\x1b[31mred\x1b]0;t\x07",
		"<script>x</script>",
		"5 < 6",
		"\u202eabc",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		got := Text(in)
		if !utf8.ValidString(got) {
			t.Fatalf("invalid UTF-8 output for %q", in)
		}
		for _, r := range got {
			if r < 0x20 || (r >= 0x7f && r <= 0x9f) || isBidiControl(r) {
				t.Fatalf("Text(%q) contains %U", in, r)
			}
		}
	})
}
