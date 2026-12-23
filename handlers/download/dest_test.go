package download

import (
	"slices"
	"testing"
)

func TestDestsFrom(t *testing.T) {
	for args, want := range map[string][]string{
		"https://x/a.zip":                       nil,
		"https://x/a.zip gdrive:/Film":          {"gdrive:/Film"},
		"https://x/a.zip gdrive:/Film|my-s3:/B": {"gdrive:/Film", "my-s3:/B"},
	} {
		got, ok := destsFrom(args)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("destsFrom(%q) = %q, %v; want %q", args, got, ok, want)
		}
	}
	for _, dest := range []string{"Film", ":local:/etc", "gdrive,root_folder_id=x:/a", "/app/config", "gdrive:/a|b", "gdrive:/a|"} {
		if got, ok := destsFrom("https://x/a.zip " + dest); ok {
			t.Errorf("destsFrom accepted %q as %q", dest, got)
		}
	}
}
