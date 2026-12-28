package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with NetEase; tests replace them.
var (
	createPlaylist      = netease.CreatePlaylist
	renamePlaylist      = netease.RenamePlaylist
	addToPlaylist       = netease.AddToPlaylist
	removeFromPlaylist  = netease.RemoveFromPlaylist
	deletePlaylist      = netease.DeletePlaylist
	savePlaylist        = netease.SubscribePlaylist
	updatePlaylistOrder = netease.UpdatePlaylistOrder
)

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	open   bool
	name   string
	rename int64          // the playlist renamed, or 0 to make one
	add    *netease.Track // the song to add to the playlist made, if any
	busy   bool           // NetEase is making the playlist
}

// deleteDialog asks whether to delete one of the listener's playlists.
type deleteDialog struct {
	open bool
	id   int64
	name string
}

// editable returns the listener's playlist id if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(id int64) *netease.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id && a.mine[i].SpecialType != 5 {
			return &a.mine[i]
		}
	}
	return nil
}

// ownsPlaylist returns the listener's playlist id, including the liked
// songs, or nil for someone else's.
func (a *app) ownsPlaylist(id int64) *netease.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id {
			return &a.mine[i]
		}
	}
	return nil
}

// playlistOrder is one order of a playlist: every ID NetEase knows, and
// the songs whose details loaded. IDs with no details are unavailable
// songs, which still count in the full order.
type playlistOrder struct {
	ids    []int64
	tracks []netease.Track
}

// playlistSort is one playlist's edit session: the order it began with, the
// song chosen to move, and the order it has as the listener drags. NetEase
// hears of it only when the listener confirms.
type playlistSort struct {
	on      bool
	pid     int64
	before  playlistOrder // the order entering the session found
	track   int64         // the song chosen to move, or 0
	dirty   bool          // the order changed since the session began
	sending bool          // the confirmed order is on its way to NetEase
}

// playlistSortCommit is one confirmed order whose answer is due.
type playlistSortCommit struct {
	pid     int64
	ids     []int64
	profile *netease.Profile
	pl      *netease.Playlist
}

// playlistOrderWriter serializes one playlist's order writes. While one
// request is away, local edits go on; the next write reads the order then
// current, so only the newest order need reach NetEase.
type playlistOrderWriter struct {
	pid     int64
	pl      *netease.Playlist
	profile *netease.Profile
	base    playlistOrder // the newest order NetEase confirmed
	sent    playlistOrder // the order whose answer is due
	running bool
}

// playlistOrderCommit is one whole-order write whose answer is due.
type playlistOrderCommit struct {
	writer *playlistOrderWriter
	sent   playlistOrder
}

// playlistRemoteIDs returns only the IDs NetEase knows: local songs have
// negative IDs and are kept here.
func playlistRemoteIDs(ids []int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id >= 0 {
			out = append(out, id)
		}
	}
	return out
}

// playlistOrderIDs returns the full order of pl: every ID NetEase knows,
// including unavailable songs, with the local songs' negative IDs placed
// where their visible rows are. Test fixtures and early sidebar copies can
// have only their songs; then those are all the IDs known.
func playlistOrderIDs(pl *netease.Playlist) []int64 {
	var remote []int64
	if len(pl.TrackIDs) == 0 {
		remote = make([]int64, 0, len(pl.Tracks))
		for _, tr := range pl.Tracks {
			if tr.LocalPath == "" && tr.ID >= 0 {
				remote = append(remote, tr.ID)
			}
		}
	} else {
		remote = make([]int64, len(pl.TrackIDs))
		for i, tr := range pl.TrackIDs {
			remote[i] = tr.ID
		}
	}
	hasLocal := false
	for _, tr := range pl.Tracks {
		if tr.LocalPath != "" || tr.ID < 0 {
			hasLocal = true
			break
		}
	}
	if !hasLocal {
		return remote
	}
	at := make(map[int64]int, len(remote))
	for i, id := range remote {
		at[id] = i
	}
	out := make([]int64, 0, len(remote)+len(pl.Tracks))
	var pending []int64
	cursor := 0
	for _, tr := range pl.Tracks {
		if tr.LocalPath != "" || tr.ID < 0 {
			pending = append(pending, tr.ID)
			continue
		}
		idx, ok := at[tr.ID]
		if !ok || idx < cursor {
			out = append(out, pending...)
			pending = pending[:0]
			out = append(out, tr.ID)
			continue
		}
		for cursor < idx {
			out = append(out, remote[cursor])
			cursor++
		}
		out = append(out, pending...)
		pending = pending[:0]
		out = append(out, remote[idx])
		cursor = idx + 1
	}
	out = append(out, remote[cursor:]...)
	out = append(out, pending...)
	return out
}

func writePlaylistOrderIDs(pl *netease.Playlist, ids []int64) {
	remote := playlistRemoteIDs(ids)
	pl.TrackIDs = pl.TrackIDs[:0]
	for _, id := range remote {
		pl.TrackIDs = append(pl.TrackIDs, struct {
			ID int64 `json:"id"`
		}{id})
	}
	// A fixture or sidebar copy that only had Tracks now knows that they
	// are all resolved. Real playlist pages already count the unavailable
	// songs in TrackOffset.
	if pl.TrackOffset == 0 {
		remoteCount := 0
		for _, tr := range pl.Tracks {
			if tr.LocalPath == "" && tr.ID >= 0 {
				remoteCount++
			}
		}
		if len(remote) == remoteCount {
			pl.TrackOffset = len(remote)
		}
	}
}

// playlistOrderPositions maps each visible song to its index in the full
// ID order. The visible order must be the full order filtered, or a drop
// could move the wrong ID where unavailable songs are missing.
func playlistOrderPositions(pl *netease.Playlist, ids []int64) ([]int, bool) {
	at := make(map[int64]int, len(ids))
	for i, id := range ids {
		if _, dup := at[id]; dup {
			return nil, false
		}
		at[id] = i
	}
	positions := make([]int, len(pl.Tracks))
	prev := -1
	for i, tr := range pl.Tracks {
		pos, ok := at[tr.ID]
		if !ok || pos <= prev {
			return nil, false
		}
		positions[i] = pos
		prev = pos
	}
	return positions, true
}

// moveSliceRows moves rows, in order, before to in the original indexing,
// as ListState.Reorder asks.
func moveSliceRows[T any](items []T, rows []int, to int) []T {
	moved := make([]T, 0, len(rows))
	for _, row := range rows {
		moved = append(moved, items[row])
	}
	rest := make([]T, 0, len(items)-len(rows))
	at := -1
	for i, it := range items {
		if i == to {
			at = len(rest)
		}
		if !slices.Contains(rows, i) {
			rest = append(rest, it)
		}
	}
	if to == len(items) {
		at = len(rest)
	}
	if at < 0 {
		return slices.Clone(items)
	}
	return slices.Insert(rest, at, moved...)
}

// playlistOrderMove returns pl before and after moving its visible song
// from before the visible song target, or its end for target past the
// last. Hidden unavailable songs keep their relative place in the full IDs.
func playlistOrderMove(pl *netease.Playlist, from, target int) (before, after playlistOrder, ok bool) {
	if pl == nil || target == from || target == from+1 {
		return before, after, false
	}
	ids := playlistOrderIDs(pl)
	positions, consistent := playlistOrderPositions(pl, ids)
	if !consistent || from < 0 || from >= len(positions) || target < 0 || target > len(positions) {
		return before, after, false
	}
	fullFrom := positions[from]
	fullTarget := len(ids)
	if target < len(positions) {
		fullTarget = positions[target]
	}
	before = playlistOrder{ids: slices.Clone(ids), tracks: slices.Clone(pl.Tracks)}
	after = playlistOrder{
		ids:    moveSliceRows(ids, []int{fullFrom}, fullTarget),
		tracks: moveSliceRows(pl.Tracks, []int{from}, target),
	}
	return before, after, true
}

func applyPlaylistOrder(pl *netease.Playlist, order playlistOrder) {
	writePlaylistOrderIDs(pl, order.ids)
	pl.Tracks = slices.Clone(order.tracks)
}

func samePlaylistOrder(pl *netease.Playlist, order playlistOrder) bool {
	if !slices.Equal(playlistOrderIDs(pl), order.ids) || len(pl.Tracks) != len(order.tracks) {
		return false
	}
	for i, tr := range pl.Tracks {
		if tr.ID != order.tracks[i].ID {
			return false
		}
	}
	return true
}

// sortCheck draws the circle that selects a song in a sort session.
func (a *app) sortCheck(c *ui.Context, selected bool) {
	p := a.pal
	b := ui.Box(c).Size(22, 22).Radius(11).Border(1.5, p.faint).Center()
	if selected {
		b.Background(p.accent).Border(1.5, p.accent)
		b.Children(func() { ui.Icon(c, iconCheck).Size(13, 13).TextColor(p.onAccent) })
	}
}

// canReorderPlaylist reports whether the playlist's rows may drag now:
// its own, including the liked songs, unfiltered and fully resolved.
func (a *app) canReorderPlaylist(pl *netease.Playlist, indices []int) bool {
	return pl != nil && indices == nil && len(pl.Tracks) > 1 &&
		pl.TrackOffset >= len(pl.TrackIDs) && a.ownsPlaylist(pl.ID) != nil
}

// canSortPlaylist reports whether the sort button may begin a session:
// the playlist is fully loaded, owned and unfiltered.
func (a *app) canSortPlaylist(pl *netease.Playlist) bool {
	return a.route.page == pagePlaylist && !a.phonePlaylistSearch && a.playlistFilter.query == "" &&
		a.canReorderPlaylist(pl, nil)
}

// sortingFor reports whether playlist pid is in a sort session shown now.
func (a *app) sortingFor(pid int64) bool {
	return a.sorting.on && a.sorting.pid == pid && a.route.page == pagePlaylist && a.route.id == pid
}

// startSorting begins a session with the playlist's current order, which
// Cancel puts back. Nothing reaches NetEase until the listener confirms.
func (a *app) startSorting(pid int64) {
	if a.sorting.on {
		return
	}
	pl := a.playlists[pid]
	if !a.canSortPlaylist(pl) {
		return
	}
	a.sorting = playlistSort{on: true, pid: pid, before: playlistOrder{
		ids:    playlistOrderIDs(pl),
		tracks: slices.Clone(pl.Tracks),
	}}
}

// toggleSortTrack chooses the song to move, or lets it go.
func (a *app) toggleSortTrack(pid, id int64) {
	if !a.sortingFor(pid) || a.sorting.sending {
		return
	}
	if a.sorting.track == id {
		a.sorting.track = 0
	} else {
		a.sorting.track = id
	}
	mygo.Haptics.Selection()
}

// cancelSorting puts the order entering the session back, before NetEase
// hears of it. A confirmed order has no such way back.
func (a *app) cancelSorting() {
	s := &a.sorting
	if !s.on || s.sending {
		return
	}
	if pl := a.playlists[s.pid]; pl != nil {
		applyPlaylistOrder(pl, s.before)
	}
	dirty := s.dirty
	if dirty {
		_ = a.storeLocalOrder(s.pid, s.before.ids)
	}
	*s = playlistSort{}
	if dirty {
		a.toast = "已取消排序"
	}
}

// leaveSorting puts the order back silently as the page leaves, unless the
// confirmed order is already on its way.
func (a *app) leaveSorting() {
	s := &a.sorting
	if !s.on || s.sending {
		return
	}
	if pl := a.playlists[s.pid]; pl != nil {
		applyPlaylistOrder(pl, s.before)
	}
	if s.dirty {
		_ = a.storeLocalOrder(s.pid, s.before.ids)
	}
	*s = playlistSort{}
}

// confirmSorting sends the session's order once. It stays on screen until
// NetEase answers, so a failure leaves the draft to retry or cancel.
func (a *app) confirmSorting() {
	s := &a.sorting
	if !s.on || s.sending {
		return
	}
	pl := a.playlists[s.pid]
	if pl == nil {
		*s = playlistSort{}
		return
	}
	current := playlistOrderIDs(pl)
	if slices.Equal(current, s.before.ids) {
		*s = playlistSort{}
		return
	}
	if slices.Equal(playlistRemoteIDs(current), playlistRemoteIDs(s.before.ids)) {
		if err := a.storeLocalOrder(s.pid, current); err != nil {
			a.toast = "排序失败，请稍后再试"
			return
		}
		*s = playlistSort{}
		a.toast = "顺序已保存"
		return
	}
	if err := a.storeLocalOrder(s.pid, current); err != nil {
		a.toast = "排序失败，请稍后再试"
		return
	}
	s.sending = true
	commit := playlistSortCommit{pid: s.pid, ids: current, profile: a.profile, pl: pl}
	go func() {
		err := updatePlaylistOrder(commit.pid, playlistRemoteIDs(commit.ids)...)
		a.post(func() { a.sortingAnswered(commit, err) })
	}()
}

func (a *app) sortingAnswered(c playlistSortCommit, err error) {
	s := &a.sorting
	if !s.on || s.pid != c.pid {
		return
	}
	s.sending = false
	if a.profile != c.profile || a.playlists[c.pid] != c.pl {
		*s = playlistSort{}
		if err != nil {
			a.toast = "排序失败，请稍后再试"
		}
		return
	}
	if err != nil {
		if a.sortingFor(c.pid) {
			// The listener stayed: keep the draft so they can retry or
			// cancel it back to the order entering the session.
			a.toast = "排序失败，请稍后再试"
			return
		}
		applyPlaylistOrder(c.pl, s.before)
		_ = a.storeLocalOrder(c.pid, s.before.ids)
		*s = playlistSort{}
		a.toast = "排序失败，请稍后再试"
		return
	}
	*s = playlistSort{}
	if err := a.storeLocalOrder(c.pid, c.ids); err != nil {
		a.toast = "排序失败，请稍后再试"
		return
	}
	a.toast = "顺序已保存"
}

// moveSortTrackToTop puts the chosen song before every other one.
func (a *app) moveSortTrackToTop() {
	s := &a.sorting
	if !s.on || s.track == 0 || s.sending {
		return
	}
	pl := a.playlists[s.pid]
	if pl == nil || !a.canReorderPlaylist(pl, nil) {
		return
	}
	from := slices.IndexFunc(pl.Tracks, func(t netease.Track) bool { return t.ID == s.track })
	if from <= 0 {
		return
	}
	a.reorderPlaylist(s.pid, from, 0)
	a.ls().ScrollTo(1, ui.Start)
}

// moveSortTrackToEnd puts the chosen song after every other one.
func (a *app) moveSortTrackToEnd() {
	s := &a.sorting
	if !s.on || s.track == 0 || s.sending {
		return
	}
	pl := a.playlists[s.pid]
	if pl == nil || !a.canReorderPlaylist(pl, nil) {
		return
	}
	from := slices.IndexFunc(pl.Tracks, func(t netease.Track) bool { return t.ID == s.track })
	if from < 0 || from == len(pl.Tracks)-1 {
		return
	}
	a.reorderPlaylist(s.pid, from, len(pl.Tracks))
	a.ls().ScrollTo(len(pl.Tracks), ui.End)
}

// reorderPlaylistRows translates the list's rows, whose first is the
// playlist header and whose last is its loading footer, to visible songs.
func (a *app) reorderPlaylistRows(pid int64, rows []int, to, count int) {
	if len(rows) != 1 {
		return
	}
	row := rows[0]
	if row <= 0 || row > count {
		return
	}
	target := max(1, min(to, count+1)) - 1
	a.reorderPlaylist(pid, row-1, target)
}

// reorderPlaylist moves a song at once. Its whole-order writes run one at
// a time and coalesce while the listener drags on, so an older answer can
// never overwrite a newer order.
func (a *app) reorderPlaylist(pid int64, from, target int) {
	pl := a.playlists[pid]
	if pl == nil || !a.canReorderPlaylist(pl, nil) {
		return
	}
	before, after, ok := playlistOrderMove(pl, from, target)
	if !ok {
		return
	}
	applyPlaylistOrder(pl, after)
	// A sort session stages its order: Done sends the whole thing, so a
	// drag inside one must not reach NetEase first.
	if s := &a.sorting; s.on && s.pid == pid && !s.sending {
		s.dirty = true
		return
	}
	remoteChanged := !slices.Equal(playlistRemoteIDs(before.ids), playlistRemoteIDs(after.ids))
	w := a.orderingPl[pid]
	if w != nil && (w.pl != pl || w.profile != a.profile) {
		w = nil
	}
	if err := a.storeLocalOrder(pid, after.ids); err != nil {
		applyPlaylistOrder(pl, before)
		a.toast = "排序失败，请稍后再试"
		return
	}
	if remoteChanged || (w != nil && w.running) {
		if w == nil {
			w = &playlistOrderWriter{pid: pid, pl: pl, profile: a.profile, base: before}
			if a.orderingPl == nil {
				a.orderingPl = map[int64]*playlistOrderWriter{}
			}
			a.orderingPl[pid] = w
		}
		if !w.running {
			a.sendPlaylistOrder(w)
		}
		return
	}
	a.toast = "顺序已保存"
}

func (a *app) sendPlaylistOrder(w *playlistOrderWriter) {
	sent := playlistOrder{ids: playlistOrderIDs(w.pl), tracks: slices.Clone(w.pl.Tracks)}
	w.sent = sent
	w.running = true
	commit := playlistOrderCommit{writer: w, sent: sent}
	go func() {
		err := updatePlaylistOrder(w.pid, playlistRemoteIDs(sent.ids)...)
		a.post(func() { a.playlistReorderAnswered(commit, err) })
	}()
}

func (a *app) playlistReorderAnswered(commit playlistOrderCommit, err error) {
	w := commit.writer
	if w == nil || a.orderingPl[w.pid] != w {
		return
	}
	w.running = false
	if a.profile != w.profile || a.playlists[w.pid] != w.pl {
		delete(a.orderingPl, w.pid)
		return
	}
	latest := slices.Equal(playlistOrderIDs(w.pl), commit.sent.ids)
	if err == nil {
		w.base = commit.sent
		if !latest {
			a.sendPlaylistOrder(w)
			return
		}
		delete(a.orderingPl, w.pid)
		_ = a.storeLocalOrder(w.pid, playlistOrderIDs(w.pl))
		if !a.sortingFor(w.pid) {
			a.toast = "顺序已保存"
		}
		return
	}
	if !latest {
		// The failed snapshot is already old. Write the newest one before
		// deciding that the listener's work cannot stay.
		a.sendPlaylistOrder(w)
		return
	}
	delete(a.orderingPl, w.pid)
	// Another kind of edit meanwhile wins over the rollback; removing or
	// adding songs must not be undone by an older answer.
	if samePlaylistOrder(w.pl, commit.sent) {
		applyPlaylistOrder(w.pl, w.base)
		_ = a.storeLocalOrder(w.pid, w.base.ids)
	}
	if !a.sortingFor(w.pid) {
		a.toast = "排序失败，请稍后再试"
	}
}

func (a *app) playlistManagementActions(pl *netease.Playlist, mine bool, item func(string, func()), separator func()) {
	if !mine {
		item("取消收藏", func() { a.toggleSaved(*pl) })
		return
	}
	item("重命名…", func() { a.startRename(pl) })
	separator()
	item("删除歌单…", func() { a.confirmDelete(pl) })
}

func (a *app) playlistManagementItems(pl *netease.Playlist, mine bool) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.playlistManagementActions(pl, mine, func(label string, run func()) {
			if m.Item(label).Chosen() {
				run()
			}
		}, m.Separator)
	}
}

func (a *app) phonePlaylistActions(c *ui.Context, pl *netease.Playlist) {
	b := iconButton(c, iconMore, 18, a.pal.muted, "歌单操作："+pl.Name).Size(44, 44)
	if b.Clicked() {
		anchor := b.Bounds()
		if a.presentNativePlaylistMenu(pl, anchor) {
			return
		}
		a.setPhoneMenuAnchor(anchor)
		a.phonePlaylistTarget = pl.ID
	}
}

func (a *app) phonePlaylistActionsSheet(c *ui.Context) {
	id := a.phonePlaylistTarget
	if id == 0 {
		return
	}
	owned := a.ownsPlaylist(id)
	mine := owned != nil && owned.SpecialType != 5
	liked := owned != nil && owned.SpecialType == 5
	var pl *netease.Playlist
	if owned != nil {
		pl = owned
	} else {
		i := slices.IndexFunc(a.saved, func(pl netease.Playlist) bool { return pl.ID == id })
		if i < 0 {
			a.phonePlaylistTarget = 0
			return
		}
		pl = &a.saved[i]
	}
	canSort := owned != nil && a.canSortPlaylist(a.playlists[id])
	height := float32(218)
	if canSort {
		height += 52
	}
	if mine {
		height = 274
		if canSort {
			height = 326
		}
	}
	dismiss := func() { a.phonePlaylistTarget = 0 }
	fg := a.pal.text
	a.phoneAnchoredPanel(c, "playlist-actions", "歌单操作", height, false, dismiss, nil, func() {
		ui.Scroll(c.Key("playlist-actions")).Grow(1).MinHeight(0).Children(func() {
			ui.Row(c.Key("playlist")).Height(52).Shrink(0).PaddingX(11).Gap(12).AlignItems(ui.Center).Children(func() {
				a.cover(c, pl.Cover(), 120, 40, 6)
				ui.Text(c, pl.Name).Grow(1).MinWidth(0).FontSize(16).FontWeight(700).SingleLine()
			})
			if canSort {
				a.phoneOptionRow(c.Key("sort"), "排序歌单", iconUpDown, nil, fg, func() {
					dismiss()
					a.startSorting(id)
				})
			}
			a.phoneOptionRow(c.Key("share"), "分享歌单", iconShare, nil, fg, func() {
				dismiss()
				copyText(fmt.Sprintf("https://music.163.com/playlist?id=%d", pl.ID))
				a.toast = "已复制链接"
			})
			if mine {
				a.phoneOptionRow(c.Key("rename"), "重命名…", nil, nil, fg, func() {
					dismiss()
					a.startRename(pl)
				})
				phoneOptionDivider(c.Key("actions-divider"), fg)
				a.phoneOptionRow(c.Key("delete"), "删除歌单…", iconTrash, nil, fg, func() {
					dismiss()
					a.confirmDelete(pl)
				})
				return
			}
			if liked {
				return
			}
			phoneOptionDivider(c.Key("actions-divider"), fg)
			a.phoneOptionRow(c.Key("unsave"), "取消收藏", iconTrash, nil, fg, func() {
				dismiss()
				a.toggleSaved(*pl)
			})
		})
	})
}

// isSaved reports whether the listener saved playlist pl, as its page or
// the sidebar says.
func (a *app) isSaved(pl *netease.Playlist) bool {
	return pl.Subscribed || slices.ContainsFunc(a.saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
}

// savable reports whether the listener may save playlist pl: anyone's but
// their own. Signed out, saving asks them to sign in.
func (a *app) savable(pl *netease.Playlist) bool {
	return a.profile == nil || pl.Creator.UserID != a.profile.UserID
}

// toggleSaved saves playlist pl for the listener, or unsaves it, at once
// in the app and then with NetEase, going back if NetEase refuses. Signed
// out, it asks the listener to sign in.
func (a *app) toggleSaved(pl netease.Playlist) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	id := pl.ID
	if a.savingPl[id] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[int64]bool{}
	}
	a.savingPl[id] = true
	save := !a.isSaved(&pl)
	at := a.setSaved(pl, save, 0)
	uid := a.profile.UserID
	go func() {
		err := savePlaylist(id, save)
		a.post(func() {
			delete(a.savingPl, id)
			switch {
			case a.profile == nil || a.profile.UserID != uid:
				// Signed out or in as someone else meanwhile.
			case err != nil:
				a.setSaved(pl, !save, max(at, 0))
				a.toast = "操作失败，请稍后再试"
			case save:
				a.toast = "已收藏"
			default:
				a.toast = "已取消收藏"
			}
		})
	}()
}

// setSaved marks playlist pl saved or not, on its page and in the sidebar,
// where a saved one goes at index at, and returns where it was there, or
// -1.
func (a *app) setSaved(pl netease.Playlist, save bool, at int) int {
	if loaded := a.playlists[pl.ID]; loaded != nil {
		loaded.Subscribed = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	saved := slices.Clone(a.saved)
	was := slices.IndexFunc(saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Subscribed = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	a.saved = saved
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	go func() {
		made, saved, err := netease.UserPlaylists(uid)
		a.post(func() {
			if err == nil && a.profile != nil && a.profile.UserID == uid {
				a.mine, a.saved = made, saved
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist id, which NetEase
// changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(id int64) {
	delete(a.playlists, id)
	if a.route.page == pagePlaylist && a.route.id == id {
		a.loadPlaylist(id, false)
	}
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *netease.Track) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.naming = nameDialog{open: true, add: tr}
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *netease.Playlist) {
	a.naming = nameDialog{open: true, name: pl.Name, rename: pl.ID}
}

// submitName makes the playlist named, or renames one: at once in the app,
// as NetEase may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if d.rename != 0 {
		id := d.rename
		d.open = false
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(id, name)
		go func() {
			err := renamePlaylist(id, name)
			a.post(func() {
				if err != nil {
					a.setPlaylistName(id, old)
					a.toast = "重命名失败，请稍后再试"
				}
			})
		}()
		return
	}
	d.busy = true
	add := d.add
	go func() {
		pl, err := createPlaylist(name)
		a.post(func() {
			a.naming.busy = false
			if err != nil {
				a.toast = "创建歌单失败，请稍后再试"
				return
			}
			a.naming.open = false
			// Under the liked songs, as NetEase lists the newest.
			at := 0
			if len(a.mine) > 0 && a.mine[0].SpecialType == 5 {
				at = 1
			}
			a.mine = slices.Insert(a.mine, at, *pl)
			pl.Tracks = nil
			a.playlists[pl.ID] = pl
			a.open(route{page: pagePlaylist, id: pl.ID})
			if add != nil {
				a.addTo(pl.ID, add)
			}
		})
	}()
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *netease.Playlist) {
	a.deleting = deleteDialog{open: true, id: pl.ID, name: pl.Name}
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with NetEase, which may refuse:
// it comes back then.
func (a *app) deleteChosen() {
	id := a.deleting.id
	a.deleting.open = false
	i := slices.IndexFunc(a.mine, func(pl netease.Playlist) bool { return pl.ID == id })
	if i < 0 || a.mine[i].SpecialType == 5 {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		} else if a.phone {
			a.phoneTab = pageHome
		}
		a.show(r)
	}
	go func() {
		err := deletePlaylist(id)
		a.post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				a.toast = "删除失败，请稍后再试"
				return
			}
			delete(a.playlists, id)
			a.forgetLocalPlaylist(id)
			a.toast = "已删除歌单"
		})
	}()
}

func (a *app) setPlaylistName(id int64, name string) {
	if pl := a.editable(id); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[id]; pl != nil {
		pl.Name = name
	}
}

// addTo adds tr to the listener's playlist pid; a toast says how it went.
func (a *app) addTo(pid int64, tr *netease.Track) {
	if tr.LocalPath != "" {
		a.addLocalPlaylistTrack(pid, tr)
		return
	}
	id := tr.ID
	go func() {
		err := addToPlaylist(pid, id)
		a.post(func() {
			switch {
			case errors.Is(err, netease.ErrInPlaylist):
				a.toast = "歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = "已添加到歌单"
				a.playlistChanged(pid)
			}
		})
	}()
}

// removeFrom takes tr out of the listener's playlist pid, at once in the
// app and then with NetEase, which may refuse: the song comes back then.
func (a *app) removeFrom(pid int64, tr *netease.Track) {
	if a.sorting.on && a.sorting.pid == pid {
		if a.sorting.sending {
			return
		}
		a.leaveSorting()
	}
	if tr.LocalPath != "" {
		a.removeLocalPlaylistTrack(pid, tr)
		return
	}
	id := tr.ID
	pl := a.playlists[pid]
	var before []netease.Track
	var beforeIDs []int64
	beforeOffset := 0
	var beforeOrder []int64
	hadOrder := false
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t netease.Track) bool { return t.ID == id })
		beforeIDs = playlistOrderIDs(pl)
		beforeOffset = pl.TrackOffset
		if len(pl.TrackIDs) != 0 {
			if at := slices.Index(beforeIDs, id); at >= 0 {
				writePlaylistOrderIDs(pl, slices.Delete(slices.Clone(beforeIDs), at, at+1))
				if at < pl.TrackOffset {
					pl.TrackOffset--
				}
			}
		}
		if order, ok := a.localOrders[pid]; ok {
			beforeOrder = slices.Clone(order)
			hadOrder = true
			_ = a.storeLocalOrder(pid, withoutOrderID(order, id))
		}
	}
	go func() {
		err := removeFromPlaylist(pid, id)
		a.post(func() {
			if err != nil {
				if pl != nil && a.playlists[pid] == pl {
					pl.Tracks = before
					if len(beforeIDs) != 0 {
						writePlaylistOrderIDs(pl, beforeIDs)
						pl.TrackOffset = beforeOffset
					}
					if hadOrder {
						_ = a.storeLocalOrder(pid, beforeOrder)
					}
				}
				a.toast = "移除失败，请稍后再试"
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.profile.UserID)
			}
		})
	}()
}

// playlistItems are the items of a song's menu that put it in the
// listener's playlists, or take it out of pid, the one it is listed in, if
// set.
func (a *app) playlistItems(m *ui.Menu, tr *netease.Track, pid int64) {
	if a.profile == nil {
		return
	}
	m.Separator()
	if a.phone {
		if m.Item("添加到歌单…").Chosen() {
			a.phoneAddTo = &trackSelection{track: *tr, from: pid}
		}
	} else {
		m.Submenu("添加到歌单", func(m *ui.Menu) {
			if m.Item("新建歌单…").Chosen() {
				a.newPlaylist(tr)
			}
			to := a.playlistDestinations(pid)
			if len(to) > 0 {
				m.Separator()
			}
			for _, pl := range to {
				if m.Item(pl.Name).Chosen() {
					a.addTo(pl.ID, tr)
				}
			}
		})
	}
	if a.editable(pid) != nil && m.Item("从歌单中移除").Chosen() {
		a.removeFrom(pid, tr)
	}
}

func (a *app) playlistDestinations(from int64) []*netease.Playlist {
	var to []*netease.Playlist
	for i := range a.mine {
		if pl := &a.mine[i]; pl.SpecialType != 5 && pl.ID != from {
			to = append(to, pl)
		}
	}
	return to
}

func (a *app) playlistDialogWidth(c *ui.Context) float32 {
	if a.phone {
		width, _ := c.Size()
		_, right, _, left := phoneSafeArea(c)
		return min(360, max(0, width-left-right-24))
	}
	return 360
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog(c *ui.Context) {
	p := a.pal
	d := &a.naming
	if a.phone && a.chromeActive && a.chrome != nil {
		if !d.open {
			if a.chromeNativeDialogShown == "playlist-name" {
				a.chromeNativeDialogShown = ""
			}
			return
		}
		if a.chromeNativeDialogShown != "playlist-name" {
			a.chromeNativeDialogShown = "playlist-name"
			title, action := "新建歌单", "创建"
			if d.rename != 0 {
				title, action = "重命名歌单", "保存"
			}
			a.chrome.PresentTextPrompt("playlist-name", title, "", "歌单名称", d.name, action, a.pal.dark || a.nowPlaying)
		}
		return
	}
	ui.DialogBase(c.Key("playlist-name"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(a.playlistDialogWidth(c)).Padding(24).Radius(24).Gap(16).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		if a.phone {
			panel.Material(liquidGlass{Kind: glassSheet})
		} else {
			panel.Background(p.bg).Border(1, p.hairline)
		}
		title, action := "新建歌单", "创建"
		if d.rename != 0 {
			title, action = "重命名歌单", "保存"
		}
		if d.busy {
			action = "正在创建…"
		}
		ui.Text(c, title).FontSize(17).FontWeight(700)
		in := ui.TextInput(c.Key("name"), &d.name).Placeholder("歌单名称").Label("歌单名称").FontSize(15).AutoFocus()
		if a.phone {
			in.MinHeight(44)
		}
		if in.Submitted() {
			a.submitName()
		}
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			cancelBtn := pillButton(c.Key("cancel"), nil, "取消", p.hover.Over(p.bg), p.text)
			if a.phone {
				cancelBtn.Height(44).PaddingX(18)
			}
			if cancelBtn.Clicked() {
				d.open = false
			}
			ok := pillButton(c.Key("ok"), nil, action, p.accent, p.onAccent)
			if a.phone {
				ok.Height(44).PaddingX(18)
			}
			if strings.TrimSpace(d.name) == "" {
				ok.Disabled(true).Opacity(0.5)
			}
			if ok.Clicked() {
				a.submitName()
			}
		})
	})
}

// deletePlaylistDialog asks whether to delete a playlist, which can't be
// undone.
func (a *app) deletePlaylistDialog(c *ui.Context) {
	p := a.pal
	d := &a.deleting
	if a.phone && a.chromeActive && a.chrome != nil {
		if !d.open {
			if a.chromeNativeDialogShown == "playlist-delete" {
				a.chromeNativeDialogShown = ""
			}
			return
		}
		if a.chromeNativeDialogShown != "playlist-delete" {
			a.chromeNativeDialogShown = "playlist-delete"
			a.chrome.PresentConfirm("playlist-delete", "删除歌单", "确定删除歌单“"+d.name+"”吗？删除后无法恢复。", "删除", true, a.pal.dark || a.nowPlaying)
		}
		return
	}
	ui.DialogBase(c.Key("playlist-delete"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(a.playlistDialogWidth(c)).Padding(24).Radius(24).Gap(8).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		if a.phone {
			panel.Material(liquidGlass{Kind: glassSheet})
		} else {
			panel.Background(p.bg).Border(1, p.hairline)
		}
		ui.Text(c, "删除歌单").FontSize(17).FontWeight(700)
		ui.Text(c, "确定删除歌单“"+d.name+"”吗？删除后无法恢复。").FontSize(13.5).TextColor(p.muted).LineHeight(1.45)
		ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
			cancelBtn := pillButton(c.Key("cancel"), nil, "取消", p.hover.Over(p.bg), p.text)
			if a.phone {
				cancelBtn.Height(44).PaddingX(18)
			}
			if cancelBtn.Clicked() {
				d.open = false
			}
			delBtn := pillButton(c.Key("ok"), nil, "删除", p.accent, p.onAccent)
			if a.phone {
				delBtn.Height(44).PaddingX(18)
			}
			if delBtn.Clicked() {
				a.deleteChosen()
			}
		})
	})
}
