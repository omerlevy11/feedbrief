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
