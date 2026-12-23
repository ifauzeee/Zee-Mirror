package file

import "testing"

func TestDrivePathStaysInFolder(t *testing.T) {
	for path, want := range map[string]bool{"../x": true, "a/../../x": true, `a\..\x`: true, "a..b/c": false, "...": false, "": false} {
		if got := hasParentRef(path); got != want {
			t.Errorf("hasParentRef(%q) = %v, want %v", path, got, want)
		}
	}
	base := "gdrive:/Bot"
	for path, want := range map[string]bool{base: true, base + "/a": true, "gdrive:/Bottle": false, "gdrive:/": false} {
		if got := insideFolder(path, base); got != want {
			t.Errorf("insideFolder(%q) = %v, want %v", path, got, want)
		}
	}
}
