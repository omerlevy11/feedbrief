// Package digest filters, orders and renders deduplicated stories.
package digest

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/sanitize"
)

// Filter returns the stories published at or after now minus window. Stories
// without a date are kept, because the feed gave no way to tell their age.
// Stories dated in the future are kept too, since that is usually clock skew.
func Filter(stories []dedup.Story, now time.Time, window time.Duration) []dedup.Story {
	cutoff := now.Add(-window)
	var out []dedup.Story
	for _, s := range stories {
		if s.Published == nil || !s.Published.Before(cutoff) {
			out = append(out, s)
		}
	}
	return out
}

// Sort ranks stories confirmed by more independent outlets first. Within the
// same count, newer stories come first and undated stories last. Stories that
// tie keep their existing order.
func Sort(stories []dedup.Story) {
	slices.SortStableFunc(stories, func(a, b dedup.Story) int {
		if a.ConfirmedBy != b.ConfirmedBy {
			return b.ConfirmedBy - a.ConfirmedBy
		}
		switch {
		case a.Published != nil && b.Published != nil:
			return b.Published.Compare(*a.Published)
		case a.Published != nil:
			return -1
		case b.Published != nil:
			return 1
		default:
			return 0
		}
	})
}

// TextSummaryMaxRunes is the longest summary WriteText shows, in
// characters, so the terminal digest stays a quick read. JSON output keeps
// the full snippet.
const TextSummaryMaxRunes = 280

// WriteText writes a human-readable digest. Times are shown in loc.
func WriteText(w io.Writer, stories []dedup.Story, loc *time.Location) error {
	if len(stories) == 0 {
		_, err := fmt.Fprintln(w, "No stories.")
		return err
	}
	var b strings.Builder
	for i, s := range stories {
		if i > 0 {
			b.WriteByte('\n')
		}
		meta := []string{s.Source}
		if s.Category != "" {
			meta = append(meta, s.Category)
		}
		if s.Published != nil {
			meta = append(meta, s.Published.In(loc).Format("2006-01-02 15:04 MST"))
		} else {
			meta = append(meta, "date unknown")
		}

		fmt.Fprintf(&b, "%s\n  %s\n", s.Title, strings.Join(meta, " \u00b7 "))
		if s.Summary != "" {
			fmt.Fprintf(&b, "  %s\n", sanitize.Truncate(s.Summary, TextSummaryMaxRunes))
		}
		fmt.Fprintf(&b, "  %s\n", s.URL)
		if len(s.AlsoReportedBy) > 0 {
			sources := make([]string, len(s.AlsoReportedBy))
			for j, r := range s.AlsoReportedBy {
				sources[j] = r.Source
			}
			fmt.Fprintf(&b, "  Also reported by: %s\n", strings.Join(sources, ", "))
		}
		switch {
		case s.ConfirmedBy >= 2:
			fmt.Fprintf(&b, "  Confirmed by %d independent sources\n", s.ConfirmedBy)
		case s.ConfirmedBy == 1:
			b.WriteString("  Unconfirmed: single source\n")
		default:
			b.WriteString("  Unconfirmed: no trusted source\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// JSONStory is the JSON output contract, shared by the CLI's JSON Lines and
// the server's API. Changing it breaks consumers: see TestJSONContract.
type JSONStory struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	URL            string    `json:"url"`
	Source         string    `json:"source"`
	Category       *string   `json:"category"`
	PublishedAt    *string   `json:"published_at"`
	Summary        string    `json:"summary"`
	ImageURL       *string   `json:"image_url"`
	AlsoReportedBy []JSONRef `json:"also_reported_by"`
	ConfirmedBy    int       `json:"confirmed_by"`
}

// JSONRef is another report of the same story in JSONStory.
type JSONRef struct {
	Source string `json:"source"`
	URL    string `json:"url"`
}

// WriteJSON writes one JSON object per story per line, following the output
// contract in the README. category and published_at are null when unknown,
// and also_reported_by is always an array.
func WriteJSON(w io.Writer, stories []dedup.Story) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false) // the output is not embedded in HTML
	for _, s := range stories {
		if err := enc.Encode(ToJSON(s)); err != nil {
			return fmt.Errorf("write json: %w", err)
		}
	}
	return nil
}

// ToJSON converts a story to the JSON output contract: category and
// published_at are null when unknown, and also_reported_by is never null.
func ToJSON(s dedup.Story) JSONStory {
	out := JSONStory{
		ID:             s.ID,
		Title:          s.Title,
		URL:            s.URL,
		Source:         s.Source,
		Summary:        s.Summary,
		AlsoReportedBy: make([]JSONRef, len(s.AlsoReportedBy)),
		ConfirmedBy:    s.ConfirmedBy,
	}
	if s.Category != "" {
		out.Category = &s.Category
	}
	if s.Image != "" {
		out.ImageURL = &s.Image
	}
	if s.Published != nil {
		ts := s.Published.UTC().Format(time.RFC3339)
		out.PublishedAt = &ts
	}
	for i, r := range s.AlsoReportedBy {
		out.AlsoReportedBy[i] = JSONRef{Source: r.Source, URL: r.URL}
	}
	return out
}
