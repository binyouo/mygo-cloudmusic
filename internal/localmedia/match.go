package localmedia

import (
	"slices"
	"strings"

	"netease-music-mygo/internal/netease"
)

// WithLocalMetadata supplies a cloud song's display metadata from matching
// local imports. Never replace its identity or audio source with a local file.
// Several copies of the same recording agree, such as an MP3 and a FLAC, while
// conflicting covers, albums or lyrics leave the cloud song untouched.
func WithLocalMetadata(track netease.Track, library []netease.Track) netease.Track {
	var match bool
	var album, cover, lyricText, lyricPath string
	for i := range library {
		local := &library[i]
		if local.LocalPath == "" || !strings.EqualFold(strings.TrimSpace(track.Name), strings.TrimSpace(local.Name)) {
			continue
		}
		artists := artistNames(track)
		if len(artists) == 0 || !slices.Equal(artists, artistNames(*local)) {
			continue
		}
		// Different edits of a song can share a title and artist.
		if track.Duration > 0 && local.Duration > 0 && (track.Duration-local.Duration > 2000 || local.Duration-track.Duration > 2000) {
			continue
		}
		if name := strings.TrimSpace(local.Album.Name); name != "" {
			if album != "" && !strings.EqualFold(album, name) {
				return track
			}
			album = name
		}
		if pic := local.Album.PicURL; pic != "" {
			if cover != "" && cover != pic {
				return track
			}
			cover = pic
		}
		if text := local.LocalLyrics; text != "" {
			if lyricText != "" && lyricText != text {
				return track
			}
			lyricText = text
		}
		if lyricPath == "" {
			lyricPath = local.LocalLyricsPath
		}
		match = true
	}
	if match {
		if cover != "" {
			track.Album.PicURL = cover
		}
		if lyricText != "" || lyricPath != "" {
			track.LocalLyrics, track.LocalLyricsPath = lyricText, lyricPath
		}
	}
	return track
}

func artistNames(track netease.Track) []string {
	var names []string
	for _, artist := range track.Artists {
		for _, name := range strings.FieldsFunc(artist.Name, func(r rune) bool { return r == '/' || r == ',' || r == '、' }) {
			if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// FillAlbumArtwork gives a track without a cover the artwork of another song
// from the same album by a shared artist. Encoding or replacing a local file
// should not lose the album cover the rest of that album still has.
func FillAlbumArtwork(tracks []netease.Track) bool {
	byAlbum := make(map[string][]int)
	for i := range tracks {
		if tracks[i].Album.PicURL == "" {
			continue
		}
		if album := strings.ToLower(strings.TrimSpace(tracks[i].Album.Name)); album != "" {
			byAlbum[album] = append(byAlbum[album], i)
		}
	}
	changed := false
	for i := range tracks {
		target := &tracks[i]
		if target.Album.PicURL != "" {
			continue
		}
		candidates := byAlbum[strings.ToLower(strings.TrimSpace(target.Album.Name))]
		artists := artistNames(*target)
		if len(candidates) == 0 || len(artists) == 0 {
			continue
		}
		for _, j := range candidates {
			candidate := &tracks[j]
			if !sharesArtist(artists, artistNames(*candidate)) {
				continue
			}
			target.Album.PicURL = candidate.Album.PicURL
			changed = true
			break
		}
	}
	return changed
}

func sharesArtist(a, b []string) bool {
	for _, name := range a {
		if slices.Contains(b, name) {
			return true
		}
	}
	return false
}
