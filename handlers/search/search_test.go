package search

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSearchProviders_AsksAllAtTheSameTime(t *testing.T) {
	old := providers
	t.Cleanup(func() { providers = old })
	meet := make(chan struct{})
	source := func(name, seeders string) func(string) []Result {
		return func(string) []Result {
			select { // passes only if the other source runs too
			case meet <- struct{}{}:
			case <-meet:
			case <-time.After(5 * time.Second):
				t.Error("sources run one after another")
			}
			return []Result{{Title: name, Seeders: seeders}}
		}
	}
	providers = []provider{{source("a", "3"), "a", "A"}, {source("b", "20"), "b", "B"}}
	results := searchProviders(allProviders, "q")
	if len(results) != 2 || results[0].Title != "b" {
		t.Errorf("results = %+v", results)
	}
}

func TestProviderKeyboard_FitsTelegram(t *testing.T) {
	for _, row := range providerKeyboard("id", uuid.New().String()[:12]).InlineKeyboard {
		for _, button := range row {
			if data := *button.CallbackData; len(data) > 64 || !strings.HasPrefix(data, "t_") {
				t.Errorf("button %q", data)
			}
		}
	}
}
