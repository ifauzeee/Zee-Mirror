package download

import "testing"

func TestIsYTDLPPlaylist(t *testing.T) {
	for url, want := range map[string]bool{
		"https://www.tiktok.com/@name/video/123":       false,
		"https://example.com/user/a.mp4":               false,
		"https://www.youtube.com/@channel":             true,
		"https://youtube.com/c/name/videos":            true,
		"https://www.youtube.com/playlist?list=PL1":    true,
		"https://www.youtube.com/watch?v=abc&list=PL1": false,
		"https://notyoutube.com/@name":                 false,
	} {
		if got := isYTDLPPlaylist(url); got != want {
			t.Errorf("isYTDLPPlaylist(%q) = %v, want %v", url, got, want)
		}
	}
}
