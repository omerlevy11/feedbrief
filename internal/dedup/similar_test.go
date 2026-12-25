package dedup

import (
	"testing"

	"github.com/omerlevy11/feedbrief/internal/feed"
)

func report(source, link, title, summary, published string) Entry {
	return Entry{Source: source, Trusted: true, Item: feed.Item{Title: title, Link: link, Summary: summary, Published: at(published)}}
}

// background is a day of unrelated reports, so word rarity is measured
// against a realistic mix rather than two lone reports.
var background = []Entry{
	report("BBC", "https://bbc.example/storm", "Storm brings snow and rain to holiday travellers", "Forecasters warn of delays on roads and at airports over the weekend.", "2026-12-24T08:00:00Z"),
	report("Guardian", "https://guardian.example/moon", "Supermoon lights up the night sky", "Skywatchers around the world photographed the last full moon of the year.", "2026-12-24T09:00:00Z"),
	report("NPR", "https://npr.example/bus", "Police shoot bus driver after highway chase", "The driver had rammed several cars before officers stopped the bus.", "2026-12-24T10:00:00Z"),
	report("BBC", "https://bbc.example/coach", "Norwich name new head coach for rest of season", "The club said the appointment runs until the summer.", "2026-12-24T11:00:00Z"),
	report("Guardian", "https://guardian.example/glasses", "Court bans sale of smart glasses over privacy", "Judges ruled the camera in the frames breached privacy law.", "2026-12-24T12:00:00Z"),
	report("NPR", "https://npr.example/quake", "Earthquake shakes coastal towns", "No deaths were reported after the tremor struck before dawn.", "2026-12-24T13:00:00Z"),
}

func group(extra ...Entry) []Story {
	return Group(append(append([]Entry{}, background...), extra...))
}

func storyWith(stories []Story, link string) *Story {
	for i, s := range stories {
		if s.URL == link {
			return &stories[i]
		}
		for _, r := range s.AlsoReportedBy {
			if r.URL == link {
				return &stories[i]
			}
		}
	}
	return nil
}

func TestGroupMatchesDifferentlyWordedReportsFromTwoOutlets(t *testing.T) {
	// Title word overlap is 6 of 12, below TitleThreshold, so only the
	// weighted comparison of titles and summaries can join them.
	stories := group(
		report("BBC", "https://bbc.example/truce", "US and China agree to extend trade truce by six months",
			"The deal pauses new tariffs while Washington and Beijing keep talking.", "2026-12-24T14:00:00Z"),
		report("NPR", "https://npr.example/truce", "U.S. and China agree to extend their trade truce for 6 months",
			"Beijing and Washington will hold off on higher tariffs as talks continue.", "2026-12-24T15:00:00Z"),
	)

	s := storyWith(stories, "https://bbc.example/truce")
	if s == nil || storyWith(stories, "https://npr.example/truce") != s {
		t.Fatalf("the two truce reports are separate stories: %+v", stories)
	}
	if s.ConfirmedBy != 2 {
		t.Errorf("ConfirmedBy = %d, want 2", s.ConfirmedBy)
	}
}

func TestGroupKeepsRelatedButDifferentEventsApart(t *testing.T) {
	stories := group(
		report("BBC", "https://bbc.example/pope", "Pope prays for peace at Christmas as truce holds",
			"In his Christmas message the pope called for an end to wars around the world.", "2026-12-24T14:00:00Z"),
		report("NPR", "https://npr.example/ceasefire", "Russia and Ukraine accuse each other of breaking Christmas ceasefire",
			"Both sides reported drone attacks hours after the pause began.", "2026-12-24T15:00:00Z"),
	)

	if storyWith(stories, "https://bbc.example/pope") == storyWith(stories, "https://npr.example/ceasefire") {
		t.Fatalf("different events were joined: %+v", stories)
	}
}

func TestGroupDoesNotJoinTwoReportsFromTheSameOutletBySimilarity(t *testing.T) {
	// One outlet's two pages are separate articles; joining them would also
	// add nothing to ConfirmedBy.
	stories := group(
		report("BBC Business", "https://bbc.example/truce", "US and China agree to extend trade truce by six months",
			"The deal pauses new tariffs while Washington and Beijing keep talking.", "2026-12-24T14:00:00Z"),
		report("BBC World", "https://bbc.example/truce-reaction", "Markets cheer as US and China extend their trade truce",
			"Shares rose after Washington and Beijing agreed to hold off on new tariffs.", "2026-12-24T15:00:00Z"),
	)

	if storyWith(stories, "https://bbc.example/truce") == storyWith(stories, "https://bbc.example/truce-reaction") {
		t.Fatalf("two pages from one outlet were joined: %+v", stories)
	}
}

func TestGroupDoesNotJoinSimilarReportsDaysApart(t *testing.T) {
	stories := group(
		report("BBC", "https://bbc.example/truce", "US and China agree to extend trade truce by six months",
			"The deal pauses new tariffs while Washington and Beijing keep talking.", "2026-12-24T14:00:00Z"),
		report("NPR", "https://npr.example/old-truce", "U.S. and China agree to extend their trade truce for 6 months",
			"Beijing and Washington will hold off on higher tariffs as talks continue.", "2026-12-19T15:00:00Z"),
	)

	if storyWith(stories, "https://bbc.example/truce") == storyWith(stories, "https://npr.example/old-truce") {
		t.Fatalf("reports five days apart were joined: %+v", stories)
	}
}
