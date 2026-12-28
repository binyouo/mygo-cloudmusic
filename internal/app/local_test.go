package app

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Reimporting a file refreshes its metadata without duplicating it or replacing another track.
func TestMergeLocalTracks(t *testing.T) {
	existing := []netease.Track{{ID: -1, Name: "旧标题"}, {ID: -2, Name: "另一首"}}
	merged := mergeLocalTracks(existing, []netease.Track{{ID: -1, Name: "新标题", LocalLyrics: "[00:01]歌词"}, {ID: -3, Name: "新歌"}, {ID: -3, Name: "新歌更新"}})
	if len(merged) != 3 || merged[0].Name != "新标题" || merged[0].LocalLyrics == "" || merged[1].ID != -2 || merged[2].Name != "新歌更新" {
		t.Fatalf("unexpected catalog: %+v", merged)
	}
	if existing[0].Name != "旧标题" {
		t.Fatal("merge changed the old snapshot")
	}
}

// The local catalog preserves artwork, file paths and lyrics across a restart.
func TestSaveLocalLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library", "local-library.json")
	track := netease.Track{ID: -7, LocalPath: "/音乐/歌曲.mp3", LocalLyrics: "[00:01]歌词", LocalLyricsPath: "/歌词/歌曲.lrc", Album: netease.Album{PicURL: "file:///音乐/封面.cover"}}
	if err := saveLocalLibrary(path, []netease.Track{track}, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var restored []netease.Track
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if len(restored) != 1 || restored[0].LocalPath != track.LocalPath || restored[0].LocalLyrics != track.LocalLyrics || restored[0].LocalLyricsPath != track.LocalLyricsPath || restored[0].Album.PicURL != track.Album.PicURL {
		t.Fatalf("local metadata was lost: %+v", restored)
	}
}

// Dropping an LRC alone updates its matching song instead of silently skipping the file.
func TestImportStandaloneLRC(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "歌曲.LrC")
	text := "[00:03.500]单独导入的歌词"
	if err := os.WriteFile(source, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	track := netease.Track{ID: -1, LocalPath: filepath.Join(dir, "歌曲.mp3")}
	result := readLocalImports([]string{source}, []netease.Track{track}, filepath.Join(dir, "art"), localImportOptions{})
	if result.lyrics != 1 || result.audio != 0 || len(result.failures) != 0 || result.tracks[0].LocalLyrics != text || result.tracks[0].LocalLyricsPath == "" {
		t.Fatalf("standalone LRC was ignored: %+v", result)
	}
	a := newTestApp()
	a.pl.Cue([]netease.Track{track})
	a.pl.Hold(20 * time.Second)
	updated := result.tracks[0]
	a.pl.UpdateLocalLyrics(updated.LocalPath, updated.LocalLyricsPath, updated.LocalLyrics)
	lines, loaded := a.pl.Lyrics()
	if !loaded || len(lines) != 1 || lines[0].At != 3500*time.Millisecond || a.pl.Position() != 20*time.Second || !a.pl.Playing() {
		t.Fatalf("lyrics did not apply without interrupting playback: %+v", lines)
	}
}

// A separately named lyric can target the current local song, while ambiguous same-name songs are left untouched.
func TestImportLRCMatching(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "自选歌词.lrc")
	if err := os.WriteFile(source, []byte("[00:01]歌词"), 0o600); err != nil {
		t.Fatal(err)
	}
	tracks := []netease.Track{{ID: -1, LocalPath: filepath.Join(dir, "a", "歌曲.mp3")}, {ID: -2, LocalPath: filepath.Join(dir, "b", "歌曲.flac")}}
	options := localImportOptions{currentPath: tracks[1].LocalPath}
	result := readLocalImports([]string{source}, tracks, filepath.Join(dir, "art"), options)
	if result.lyrics != 1 || result.tracks[0].LocalLyrics != "" || result.tracks[1].LocalLyrics == "" {
		t.Fatalf("current song did not receive explicit lyrics: %+v", result)
	}
	matchedSource := filepath.Join(dir, "歌曲.lrc")
	if err := os.Rename(source, matchedSource); err != nil {
		t.Fatal(err)
	}
	result = readLocalImports([]string{matchedSource}, tracks, filepath.Join(dir, "art"), options)
	if result.lyrics != 0 || len(result.failures) != 1 || result.tracks[0].LocalLyrics != "" || result.tracks[1].LocalLyrics != "" {
		t.Fatalf("ambiguous lyrics were attached to the wrong song: %+v", result)
	}
}

// Audio and LRC selected together are paired even when the lyric appears first in the selection.
func TestImportAudioAndLRCInEitherOrder(t *testing.T) {
	dir := t.TempDir()
	audio, err := os.ReadFile("../player/testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "歌曲.mp3")
	if err := os.WriteFile(path, audio, 0o600); err != nil {
		t.Fatal(err)
	}
	source := strings.TrimSuffix(path, ".mp3") + ".lrc"
	if err := os.WriteFile(source, []byte("[00:02]同步歌词"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{{source, path}, {path, source}} {
		result := readLocalImports(paths, nil, filepath.Join(dir, "art"), localImportOptions{})
		if result.audio != 1 || result.lyrics != 1 || len(result.tracks) != 1 || len(result.failures) > 0 || result.tracks[0].LocalLyricsPath == "" {
			t.Fatalf("pairing depends on selection order: %+v", result)
		}
	}
}

// Removing a local song from its right-click menu drops it from the saved library without deleting the audio file.
func TestLocalSongMenuRemovesTrack(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	audio := filepath.Join(dir, "歌曲.mp3")
	if err := os.WriteFile(audio, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := netease.Track{ID: -2, Name: "留下", LocalPath: filepath.Join(dir, "留下.mp3")}
	gone := netease.Track{ID: -1, Name: "删除我", LocalPath: audio}
	a := newTestApp()
	a.settings = defaultSettings()
	a.localTracks = []netease.Track{gone, keep}
	a.route = route{page: pageLocal}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("删除我"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("从本地音乐移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.localTracks) != 1 || a.localTracks[0].ID != keep.ID {
		t.Fatalf("local tracks after removal = %+v", a.localTracks)
	}
	saved, err := readLocalLibrary(filepath.Join(dir, "local-library.json"), false)
	if err != nil || len(saved) != 1 || saved[0].ID != keep.ID {
		t.Fatalf("saved library = %+v, err = %v", saved, err)
	}
	if _, err := os.Stat(audio); err != nil {
		t.Fatalf("removing from the library deleted the audio file: %v", err)
	}
}

// Removing a phone import deletes the app's copy unless the song is still playing.
func TestRemovePhoneLocalTrackDeletesOwnedCopy(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	media := filepath.Join(dir, "local-media")
	audio := filepath.Join(media, "digest", "歌曲.mp3")
	if err := os.MkdirAll(filepath.Dir(audio), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audio, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := netease.Track{ID: -1, Name: "删除", LocalPath: audio}
	playingPath := filepath.Join(media, "other", "播放.mp3")
	if err := os.MkdirAll(filepath.Dir(playingPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(playingPath, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	playing := netease.Track{ID: -2, Name: "播放中", LocalPath: playingPath}
	a := newTestApp()
	a.phone = true
	a.localTracks = []netease.Track{gone}
	a.pl.Cue([]netease.Track{playing})
	a.pl.Hold(time.Second)
	a.removeLocalTrack(gone)
	if _, err := os.Stat(audio); !os.IsNotExist(err) {
		t.Fatalf("owned copy still on disk: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(audio)); !os.IsNotExist(err) {
		t.Fatalf("empty import folder still on disk: %v", err)
	}
	if len(a.localTracks) != 0 {
		t.Fatalf("local tracks after removal = %+v", a.localTracks)
	}
	a.localTracks = []netease.Track{playing}
	a.removeLocalTrack(playing)
	if _, err := os.Stat(playingPath); err != nil {
		t.Fatalf("removing the playing song deleted the file it is reading: %v", err)
	}
}

// Refreshing a file whose tags lost their cover keeps the cover already kept on disk.
func TestRefreshKeepsExistingLocalArtwork(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	art := filepath.Join(dir, "local-artwork", "album.cover")
	if err := os.MkdirAll(filepath.Dir(art), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(art, []byte("cover"), 0o600); err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile("../player/testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "歌曲.mp3")
	if err := os.WriteFile(source, audio, 0o600); err != nil {
		t.Fatal(err)
	}
	cover := (&url.URL{Scheme: "file", Path: art}).String()
	old := netease.Track{ID: -21, LocalPath: source, Album: netease.Album{Name: "专辑", PicURL: cover}}
	result := readLocalImports([]string{source}, []netease.Track{old}, filepath.Join(dir, "local-artwork"), localImportOptions{})
	if len(result.failures) != 0 || len(result.tracks) != 1 || result.tracks[0].Album.PicURL != cover {
		t.Fatalf("refresh dropped the existing artwork: %+v", result)
	}
}

// A local song can be added to a playlist from its right-click menu and
// removed there, kept locally without asking NetEase.
func TestLocalSongAddedToPlaylist(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	called := make(chan struct{}, 2)
	addToPlaylist = func(pid int64, songs ...int64) error { called <- struct{}{}; return nil }
	removeFromPlaylist = func(pid int64, songs ...int64) error { called <- struct{}{}; return nil }
	defer func() {
		addToPlaylist = netease.AddToPlaylist
		removeFromPlaylist = netease.RemoveFromPlaylist
	}()

	a := editTestApp()
	a.route = route{page: pageLocal}
	local := netease.Track{ID: -7, Name: "本地录音", LocalPath: filepath.Join(dir, "录音.mp3")}
	a.localTracks = []netease.Track{local}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("本地录音"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到歌单", "通勤"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	select {
	case <-called:
		t.Fatal("adding a local song called NetEase")
	default:
	}
	if got := a.localPlaylists[10]; len(got) != 1 || got[0] != local.ID {
		t.Fatalf("local playlist = %v", a.localPlaylists)
	}
	if saved, err := readLocalPlaylists(filepath.Join(dir, "local-playlists.json")); err != nil || len(saved[10]) != 1 || saved[10][0] != local.ID {
		t.Fatalf("saved local playlists = %v, %v", saved, err)
	}
	pl := a.playlists[10]
	if len(pl.Tracks) != 3 || pl.Tracks[0].ID != local.ID || pl.Tracks[1].ID != 1 {
		t.Fatalf("playlist tracks after adding local song = %+v", pl.Tracks)
	}

	a.route = route{page: pagePlaylist, id: 10}
	tt.Frame()
	if _, ok := tt.Find("本地录音"); !ok {
		t.Fatal("the local song is not listed in the playlist")
	}
	if err := tt.RightClick("本地录音"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("从歌单中移除"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	select {
	case <-called:
		t.Fatal("removing a local song called NetEase")
	default:
	}
	if _, ok := a.localPlaylists[10]; ok {
		t.Fatalf("local playlist still has the song: %v", a.localPlaylists)
	}
	if len(pl.Tracks) != 2 || pl.Tracks[0].ID != 1 {
		t.Fatalf("playlist tracks after removing local song = %+v", pl.Tracks)
	}
	if _, ok := tt.Find("本地录音"); ok {
		t.Fatal("the removed local song is still listed")
	}
}

// Local playlist additions survive a restart, count with NetEase songs,
// and leave with a song removed from the local library.
func TestLocalPlaylistRestoredAndCounted(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	local := netease.Track{ID: -7, Name: "本地录音", LocalPath: filepath.Join(dir, "录音.mp3")}
	if err := saveLocalPlaylists(filepath.Join(dir, "local-playlists.json"), map[int64][]int64{10: {local.ID}}); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.localTracks = []netease.Track{local}
	a.loadLocalPlaylists()
	pl := &netease.Playlist{ID: 10, Name: "通勤", TrackIDs: []struct {
		ID int64 `json:"id"`
	}{{ID: 1}}}
	a.playlists[10] = pl
	a.mergeLocalPlaylistTracks(pl)
	if len(pl.Tracks) != 1 || pl.Tracks[0].ID != local.ID {
		t.Fatalf("merged playlist = %+v", pl.Tracks)
	}
	if n := a.playlistTrackCount(pl); n != 2 {
		t.Fatalf("playlist count = %d, want 2", n)
	}
	a.removeLocalTrack(local)
	if _, ok := a.localPlaylists[10]; ok {
		t.Fatalf("removing the local song left it in playlists: %v", a.localPlaylists)
	}
	if saved, err := readLocalPlaylists(filepath.Join(dir, "local-playlists.json")); err != nil || len(saved) != 0 {
		t.Fatalf("saved local playlists after removal = %v, %v", saved, err)
	}
	if len(pl.Tracks) != 0 {
		t.Fatalf("loaded playlist kept the removed local song: %+v", pl.Tracks)
	}
}

// Hearting a local song keeps it in the liked songs playlist, and unhearting removes it.
func TestLocalSongHeartInLikedPlaylist(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	a := editTestApp()
	a.route = route{page: pageLocal}
	local := netease.Track{ID: -9, Name: "本地红心", LocalPath: filepath.Join(dir, "红心.mp3")}
	a.localTracks = []netease.Track{local}
	liked := &netease.Playlist{ID: 5, Name: "小明喜欢的音乐", SpecialType: 5, Tracks: []netease.Track{
		{ID: 1, Name: "一张相片", Duration: 200000},
	}}
	a.playlists[5] = liked
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("本地红心"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("喜欢"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if !a.localLiked(local.ID) || !a.isLiked(&local) {
		t.Fatal("the local song is not liked")
	}
	if saved, err := readLocalLikes(filepath.Join(dir, "local-likes.json")); err != nil || len(saved) != 1 || saved[0] != local.ID {
		t.Fatalf("saved local likes = %v, %v", saved, err)
	}
	if len(liked.Tracks) != 2 || liked.Tracks[0].ID != local.ID {
		t.Fatalf("liked playlist tracks = %+v", liked.Tracks)
	}
	if n := a.playlistTrackCount(liked); n != 2 {
		t.Fatalf("liked playlist count = %d, want 2", n)
	}
	if err := tt.RightClick("本地红心"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("取消喜欢"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if a.localLiked(local.ID) || a.isLiked(&local) {
		t.Fatal("the local song is still liked")
	}
	if len(liked.Tracks) != 1 || liked.Tracks[0].ID != 1 {
		t.Fatalf("liked playlist kept the unliked local song: %+v", liked.Tracks)
	}
}

// A playlist with a local song can be sorted, and the full order with the
// local song's place is kept locally while NetEase is told only its songs.
func TestPlaylistWithLocalSongSortsAndPersistsOrder(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	calls := make(chan []int64, 4)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- slices.Clone(ids)
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	local := netease.Track{ID: -7, Name: "本地录音", LocalPath: filepath.Join(dir, "录音.mp3"), Duration: 200000}
	a.localTracks = []netease.Track{local}
	a.localPlaylists = map[int64][]int64{10: {local.ID}}
	a.mergeLocalPlaylistTracks(a.playlists[10])
	pl := a.playlists[10]
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{-7, 1, 2, 3}) {
		t.Fatalf("playlist with local song = %v", got)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("排序歌单"); err != nil {
		t.Fatalf("no sort button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("本地录音"); err != nil {
		t.Fatalf("no local row: %v", err)
	}
	tt.Frame()
	first, _ := tt.Find("本地录音")
	last, _ := tt.Find("晴天")
	dragPlaylistRow(tt, first, last)
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3, -7}) {
		t.Fatalf("local song after drop: %v", got)
	}
	if err := tt.Click("完成排序"); err != nil {
		t.Fatalf("no done button: %v", err)
	}
	select {
	case got := <-calls:
		t.Fatalf("moving only the local song wrote to NetEase: %v", got)
	default:
	}
	if a.sorting.on {
		t.Fatal("the sort session survives Done")
	}
	orders, err := readLocalOrders(filepath.Join(dir, "local-playlist-orders.json"))
	if err != nil || !slices.Equal(orders[10], []int64{1, 2, 3, -7}) {
		t.Fatalf("saved local order = %v, %v", orders, err)
	}
	fresh := &netease.Playlist{ID: 10, Tracks: []netease.Track{
		{ID: 1, Name: "一张相片"}, {ID: 2, Name: "宝船"}, {ID: 3, Name: "晴天"},
	}}
	for _, id := range []int64{1, 2, 3} {
		fresh.TrackIDs = append(fresh.TrackIDs, struct {
			ID int64 `json:"id"`
		}{id})
	}
	a.mergeLocalPlaylistTracks(fresh)
	if got := testTrackIDs(fresh.Tracks); !slices.Equal(got, []int64{1, 2, 3, -7}) {
		t.Fatalf("reloaded playlist order = %v", got)
	}
}

// Liked songs can be sorted too, keeping local likes in the saved order
// while NetEase receives only the remote song IDs.
func TestLikedSongsCanSortWithLocalLikes(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	calls := make(chan []int64, 4)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- slices.Clone(ids)
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := editTestApp()
	liked := &netease.Playlist{ID: 5, Name: "小明喜欢的音乐", SpecialType: 5, Tracks: []netease.Track{
		{ID: 1, Name: "一张相片", Duration: 200000},
		{ID: 2, Name: "宝船", Duration: 200000},
		{ID: 3, Name: "晴天", Duration: 269000},
	}}
	for _, id := range []int64{1, 2, 3} {
		liked.TrackIDs = append(liked.TrackIDs, struct {
			ID int64 `json:"id"`
		}{id})
	}
	liked.TrackOffset = len(liked.TrackIDs)
	a.playlists[5] = liked
	local := netease.Track{ID: -9, Name: "本地红心", LocalPath: filepath.Join(dir, "红心.mp3"), Duration: 200000}
	a.localTracks = []netease.Track{local}
	a.localLikes = []int64{local.ID}
	a.mergeLocalPlaylistTracks(liked)
	a.route = route{page: pagePlaylist, id: 5}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("排序歌单"); err != nil {
		t.Fatalf("liked songs have no sort button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("宝船"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	if got := testTrackIDs(liked.Tracks); !slices.Equal(got, []int64{-9, 1, 3, 2}) {
		t.Fatalf("liked songs after drop: %v", got)
	}
	if err := tt.Click("完成排序"); err != nil {
		t.Fatal(err)
	}
	got := wait(t, calls, "the liked order")
	if !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("sent %v, want 1,3,2", got)
	}
	answerSort(t, a, nil)
	if a.sorting.on {
		t.Fatal("the sort session survives Done")
	}
	orders, err := readLocalOrders(filepath.Join(dir, "local-playlist-orders.json"))
	if err != nil || !slices.Equal(orders[5], []int64{-9, 1, 3, 2}) {
		t.Fatalf("saved liked order = %v, %v", orders, err)
	}
}
