package examples

import (
	"testing"

	"github.com/omerlevy11/feedbrief/internal/config"
)

// TestSampleConfigIsValid keeps the sample config in the README loadable.
func TestSampleConfigIsValid(t *testing.T) {
	cfg, err := config.Load("config.json")
	if err != nil {
		t.Fatalf("examples/config.json: %v", err)
	}
	if len(cfg.Feeds) < 5 {
		t.Errorf("sample config has %d feeds, want at least 5", len(cfg.Feeds))
	}
}

// TestSampleConfigBlocksAlJazeera keeps the sample config's block list in
// place: no Al Jazeera feed, and Al Jazeera links from other feeds dropped.
func TestSampleConfigBlocksAlJazeera(t *testing.T) {
	cfg, err := config.Load("config.json")
	if err != nil {
		t.Fatalf("examples/config.json: %v", err)
	}
	for _, u := range []string{"https://www.aljazeera.com/news/", "https://www.aljazeera.net/news/"} {
		if !cfg.Blocked(u) {
			t.Errorf("sample config should block %s", u)
		}
	}
}

// TestSampleConfigExcludesOpinion keeps opinion sections out of the sample
// config's digest.
func TestSampleConfigExcludesOpinion(t *testing.T) {
	cfg, err := config.Load("config.json")
	if err != nil {
		t.Fatalf("examples/config.json: %v", err)
	}
	if !cfg.Excluded("https://www.theguardian.com/commentisfree/2026/dec/18/a-column") {
		t.Error("sample config should exclude Guardian opinion pieces")
	}
}

// TestSampleConfigCoversTopics keeps the topics Omer reads in the sample
// config, which is also the one the Docker image deploys with.
func TestSampleConfigCoversTopics(t *testing.T) {
	cfg, err := config.Load("config.json")
	if err != nil {
		t.Fatalf("examples/config.json: %v", err)
	}
	have := map[string]bool{}
	for _, f := range cfg.Feeds {
		have[f.Category] = true
	}
	for _, topic := range []string{"world", "tech", "business", "science", "health", "sport", "entertainment", "cybersecurity", "travel", "israel"} {
		if !have[topic] {
			t.Errorf("sample config has no %q feed", topic)
		}
	}
}
