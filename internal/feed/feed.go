// Package feed parses RSS 2.0 and Atom 1.0 documents into items.
//
// Every text field is passed through sanitize.Text, so callers get plain,
// terminal-safe text. Links are resolved against the feed URL, and items
// without an http or https link are dropped, because a link is needed to
// identify and deduplicate a story.
package feed

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/omerlevy11/feedbrief/internal/sanitize"
)

// SummaryMaxRunes is the longest summary Parse returns, in characters. It
// fits a full feed snippet (Guardian's run to about 800) but stops a feed
// that puts a whole article in its description.
const SummaryMaxRunes = 1200

const untitled = "(untitled)"

// Item is one story from a feed.
type Item struct {
	Title   string
	Link    string
	Summary string
	// Published is nil when the feed gives no date or one that cannot be
	// parsed. Otherwise it is in UTC.
	Published *time.Time
	// Image is the feed's picture for the item (Media RSS thumbnail or
	// content), or empty. Only https URLs are kept.
	Image string
}

// document holds the parts of either format that feedbrief uses. The root
// element's name tells which format it is.
type document struct {
	XMLName xml.Name
	Items   []rssItem   `xml:"channel>item"`
	Entries []atomEntry `xml:"entry"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	GUID        rssGUID `xml:"guid"`
	Description string  `xml:"description"`
	Content     string  `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	PubDate     string  `xml:"pubDate"`
	DCDate      string  `xml:"http://purl.org/dc/elements/1.1/ date"`
	Thumbnails  []media `xml:"http://search.yahoo.com/mrss/ thumbnail"`
	Media       []media `xml:"http://search.yahoo.com/mrss/ content"`
}

// media is a Media RSS (mrss) thumbnail or content element.
type media struct {
	URL    string `xml:"url,attr"`
	Width  int    `xml:"width,attr"`
	Medium string `xml:"medium,attr"`
	Type   string `xml:"type,attr"`
}

// pickImage returns the widest https image among the item's media, or "".
func pickImage(base *url.URL, groups ...[]media) string {
	best, bestWidth := "", -1
	for _, g := range groups {
		for _, m := range g {
			if (m.Medium != "" && m.Medium != "image") || (m.Type != "" && !strings.HasPrefix(m.Type, "image/")) {
				continue
			}
			u, ok := resolveLink(base, m.URL)
			if !ok || !strings.HasPrefix(u, "https://") {
				continue
			}
			if m.Width > bestWidth {
				best, bestWidth = u, m.Width
			}
		}
	}
	return best
}

type rssGUID struct {
	Value       string `xml:",chardata"`
	IsPermaLink string `xml:"isPermaLink,attr"`
}

type atomEntry struct {
	Title     string     `xml:"title"`
	Links     []atomLink `xml:"link"`
	Summary   string     `xml:"summary"`
	Content   string     `xml:"content"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

// Parse reads an RSS 2.0 or Atom 1.0 document from r. feedURL is the URL the
// document was fetched from; relative item links are resolved against it.
func Parse(r io.Reader, feedURL string) ([]Item, error) {
	base, err := url.Parse(feedURL)
	if err != nil {
		return nil, fmt.Errorf("parse feed url: %w", err)
	}

	dec := xml.NewDecoder(r)
	// Real feeds often use HTML entities such as &nbsp; that strict XML
	// rejects. Accept them rather than lose the whole feed.
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = charsetReader

	var doc document
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}
	// Decode stops after the root element; make sure it was closed so that a
	// truncated document is reported instead of half-read.
	if err := ensureComplete(dec); err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}

	var items []Item
	switch doc.XMLName.Local {
	case "rss":
		for _, it := range doc.Items {
			link := it.Link
			if strings.TrimSpace(link) == "" && !strings.EqualFold(strings.TrimSpace(it.GUID.IsPermaLink), "false") {
				link = it.GUID.Value
			}
			items = appendItem(items, base, it.Title, link, firstNonEmpty(it.Description, it.Content), firstNonEmpty(it.PubDate, it.DCDate), pickImage(base, it.Thumbnails, it.Media))
		}
	case "feed":
		for _, e := range doc.Entries {
			items = appendItem(items, base, e.Title, atomAlternate(e.Links), firstNonEmpty(e.Summary, e.Content), firstNonEmpty(e.Published, e.Updated), "")
		}
	default:
		return nil, fmt.Errorf("unsupported feed format: root element <%s>", doc.XMLName.Local)
	}
	return items, nil
}

func appendItem(items []Item, base *url.URL, title, link, summary, date, image string) []Item {
	resolved, ok := resolveLink(base, link)
	if !ok {
		return items
	}
	t := sanitize.Text(title)
	if t == "" {
		t = untitled
	}
	return append(items, Item{
		Title:     t,
		Link:      resolved,
		Summary:   sanitize.Truncate(sanitize.Text(summary), SummaryMaxRunes),
		Published: parseDate(date),
		Image:     image,
	})
}

// resolveLink resolves raw against base and accepts only http and https
// results, so a feed cannot smuggle in javascript: or file: links.
func resolveLink(base *url.URL, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	u = base.ResolveReference(u)
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return u.String(), true
}

// atomAlternate returns the entry's alternate link: the first link with
// rel="alternate" or no rel at all.
func atomAlternate(links []atomLink) string {
	for _, l := range links {
		if l.Rel == "" || l.Rel == "alternate" {
			return l.Href
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ensureComplete reads the rest of the document and reports a syntax error if
// it ends early. Trailing comments and whitespace are allowed.
func ensureComplete(dec *xml.Decoder) error {
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// charsetReader converts the encodings the standard library cannot read on
// its own. UTF-8 needs no conversion and never reaches this function.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
		b, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		var out bytes.Buffer
		out.Grow(len(b))
		for _, c := range b {
			out.WriteRune(rune(c)) // ISO-8859-1 bytes map 1:1 to U+0000..U+00FF.
		}
		return &out, nil
	default:
		return nil, fmt.Errorf("unsupported charset %q", charset)
	}
}
