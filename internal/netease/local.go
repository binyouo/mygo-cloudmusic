package netease

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// FileURL returns the file: URL of path. A Windows path begins with its
// drive, which a slash keeps from reading as the URL's host
// (file:///C:/…).
func FileURL(path string) string {
	path = filepath.ToSlash(path)
	if hasDrive(path) {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// FilePath returns the path of a file: URL as FileURL makes it, or as
// versions up to 0.1.28 did on Windows, the drive for a host (file://C:/…).
func FilePath(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	path := parsed.Path
	switch {
	case hasDrive(parsed.Host + "/"):
		path = parsed.Host + path
	case parsed.Host != "" && parsed.Host != "localhost":
		return "", fmt.Errorf("不支持的本地文件地址: %s", parsed.Host)
	case strings.HasPrefix(path, "/") && hasDrive(path[1:]):
		path = path[1:]
	}
	return filepath.FromSlash(path), nil
}

// hasDrive reports whether path, with slashes, begins with a drive (C:/).
func hasDrive(path string) bool {
	return len(path) >= 3 && path[1] == ':' && path[2] == '/' &&
		('a' <= path[0]|0x20 && path[0]|0x20 <= 'z')
}

func readLocalArtwork(raw string) ([]byte, error) {
	path, err := FilePath(raw)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
