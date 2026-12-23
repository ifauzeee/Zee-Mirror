package main

import (
	"strings"
	"testing"

	"zee-mirror/handlers/basic"
	"zee-mirror/internal/router"
)

func TestHelpListsEveryCommand(t *testing.T) {
	r := router.NewRouter(nil)
	setupRoutes(r)
	var entries []basic.HelpCommandEntry
	for _, cmd := range r.GetAllCommandsFlat() {
		entries = append(entries, basic.HelpCommandEntry{Name: cmd.Name, Category: cmd.Category})
	}
	text := basic.GenerateAllCommandsHelp("id", entries)
	for _, cmd := range entries {
		if !strings.Contains(text, "`/"+cmd.Name+"`") {
			t.Errorf("/%s has the unknown category %q", cmd.Name, cmd.Category)
		}
	}
}
