package app

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

var playlistSongs = netease.SongDetails

// A remainder belongs to one snapshot, so a refresh or login discards its replies.
type playlistRemainder struct {
	pl       *netease.Playlist
	profile  *netease.Profile
	revision uint64
	loading  bool
	err      string
	play     *playlistPlay
	// grow is how many of pl.Tracks the player's queue holds, to extend
	// once the rest has loaded.
	grow int
}

type playlistPlay struct {
	id      int64
	shuffle bool
	current *netease.Track
}

func (a *app) remainingPlaylist(pl *netease.Playlist) *playlistRemainder {
	if a.playlistMore == nil {
		a.playlistMore = map[int64]*playlistRemainder{}
	}
	d := a.playlistMore[pl.ID]
	if d == nil || d.pl != pl {
		d = &playlistRemainder{pl: pl, profile: a.profile, revision: a.likeSync.revision}
		a.playlistMore[pl.ID] = d
	}
	return d
}

func (a *app) morePlaylistSongs(d *playlistRemainder) {
	p := d.pl
	if d.loading || d.err != "" || p.TrackOffset >= len(p.TrackIDs) {
		return
	}
	d.loading = true
	end := min(p.TrackOffset+400, len(p.TrackIDs))
	ids := make([]int64, end-p.TrackOffset)
	for i := range ids {
		ids[i] = p.TrackIDs[p.TrackOffset+i].ID
	}
	fetch := playlistSongs
	go func() {
		tracks, err := fetch(ids)
		// Details can omit unavailable songs or return them out of order.
		byID := make(map[int64]netease.Track, len(tracks))
		for _, tr := range tracks {
			byID[tr.ID] = tr
		}
		ordered := make([]netease.Track, 0, len(ids))
		for _, id := range ids {
			if tr, ok := byID[id]; ok {
				ordered = append(ordered, tr)
			}
		}
		a.post(func() { a.playlistSongsLoaded(d, end, ordered, err) })
	}()
}

func (a *app) playlistSongsLoaded(d *playlistRemainder, end int, tracks []netease.Track, err error) {
	p := d.pl
	if a.profile != d.profile || a.playlists[p.ID] != p || a.playlistMore[p.ID] != d {
		return
	}
	d.loading = false
	if p.ID == a.likedPlaylist() && d.revision != a.likeSync.revision {
		d.err = "歌单已更新"
		a.loadPlaylist(p.ID, false, true)
		return
	}
	if err != nil {
		d.err = "歌曲加载失败"
		return
	}
	p.Tracks = append(p.Tracks, tracks...)
	if a.localPlaylistCount(p.ID) > 0 || len(a.localOrders[p.ID]) > 0 {
		a.mergeLocalPlaylistTracks(p)
	}
	p.TrackOffset = end
	if d.grow > 0 && len(p.Tracks) > d.grow {
		if len(a.pl.Queue()) == d.grow {
			a.pl.ExtendQueue(p.Tracks)
			d.grow = len(p.Tracks)
		} else {
			d.grow = 0
		}
	}
	if play := d.play; play != nil && len(p.Tracks) > 0 {
		ready := play.id == 0
		if !ready {
			for i := range p.Tracks {
				if p.Tracks[i].ID == play.id {
					ready = true
					break
				}
			}
		}
		if ready || p.TrackOffset >= len(p.TrackIDs) {
			d.play = nil
			if a.pl.Current() == play.current {
				a.playPlaylist(p, play.id, play.shuffle)
			}
		}
	}
	if p.TrackOffset < len(p.TrackIDs) {
		if d.play != nil || d.grow > 0 || a.route == (route{page: pagePlaylist, id: p.ID}) {
			a.morePlaylistSongs(d)
		}
		return
	}
	d.grow = 0
}

// Play starts immediately on the already-loaded songs (both on phone and
// desktop) while remaining batches load silently in the background and extend
// the live queue via ExtendQueue.
func (a *app) playPlaylist(p *netease.Playlist, id int64, shuffle bool) {
	d := a.remainingPlaylist(p)
	// A later play choice supersedes one waiting for another playlist's details.
	for _, other := range a.playlistMore {
		other.play, other.grow = nil, 0
	}
	at := -1
	if id != 0 {
		for i := range p.Tracks {
			if p.Tracks[i].ID == id {
				at = i
				break
			}
		}
	} else if !shuffle && len(p.Tracks) > 0 {
		at = 0
	}
	canPlayNow := len(p.Tracks) > 0 && ((at >= 0 && at < len(p.Tracks)) || (shuffle && id == 0))
	if p.TrackOffset < len(p.TrackIDs) {
		d.err = ""
		if canPlayNow {
			d.grow = len(p.Tracks)
		} else {
			d.play = &playlistPlay{id, shuffle, a.pl.Current()}
		}
		a.morePlaylistSongs(d)
		if d.play != nil {
			return
		}
	}
	if len(p.Tracks) == 0 {
		return
	}
	if shuffle && id == 0 {
		a.pl.PlayShuffledFrom(p.Tracks, player.QueueSource{Kind: "list", ID: p.ID})
		return
	}
	if a.pl.Shuffle() != shuffle {
		a.pl.ToggleShuffle()
	}
	a.pl.PlayQueueFrom(p.Tracks, at, player.QueueSource{Kind: "list", ID: p.ID})
}

// songFilter keeps normalized text and matching indices, never a second song queue.
type songFilter struct {
	query   string
	source  *netease.Playlist
	text    []string
	matched string
	count   int
	indices []int
}

func writeLower(b *strings.Builder, s string) {
	// Fast scan: ASCII lowercase + CJK characters (U+3000..U+9FFF) never change
	// under ToLower, so almost all Chinese track names copy in one memcpy.
	clean := true
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			if c >= 'A' && c <= 'Z' {
				clean = false
				break
			}
			i++
			continue
		}
		// 3-byte UTF-8 for U+3000..U+9FFF starts with 0xE3..0xE9.
		if c >= 0xE3 && c <= 0xE9 && i+2 < len(s) {
			i += 3
			continue
		}
		clean = false
		break
	}
	if clean {
		b.WriteString(s)
		return
	}
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteByte(byte(r + ('a' - 'A')))
		case r < 0x80:
			b.WriteByte(byte(r))
		case r >= 0x3000 && r <= 0x9FFF:
			b.WriteRune(r)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
}

func appendSongSearchText(b *strings.Builder, t *netease.Track) {
	writeLower(b, t.Name)
	b.WriteByte('\n')
	for i, ar := range t.Artists {
		if i > 0 {
			b.WriteString(" / ")
		}
		writeLower(b, ar.Name)
	}
	b.WriteByte('\n')
	writeLower(b, t.Album.Name)
	b.WriteByte('\n')
	for i, al := range t.Alias {
		if i > 0 {
			b.WriteByte(' ')
		}
		writeLower(b, al)
	}
}

func songSearchText(t *netease.Track) string {
	var b strings.Builder
	appendSongSearchText(&b, t)
	return b.String()
}

func (f *songFilter) rows(p *netease.Playlist) []int {
	if f.source != p || len(f.text) > len(p.Tracks) {
		f.source, f.text, f.count = p, nil, -1
	}
	q := strings.ToLower(strings.TrimSpace(f.query))
	if q == "" {
		f.matched, f.count, f.indices = q, len(p.Tracks), nil
		return nil
	}
	if start := len(f.text); start < len(p.Tracks) {
		add := len(p.Tracks) - start
		if cap(f.text) < len(p.Tracks) {
			next := make([]string, start, len(p.Tracks))
			copy(next, f.text)
			f.text = next
		}
		// Pack all newly indexed tracks into one backing string so 10k tracks
		// take 1 string allocation instead of 10,000.
		var totalBytes int
		for i := start; i < len(p.Tracks); i++ {
			t := &p.Tracks[i]
			totalBytes += len(t.Name) + len(t.Album.Name) + 3
			for _, ar := range t.Artists {
				totalBytes += len(ar.Name) + 3
			}
			for _, al := range t.Alias {
				totalBytes += len(al) + 1
			}
		}
		var b strings.Builder
		b.Grow(totalBytes)
		spans := make([][2]int, add)
		for i := range add {
			from := b.Len()
			appendSongSearchText(&b, &p.Tracks[start+i])
			spans[i] = [2]int{from, b.Len()}
		}
		packed := b.String()
		for _, sp := range spans {
			f.text = append(f.text, packed[sp[0]:sp[1]])
		}
	}
	if f.matched == q && f.count == len(p.Tracks) {
		return f.indices
	}
	f.matched, f.count = q, len(p.Tracks)
	f.indices = make([]int, 0)
	words := strings.Fields(q)
	for i, text := range f.text {
		match := true
		for _, word := range words {
			if !strings.Contains(text, word) {
				match = false
				break
			}
		}
		if match {
			f.indices = append(f.indices, i)
		}
	}
	return f.indices
}

// playlistSearch filters the songs from the desktop playlist header or
// the fixed phone navigation bar.
func (a *app) playlistSearch(c *ui.Context) {
	p := a.pal
	// A press anywhere in the field, its magnifier too, types in it. It is
	// a pill as tall as the buttons beside it.
	field := ui.Row(c).Width(220).Height(36).AlignSelf(ui.Center).PaddingX(14).Gap(7).Radius(999).AlignItems(ui.Center).Cursor(ui.CursorText).
		OnClick(func() { a.playlistSearchBox.Focus(c) })
	if a.phone {
		field.Grow(1).Basis(0).MinWidth(0).Height(44).Padding(0, 0, 0, 10).Radius(9)
	}
	if c.Focused(a.playlistSearchBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
	} else {
		field.Background(p.hover.Over(p.bg))
	}
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.muted)
		in := ui.TextInputBase(c.Key("playlist-song-search"), &a.playlistFilter.query).Bind(&a.playlistSearchBox).
			Grow(1).MinWidth(0).FillHeight().FontSize(13).Placeholder("搜索歌单内歌曲").Label("搜索歌单内歌曲").
			OnChange(func() { a.ls().ScrollTo(0, ui.Start) })
		if a.phone {
			in.FocusBind(&a.phonePlaylistEditing, true)
			if in.Submitted() {
				a.phonePlaylistEditing = false
			}
		}
		if a.playlistFilter.query != "" {
			clear := ui.ButtonBase(c.Key("clear-song-search")).Size(18, 18).Radius(999).Center().Label("清除歌曲搜索").TextColor(p.muted).KeepFocus()
			if a.phone {
				clear.Size(44, 44)
			}
			if clear.Hovered() {
				clear.Background(p.press)
			}
			clear.Children(func() { ui.Icon(c, iconX).Size(11, 11) })
			clear.OnClick(a.clearPlaylistSearch)
		}
	})
}

func (a *app) clearPlaylistSearch() {
	a.playlistFilter.query = ""
	a.ls().ScrollTo(0, ui.Start)
}

// invalidatePlaylistFilter drops the cached song search text after a
// playlist's tracks change.
func (a *app) invalidatePlaylistFilter() {
	a.playlistFilter = songFilter{query: a.playlistFilter.query}
}

// playlistProgress loads remaining pages silently and only offers a subtle
// bottom retry action when a background batch fails.
func (a *app) playlistProgress(c *ui.Context, p *netease.Playlist) {
	if p.TrackOffset >= len(p.TrackIDs) {
		return
	}
	d := a.remainingPlaylist(p)
	if d.err == "" {
		return
	}
	ui.Row(c).Padding(16, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, d.err).FontSize(12).TextColor(a.pal.muted)
		a.settingButton(c, "retry", "重试", false).OnClick(func() { d.err = ""; a.morePlaylistSongs(d) })
	})
}
