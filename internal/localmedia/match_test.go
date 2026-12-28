package localmedia

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// Cloud uploads previously lost the local lyrics and cover even when the same song was imported.
func TestWithLocalMetadata(t *testing.T) {
	cloud := netease.Track{ID: 42, Name: "一满把", Duration: 152343,
		Artists: []netease.Artist{{Name: "LSGCsikoriot"}, {Name: "PSY.P"}},
		Album:   netease.Album{ID: 9, Name: "佛哦佛404", PicURL: "cloud.jpg"}}
	local := netease.Track{ID: -7, LocalPath: "/music/song.mp3", Name: cloud.Name, Duration: 152376,
		Artists:         []netease.Artist{{Name: "lsgcsikoriot/PSY.P"}},
		Album:           netease.Album{PicURL: "file:///cover.jpg"},
		LocalLyricsPath: "/music/song.lrc", LocalLyrics: "[00:01]歌词"}
	got := WithLocalMetadata(cloud, []netease.Track{local})
	if got.ID != cloud.ID || got.LocalPath != "" || got.Album.ID != cloud.Album.ID || got.Duration != cloud.Duration || got.Album.PicURL != local.Album.PicURL || got.LocalLyrics != local.LocalLyrics || got.LocalLyricsPath != local.LocalLyricsPath {
		t.Fatalf("display metadata or cloud identity changed incorrectly: %+v", got)
	}
	for _, test := range []struct {
		name   string
		change func(*netease.Track)
	}{
		{"other singer", func(t *netease.Track) { t.Artists = []netease.Artist{{Name: "another singer"}} }},
		{"other version", func(t *netease.Track) { t.Duration += 30000 }},
		{"other title", func(t *netease.Track) { t.Name += " (Live)" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := local
			test.change(&other)
			got := WithLocalMetadata(cloud, []netease.Track{other})
			if got.LocalLyrics != "" || got.Album.PicURL != cloud.Album.PicURL {
				t.Fatal("matched a different recording")
			}
		})
	}
	got = WithLocalMetadata(cloud, []netease.Track{local, local})
	if got.LocalLyrics != local.LocalLyrics || got.LocalLyricsPath != local.LocalLyricsPath || got.Album.PicURL != local.Album.PicURL {
		t.Fatal("duplicate copies of the same import lost their local metadata")
	}
}

// A cloud upload matching an MP3 and a FLAC of the same recording gets their shared cover and lyrics.
func TestWithLocalMetadataDuplicateFormats(t *testing.T) {
	cloud := netease.Track{ID: 42, Name: "无尽的雨", Duration: 151637,
		Artists: []netease.Artist{{Name: "LSGCsikoriot"}},
		Album:   netease.Album{Name: "佛哦佛404", PicURL: "cloud.jpg"}}
	lyrics := "[00:01]本地歌词"
	mp3 := netease.Track{ID: -7, LocalPath: "/music/song.mp3", Name: cloud.Name, Duration: 151680,
		Artists:         []netease.Artist{{Name: "LSGCsikoriot"}},
		Album:           netease.Album{Name: "佛哦佛404", PicURL: "file:///cover.jpg"},
		LocalLyricsPath: "/music/song.lrc", LocalLyrics: lyrics}
	flac := mp3
	flac.ID, flac.LocalPath, flac.LocalLyricsPath, flac.Duration = -8, "/music/song.flac", "", 151685
	got := WithLocalMetadata(cloud, []netease.Track{mp3, flac})
	if got.Album.PicURL != flac.Album.PicURL || got.LocalLyrics != lyrics || got.LocalLyricsPath != mp3.LocalLyricsPath {
		t.Fatalf("matching format copies did not supply metadata: %+v", got)
	}
}

// Conflicting copies of a title and artist leave the cloud song's own metadata alone.
func TestWithLocalMetadataConflictingCopies(t *testing.T) {
	cloud := netease.Track{ID: 42, Name: "无尽的雨", Duration: 151637,
		Artists: []netease.Artist{{Name: "LSGCsikoriot"}},
		Album:   netease.Album{Name: "佛哦佛404", PicURL: "cloud.jpg"}}
	a := netease.Track{ID: -7, LocalPath: "/music/a.mp3", Name: cloud.Name, Duration: 151680,
		Artists: []netease.Artist{{Name: "LSGCsikoriot"}},
		Album:   netease.Album{Name: "佛哦佛404", PicURL: "file:///a.jpg"}, LocalLyrics: "[00:01]甲"}
	b := a
	b.ID, b.LocalPath, b.Album.PicURL, b.LocalLyrics = -8, "/music/b.flac", "file:///b.jpg", "[00:01]乙"
	got := WithLocalMetadata(cloud, []netease.Track{a, b})
	if got.Album.PicURL != cloud.Album.PicURL || got.LocalLyrics != "" {
		t.Fatalf("conflicting local copies were applied: %+v", got)
	}
}

// Tracks encoded without a cover borrow the artwork of their album's other songs, never another album's or artist's.
func TestFillAlbumArtwork(t *testing.T) {
	tracks := []netease.Track{
		{Name: "族人歌", Artists: []netease.Artist{{Name: "LSGCsikoriot"}}, Album: netease.Album{Name: "佛哦佛404", PicURL: "file:///album.cover"}},
		{Name: "绞刑台freestyle", Artists: []netease.Artist{{Name: "LSGCsikoriot"}}, Album: netease.Album{Name: "佛哦佛404"}},
		{Name: "客从何处来", Artists: []netease.Artist{{Name: "LSGCsikoriot/王齐铭WatchMe"}}, Album: netease.Album{Name: "佛哦佛404"}},
		{Name: "另一张专辑的歌", Artists: []netease.Artist{{Name: "LSGCsikoriot"}}, Album: netease.Album{Name: "新专辑"}},
		{Name: "同名翻唱", Artists: []netease.Artist{{Name: "别的歌手"}}, Album: netease.Album{Name: "佛哦佛404"}},
		{Name: "无专辑", Artists: []netease.Artist{{Name: "LSGCsikoriot"}}},
		{Name: "自己的封面", Artists: []netease.Artist{{Name: "第三位歌手"}}, Album: netease.Album{Name: "佛哦佛404", PicURL: "file:///other.cover"}},
	}
	if !FillAlbumArtwork(tracks) {
		t.Fatal("missing album cover was not filled")
	}
	if tracks[1].Album.PicURL != "file:///album.cover" || tracks[2].Album.PicURL != "file:///album.cover" {
		t.Fatalf("same-album songs did not receive the cover: %+v", tracks)
	}
	for _, i := range []int{3, 4, 5} {
		if tracks[i].Album.PicURL != "" {
			t.Fatalf("gave %q a cover from a different album or artist: %q", tracks[i].Name, tracks[i].Album.PicURL)
		}
	}
	if tracks[6].Album.PicURL != "file:///other.cover" || FillAlbumArtwork(tracks) {
		t.Fatal("existing covers were changed or a second pass reported changes")
	}
	empty := []netease.Track{{Name: "唯一一首", Artists: []netease.Artist{{Name: "歌手"}}, Album: netease.Album{Name: "专辑"}}}
	if FillAlbumArtwork(empty) || empty[0].Album.PicURL != "" {
		t.Fatal("an album with no cover gained one")
	}
}
