package i18n

import (
	"strings"
	"testing"
)

func TestEveryLanguageHasEveryMessage(t *testing.T) {
	for lang, messages := range translations {
		for key, want := range translations["id"] {
			got, ok := messages[key]
			if !ok {
				t.Errorf("%s: %q is missing", lang, key)
			}
			for _, verb := range []string{"%s", "%d"} {
				if strings.Count(got, verb) != strings.Count(want, verb) {
					t.Errorf("%s: %q needs as many %s as the Indonesian text", lang, key, verb)
				}
			}
		}
		if len(messages) != len(translations["id"]) {
			t.Errorf("%s has %d messages, want %d", lang, len(messages), len(translations["id"]))
		}
	}
}
