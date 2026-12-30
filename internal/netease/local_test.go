package netease

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileURL(t *testing.T) {
	for _, tc := range []struct{ path, url string }{
		{"/Users/a b/封面.cover", "file:///Users/a%20b/%E5%B0%81%E9%9D%A2.cover"},
		{"C:/Users/a b/x.cover", "file:///C:/Users/a%20b/x.cover"},
	} {
		if got := FileURL(tc.path); got != tc.url {
			t.Errorf("FileURL(%q) = %q, want %q", tc.path, got, tc.url)
		}
		if got, err := FilePath(tc.url); err != nil || filepath.ToSlash(got) != tc.path {
			t.Errorf("FilePath(%q) = %q, %v, want %q", tc.url, got, err, tc.path)
		}
	}
	// Kept in the libraries of versions up to 0.1.28.
	if got, err := FilePath("file://C:/Users/a%20b/x.cover"); err != nil || filepath.ToSlash(got) != "C:/Users/a b/x.cover" {
		t.Errorf("a drive for a host: %q, %v", got, err)
	}
	if _, err := FilePath("file://server/share/x.cover"); err == nil {
		t.Error("another machine's file was accepted")
	}
}

func TestFetchLocalArtwork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "封 面.cover")
	if err := os.WriteFile(path, []byte("cover"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := Fetch(FileURL(path)); err != nil || string(b) != "cover" {
		t.Errorf("Fetch = %q, %v", b, err)
	}
}
