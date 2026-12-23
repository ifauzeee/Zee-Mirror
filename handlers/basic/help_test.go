package basic

import (
	"zee-mirror/pkg/i18n"

	"strings"
	"testing"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func buttonData(kb tgbotapi.InlineKeyboardMarkup) string {
	var data []string
	for _, row := range kb.InlineKeyboard {
		for _, button := range row {
			data = append(data, *button.CallbackData)
		}
	}
	return strings.Join(data, " ")
}

func TestHelpPage(t *testing.T) {
	SetRegisteredCommands([]HelpCommandEntry{
		{Name: "ping", Category: "monitor", Description: i18n.Text{Indonesian: "Check it", English: "Check it"}, Detail: func(string) string { return "details" }},
		{Name: "users", Category: "admin", Description: i18n.Text{Indonesian: "List all (users)", English: "List all (users)"}},
	})
	t.Cleanup(func() { SetRegisteredCommands(nil) })

	for action, want := range map[string]struct{ text, buttons string }{
		"monitor":   {"PEMANTAUAN", "help:cmd_ping help:main"},
		"cmd_ping":  {"details", "help:monitor"},
		"cmd_users": {`List all \(users\)`, "help:admin"},
		"all":       {"/ping", "help:main"},
	} {
		text, kb := helpPage("id", action)
		if !strings.Contains(text, want.text) || buttonData(kb) != want.buttons {
			t.Errorf("%s: got %q with buttons %q", action, text, buttonData(kb))
		}
	}
	for _, action := range []string{"", "main", "cmd_gone", "cat_download"} {
		if _, kb := helpPage("id", action); !strings.HasPrefix(buttonData(kb), "help:download help:monitor") {
			t.Errorf("%q does not open the main menu", action)
		}
	}
}
