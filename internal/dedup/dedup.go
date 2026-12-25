// Package dedup groups reports of the same story from different feeds.
//
// The algorithm has two passes:
//
//  1. Items whose links normalize to the same URL (see package urlnorm) are
//     the same story.
//  2. Groups whose titles are similar are merged. Titles are lowercased,
//     split into words, and common stopwords are removed; two titles match
//     when the Jaccard similarity of their word sets (shared words divided by
//     all distinct words) is at least TitleThreshold. Titles with fewer than
//     MinTitleWords words left are matched by URL only, because "Live
//     updates" from two outlets is rarely the same story.
//  3. In the same step, reports from different outlets published within
//     SimilarWindow of each other are merged when their titles and summaries
//     are similar enough, with rare words weighing more (see similar.go).
//     This catches reports whose headlines are worded differently.
//
// Matching is transitive: if A matches B and B matches C, all three are one
// story. Within a story, the earliest dated report leads; undated reports
// come after dated ones, and ties go to input order. The others are listed in
// AlsoReportedBy.
//
// ConfirmedBy counts the independent outlets behind a story: the distinct
// link hosts (ignoring a leading "www.") among reports from trusted feeds.
// Two feeds from the same outlet link to the same site, so they count once,
// and reports from untrusted feeds, such as aggregators, do not count.
//
// Merge applies groups found by an outside matcher, such as a model that
// sees the same event under different headlines, and recounts ConfirmedBy
// over the merged reports.
package dedup

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/omerlevy11/feedbrief/internal/feed"
	"github.com/omerlevy11/feedbrief/internal/urlnorm"
)

// TitleThreshold is the minimum Jaccard similarity for two titles to be
// treated as the same story.
const TitleThreshold = 0.6

// MinTitleWords is the fewest non-stopword words a title needs before it can
// match another title.
const MinTitleWords = 3

// Entry is one item together with the feed it came from.
type Entry struct {
	Source   string
	Category string
	// Trusted is false for feeds whose reports should not confirm a story,
	// such as aggregators of user-submitted links.
	Trusted bool
	Item    feed.Item
}

// Story is one deduplicated story.
type Story struct {
	ID        string
	Title     string
	URL       string
	Source    string
	Category  string
	Published *time.Time
	Summary   string
	// Image is a picture from the lead report's feed, or from another
	// report when the lead has none; empty if no report has one.
	Image          string
	AlsoReportedBy []Ref
	// ConfirmedBy is the number of independent trusted outlets that reported
	// the story; see the package comment.
	ConfirmedBy int
	// trustedHosts lists those outlets' sites, sorted, so Merge can recount
	// them. ConfirmedBy is always its length.
	trustedHosts []string
}

// Ref is another report of the same story. Title and Summary are that
// report's own text, kept for summaries; the JSON output carries only
// Source and URL.
type Ref struct {
	Source  string
	Title   string
	Summary string
	URL     string
}

type member struct {
	entry Entry
	norm  string
	order int
}

// Group merges entries that report the same story. Stories are returned in
// the order their first report appears in entries. Entries whose link cannot
// be normalized are skipped.
func Group(entries []Entry) []Story {
	// Pass 1: group by normalized URL, in first-appearance order.
	var groups [][]member
	byURL := make(map[string]int)
	for i, e := range entries {
		norm, err := urlnorm.Normalize(e.Item.Link)
		if err != nil {
			continue
		}
		m := member{entry: e, norm: norm, order: i}
		if g, ok := byURL[norm]; ok {
			groups[g] = append(groups[g], m)
			continue
		}
		byURL[norm] = len(groups)
		groups = append(groups, []member{m})
	}

	// Pass 2: merge groups with similar titles. Every title in a group takes
	// part, so a story reached by URL can still match by any of its titles.
	tokens := make([][]map[string]bool, len(groups))
	for g, ms := range groups {
		for _, m := range ms {
			if t := titleTokens(m.entry.Item.Title); len(t) >= MinTitleWords {
				tokens[g] = append(tokens[g], t)
			}
		}
	}
	reports := prepareReports(groups)
	parent := make([]int, len(groups))
	for i := range parent {
		parent[i] = i
	}
	for a := range groups {
		for b := a + 1; b < len(groups); b++ {
			if find(parent, a) != find(parent, b) && (anySimilar(tokens[a], tokens[b]) || anyClose(reports[a], reports[b])) {
				union(parent, a, b)
			}
		}
	}

	// Collect merged groups in first-appearance order (roots are always the
	// lowest index, so iterating in order visits each story's first group
	// first).
	clusters := make(map[int][]member)
	var roots []int
	for g, ms := range groups {
		r := find(parent, g)
		if _, ok := clusters[r]; !ok {
			roots = append(roots, r)
		}
		clusters[r] = append(clusters[r], ms...)
	}

	stories := make([]Story, 0, len(roots))
	for _, r := range roots {
		stories = append(stories, buildStory(clusters[r]))
	}
	return stories
}

func buildStory(ms []member) Story {
	slices.SortStableFunc(ms, func(a, b member) int {
		pa, pb := a.entry.Item.Published, b.entry.Item.Published
		switch {
		case pa != nil && pb != nil:
			if c := pa.Compare(*pb); c != 0 {
				return c
			}
		case pa != nil:
			return -1
		case pb != nil:
			return 1
		}
		return cmp.Compare(a.order, b.order)
	})

	lead := ms[0]
	s := Story{
		ID:        urlnorm.ID(lead.norm),
		Title:     lead.entry.Item.Title,
		URL:       lead.entry.Item.Link,
		Source:    lead.entry.Source,
		Category:  lead.entry.Category,
		Published: lead.entry.Item.Published,
		Summary:   lead.entry.Item.Summary,
	}
	for _, m := range ms {
		if m.entry.Item.Image != "" {
			s.Image = m.entry.Item.Image
			break
		}
	}

	s.trustedHosts = outlets(ms)
	s.ConfirmedBy = len(s.trustedHosts)

	type key struct{ source, norm string }
	seen := map[key]bool{{lead.entry.Source, lead.norm}: true}
	for _, m := range ms[1:] {
		k := key{m.entry.Source, m.norm}
		if seen[k] {
			continue // the same feed listing the same link twice
		}
		seen[k] = true
		s.AlsoReportedBy = append(s.AlsoReportedBy, Ref{
			Source:  m.entry.Source,
			Title:   m.entry.Item.Title,
			Summary: m.entry.Item.Summary,
			URL:     m.entry.Item.Link,
		})
	}
	return s
}

func outlets(ms []member) []string {
	outlets := make(map[string]bool)
	for _, m := range ms {
		if !m.entry.Trusted {
			continue
		}
		if h := host(m.entry.Item.Link); h != "" {
			outlets[h] = true
		}
	}
	return sortedKeys(outlets)
}

// sortedKeys returns the keys of set in order, or nil if it is empty.
func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func anySimilar(a, b []map[string]bool) bool {
	for _, ta := range a {
		for _, tb := range b {
			if jaccard(ta, tb) >= TitleThreshold {
				return true
			}
		}
	}
	return false
}

func find(parent []int, i int) int {
	for parent[i] != i {
		parent[i] = parent[parent[i]]
		i = parent[i]
	}
	return i
}

// union links the two sets, keeping the lower index as the root so that
// roots mark each story's first appearance.
func union(parent []int, a, b int) {
	ra, rb := find(parent, a), find(parent, b)
	if ra > rb {
		ra, rb = rb, ra
	}
	parent[rb] = ra
}

var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "for": true, "from": true, "has": true, "have": true,
	"in": true, "is": true, "it": true, "its": true, "of": true, "on": true,
	"or": true, "that": true, "the": true, "to": true, "was": true, "were": true,
	"with": true,
}

// titleTokens returns the set of lowercase words in title, without stopwords.
func titleTokens(title string) map[string]bool {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	set := make(map[string]bool, len(words))
	for _, w := range words {
		if !stopwords[w] {
			set[w] = true
		}
	}
	return set
}

// jaccard returns |a ∩ b| / |a ∪ b|, or 0 when both are empty.
func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	shared := 0
	for w := range a {
		if b[w] {
			shared++
		}
	}
	return float64(shared) / float64(len(a)+len(b)-shared)
}
