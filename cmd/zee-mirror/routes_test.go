package main

import (
	"regexp"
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

func TestHelpDetailsAreValidMarkdown(t *testing.T) {
	r := router.NewRouter(nil)
	setupRoutes(r)
	escapedOrCode := regexp.MustCompile("(?s)\\\\.|```.*?```|`[^`]*`")
	for _, cmd := range r.GetAllCommandsFlat() {
		if cmd.DetailedFn == nil {
			continue
		}
		for _, lang := range []string{"id", "en"} {
			text := cmd.DetailedFn(lang)
			plain := escapedOrCode.ReplaceAllString(text, "")
			if i := strings.IndexAny(plain, "_[]()~`>#+-=|{}.!"); i >= 0 || strings.Count(plain, "*")%2 != 0 {
				t.Errorf("/%s (%s): Telegram rejects this near %q", cmd.Name, lang, plain[max(0, i-20):])
			}
			if strings.Contains(text, "\\`") || strings.Contains(text, `\*`) {
				t.Errorf("/%s (%s) shows formatting signs to the user: %q", cmd.Name, lang, text)
			}
		}
	}
}
