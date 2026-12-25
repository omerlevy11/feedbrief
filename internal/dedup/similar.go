package dedup

import (
	"math"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Reports from different outlets rarely share most of their headline words,
// so title overlap alone misses most matches. This pass compares whole
// reports instead: each report becomes a weighted word list built from its
// title and summary, and two reports match when the lists point the same
// way. A word's weight is its rarity in the current batch (inverse document
// frequency), so "China" and "truce" count for much more than "agree", and
// title words count twice. The threshold was picked on a day of real feeds
// to keep false matches rare, at the cost of missing some true ones.

// SimilarThreshold is the lowest cosine similarity of two reports' weighted
// words for them to be treated as the same story.
const SimilarThreshold = 0.35

// SimilarWindow is the furthest apart two dated reports may be published and
// still be matched by similarity.
const SimilarWindow = 48 * time.Hour

// similarStopwords are words too common in headlines to say what a story is
// about. They add to the title stopwords.
var similarStopwords = map[string]bool{
	"after": true, "over": true, "says": true, "say": true, "said": true,
	"new": true, "will": true, "could": true, "would": true, "can": true,
	"may": true, "more": true, "than": true, "into": true, "about": true,
	"up": true, "out": true, "not": true, "no": true, "but": true,
	"his": true, "her": true, "their": true, "they": true, "he": true,
	"she": true, "we": true, "you": true, "this": true, "these": true,
	"what": true, "who": true, "how": true, "why": true, "when": true,
	"where": true, "which": true, "amid": true, "one": true, "two": true,
}

// prepared is one report prepared for comparison.
type prepared struct {
	host      string
	published *time.Time
	words     map[string]float64 // unit length once weighted
}

// similarWords returns the words of text for similarity: lowercase, without
// possessive 's, plural s on longer words, or stopwords.
func similarWords(text string) []string {
	text = strings.ReplaceAll(strings.ToLower(text), "\u2019", "'")
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
	var out []string
	for _, w := range fields {
		w = strings.TrimSuffix(strings.Trim(w, "'"), "'s")
		w = strings.ReplaceAll(w, "'", "")
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		if len(w) < 2 || stopwords[w] || similarStopwords[w] {
			continue
		}
		out = append(out, w)
	}
	return out
}

// prepareReports weights every report's words by their rarity among all of
// them.
func prepareReports(groups [][]member) [][]prepared {
	type raw struct {
		title, summary []string
	}
	raws := make([][]raw, len(groups))
	df := make(map[string]int)
	n := 0
	for g, ms := range groups {
		for _, m := range ms {
			r := raw{similarWords(m.entry.Item.Title), similarWords(m.entry.Item.Summary)}
			raws[g] = append(raws[g], r)
			seen := make(map[string]bool)
			for _, w := range append(append([]string{}, r.title...), r.summary...) {
				if !seen[w] {
					seen[w] = true
					df[w]++
				}
			}
			n++
		}
	}

	out := make([][]prepared, len(groups))
	for g, ms := range groups {
		for i, m := range ms {
			words := make(map[string]float64)
			for _, w := range raws[g][i].title {
				words[w] += 2 * math.Log(float64(n)/float64(df[w]))
			}
			for _, w := range raws[g][i].summary {
				words[w] += math.Log(float64(n) / float64(df[w]))
			}
			var norm float64
			for _, v := range words {
				norm += v * v
			}
			if norm == 0 {
				continue
			}
			norm = math.Sqrt(norm)
			for w := range words {
				words[w] /= norm
			}
			out[g] = append(out[g], prepared{host: host(m.entry.Item.Link), published: m.entry.Item.Published, words: words})
		}
	}
	return out
}

// anyClose reports whether a report in a and one in b, from different
// outlets and published close together, are similar enough to be one story.
func anyClose(a, b []prepared) bool {
	for _, ra := range a {
		for _, rb := range b {
			if ra.host == rb.host || !closeInTime(ra.published, rb.published) {
				continue
			}
			if cosine(ra.words, rb.words) >= SimilarThreshold {
				return true
			}
		}
	}
	return false
}

func closeInTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return true
	}
	d := a.Sub(*b)
	return d <= SimilarWindow && d >= -SimilarWindow
}

func cosine(a, b map[string]float64) float64 {
	if len(b) < len(a) {
		a, b = b, a
	}
	var sum float64
	for w, v := range a {
		sum += v * b[w]
	}
	return sum
}

// host returns the link's host without a leading "www.", or "" if the link
// doesn't parse.
func host(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
