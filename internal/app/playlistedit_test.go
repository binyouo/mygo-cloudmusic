package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// editTestApp is signed in, with liked songs, two playlists of their own
// and one saved, and shows their playlist 10.
func editTestApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.mine = []netease.Playlist{
		{ID: 5, Name: "小明喜欢的音乐", SpecialType: 5},
		{ID: 10, Name: "通勤"},
		{ID: 11, Name: "睡前"},
	}
	a.saved = []netease.Playlist{{ID: 20, Name: "飙升榜"}}
	a.playlists[10] = &netease.Playlist{ID: 10, Name: "通勤", Tracks: []netease.Track{
		{ID: 1, Name: "一张相片", Artists: []netease.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: 2, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, id: 10}
	return a
}

// Choosing one of the listener's playlists from a song's menu adds the
// song to it, and the menu offers neither the liked songs nor the
// playlist the song is listed in.
func TestAddSongToPlaylist(t *testing.T) {
	type add struct{ pid, song int64 }
	calls := make(chan add, 1)
	addToPlaylist = func(pid int64, songs ...int64) error { calls <- add{pid, songs[0]}; return nil }
	defer func() { addToPlaylist = netease.AddToPlaylist }()

	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到歌单", "通勤"); err == nil {
		t.Error("offered to add the song to the playlist it is in")
	}
	if err := tt.ChooseMenuItem("添加到歌单", "小明喜欢的音乐"); err == nil {
		t.Error("offered to add the song to the liked songs")
	}
	if err := tt.ChooseMenuItem("添加到歌单", "睡前"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if got := <-calls; got != (add{11, 2}) {
		t.Errorf("added %+v, want song 2 to playlist 11", got)
	}
}

// Removing a song from the listener's playlist takes its row away at once,
// and asks NetEase to take it out.
func TestRemoveSongFromPlaylist(t *testing.T) {
	type del struct{ pid, song int64 }
	calls := make(chan del, 1)
	removeFromPlaylist = func(pid int64, songs ...int64) error { calls <- del{pid, songs[0]}; return nil }
	defer func() { removeFromPlaylist = netease.RemoveFromPlaylist }()

	a := editTestApp()
	// Playing the id: the queue keeps the song.
	a.pl.Cue(a.playlists[10].Tracks)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("从歌单中移除"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if got := <-calls; got != (del{10, 2}) {
		t.Errorf("removed %+v, want song 2 from playlist 10", got)
	}
	if _, ok := tt.Find("宝船"); ok {
		t.Error("the song's row is still listed")
	}
	if q := a.pl.Queue(); len(q) != 2 || q[1].ID != 2 {
		t.Errorf("removing the song changed the queue playing: %v", q)
	}
}

// A playlist the listener saved, not made, offers no removing.
func TestNoRemovingFromSavedPlaylist(t *testing.T) {
	a := editTestApp()
	a.playlists[20] = &netease.Playlist{ID: 20, Name: "飙升榜", Tracks: a.playlists[10].Tracks}
	a.route = route{page: pagePlaylist, id: 20}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("从歌单中移除"); err == nil {
		t.Error("offered to remove a song from a saved playlist")
	}
}

// The sidebar's plus asks for a name, and Enter makes the playlist so
// named.
func TestCreatePlaylist(t *testing.T) {
	names := make(chan string, 1)
	createPlaylist = func(name string) (*netease.Playlist, error) {
		names <- name
		return &netease.Playlist{ID: 12, Name: name}, nil
	}
	defer func() { createPlaylist = netease.CreatePlaylist }()

	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Type("  周末  ")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := <-names; got != "周末" {
		t.Errorf("made a playlist named %q, want 周末", got)
	}
}

// Choosing 新建歌单… from a song's menu makes the playlist, then adds the
// song to it.
func TestCreatePlaylistForSong(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到歌单", "新建歌单…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if !a.naming.open || a.naming.add == nil || a.naming.add.ID != 2 {
		t.Fatalf("the dialog is %+v, want it open to add song 2", a.naming)
	}
}

// Renaming a playlist from the sidebar's menu shows its new name at once,
// and asks NetEase to rename it.
func TestRenamePlaylist(t *testing.T) {
	type rename struct {
		id   int64
		name string
	}
	calls := make(chan rename, 1)
	renamePlaylist = func(id int64, name string) error { calls <- rename{id, name}; return nil }
	defer func() { renamePlaylist = netease.RenamePlaylist }()

	a := editTestApp()
	a.route = route{page: pageHome}
	a.homeLoading = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("睡前"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("重命名…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("助眠")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := <-calls; got != (rename{11, "助眠"}) {
		t.Errorf("renamed %+v, want playlist 11 to 助眠", got)
	}
	if a.mine[2].Name != "助眠" {
		t.Errorf("the sidebar names it %q", a.mine[2].Name)
	}
	if _, ok := tt.Find("助眠"); !ok {
		t.Error("the new name does not show")
	}
}

// The liked songs can't be renamed: they offer no menu.
func TestNoRenamingLikedSongs(t *testing.T) {
	a := editTestApp()
	a.route = route{page: pageHome}
	a.homeLoading = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClick("小明喜欢的音乐")
	if err := tt.ChooseMenuItem("重命名…"); err == nil {
		t.Error("offered to rename the liked songs")
	}
}

// Deleting the playlist shown, once confirmed, takes it from the sidebar
// and goes back to the page before, with no way forward to it.
func TestDeletePlaylist(t *testing.T) {
	ids := make(chan int64, 1)
	deletePlaylist = func(id int64) error { ids <- id; return nil }
	defer func() { deletePlaylist = netease.DeletePlaylist }()

	a := editTestApp()
	a.homeLoading = true
	a.route = route{page: pageCharts}
	a.open(route{page: pagePlaylist, id: 10})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除歌单…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	select {
	case <-ids:
		t.Fatal("deleted before it was confirmed")
	default:
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := <-ids; got != 10 {
		t.Errorf("deleted playlist %d, want 10", got)
	}
	if a.editable(10) != nil {
		t.Error("the sidebar still lists it")
	}
	if a.route.page != pageCharts || len(a.history) != 0 || len(a.forward) != 0 {
		t.Errorf("on %+v, history %v, forward %v; want the charts with nowhere to go", a.route, a.history, a.forward)
	}
}

// Cancelling the confirmation deletes nothing.
func TestCancelDeletingPlaylist(t *testing.T) {
	deletePlaylist = func(int64) error { t.Error("deleted the playlist"); return nil }
	defer func() { deletePlaylist = netease.DeletePlaylist }()

	a := editTestApp()
	a.route = route{page: pageHome}
	a.homeLoading = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("睡前"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除歌单…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.editable(11) == nil {
		t.Error("the playlist left the sidebar")
	}
}

// With NM_FRAMES set, saves the listener's playlist with its sidebar, and
// the dialogs that name and delete playlists, to look at.
func TestPlaylistEditFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	save := func(name string) {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		defer f.Close()
		png.Encode(f, tt.Image())
	}
	for _, dark := range []bool{false, true} {
		suffix := "-light"
		if dark {
			suffix = "-dark"
		}
		tt.SetDark(dark)
		save("playlist" + suffix)
		a.newPlaylist(nil)
		save("create" + suffix)
		a.naming.open = false
		a.startRename(a.editable(11))
		save("rename" + suffix)
		a.naming.open = false
		a.confirmDelete(a.editable(11))
		save("delete" + suffix)
		a.deleting.open = false
	}
}

func orderedPlaylistTestApp() *app {
	a := editTestApp()
	pl := a.playlists[10]
	pl.Tracks = []netease.Track{
		{ID: 1, Name: "一张相片", Artists: []netease.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: 2, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
		{ID: 3, Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}}, Duration: 269000},
	}
	for _, id := range []int64{1, 2, 3} {
		pl.TrackIDs = append(pl.TrackIDs, struct {
			ID int64 `json:"id"`
		}{id})
	}
	pl.TrackOffset = len(pl.TrackIDs)
	return a
}

func testTrackIDs(tracks []netease.Track) []int64 {
	ids := make([]int64, len(tracks))
	for i, tr := range tracks {
		ids[i] = tr.ID
	}
	return ids
}

func testPlaylistIDs(pl *netease.Playlist) []int64 {
	ids := make([]int64, len(pl.TrackIDs))
	for i, tr := range pl.TrackIDs {
		ids[i] = tr.ID
	}
	return ids
}

func dragPlaylistRow(tt *ui.Tester, from, to ui.Rect) {
	x, y := from.X+from.W/2, from.Y+from.H/2
	tx, ty := to.X+to.W/2, to.Y+to.H
	tt.Press(x, y)
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.Move(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.Release(tx, ty)
	tt.Frame()
}

// Choosing 排序, choosing a song, dragging it and cancelling puts the order
// back and writes nothing, until Done confirms it.
func TestSortSelectDragCancel(t *testing.T) {
	wrote := false
	updatePlaylistOrder = func(int64, ...int64) error { wrote = true; return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	if a.ls().Reorder != nil {
		t.Error("the list reorders before a song is chosen")
	}
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("songs after the drop: %v", got)
	}
	if wrote {
		t.Error("a drop wrote to NetEase before Done")
	}
	if err := tt.Click("取消排序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("songs after Cancel: %v", got)
	}
	if got := testPlaylistIDs(pl); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("track IDs after Cancel: %v", got)
	}
	if a.sorting.on {
		t.Error("the sort session survives Cancel")
	}
}

// Done sends the final order once, leaves the sort session and keeps the
// playing queue as it was.
func TestSortConfirmSendsOnce(t *testing.T) {
	calls := make(chan []int64, 2)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- slices.Clone(ids)
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	a.pl.Cue(slices.Clone(pl.Tracks))
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	select {
	case got := <-calls:
		t.Fatalf("wrote %v before Done", got)
	default:
	}
	if err := tt.Click("完成排序"); err != nil {
		t.Fatal(err)
	}
	got := wait(t, calls, "the confirmed order")
	if !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("sent %v, want 1,3,2", got)
	}
	// post drops without a window in tests; answer the order here.
	answerSort(t, a, nil)
	if a.sorting.on {
		t.Error("the sort session survives Done")
	}
	if a.toast != "顺序已保存" {
		t.Errorf("toast %q, want 顺序已保存", a.toast)
	}
	tt.Frame()
	if _, ok := tt.Find("取消排序"); ok {
		t.Error("Cancel remains after Done confirmed the order")
	}
	if q := testTrackIDs(a.pl.Queue()); !slices.Equal(q, []int64{1, 2, 3}) {
		t.Errorf("the playing queue changed: %v", q)
	}
	select {
	case second := <-calls:
		t.Fatalf("Done wrote again: %v", second)
	default:
	}
}

// A failed Done keeps the draft on screen so the listener can retry or
// cancel it back to the order the session began with.
func TestSortConfirmFailureKeepsDraft(t *testing.T) {
	asked := make(chan struct{}, 1)
	updatePlaylistOrder = func(int64, ...int64) error {
		asked <- struct{}{}
		return errors.New("offline")
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	if err := tt.Click("完成排序"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "the failed order")
	answerSort(t, a, errors.New("offline"))
	if !a.sorting.on || a.sorting.sending {
		t.Fatalf("sorting %v, sending %v; want the draft still open", a.sorting.on, a.sorting.sending)
	}
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("the failed write lost the draft: %v", got)
	}
	if a.toast != "排序失败，请稍后再试" {
		t.Errorf("toast %q", a.toast)
	}
	tt.Frame()
	if err := tt.Click("取消排序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("Cancel after the failure restored %v", got)
	}
}

// 置底 moves the chosen song after every other one, and Done sends that.
func TestSortMoveChosenToEnd(t *testing.T) {
	calls := make(chan []int64, 1)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- slices.Clone(ids)
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	if err := tt.Click("置底"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("songs after 置底: %v", got)
	}
	if err := tt.Click("完成排序"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, calls, "the confirmed order"); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Errorf("sent %v, want 1,3,2", got)
	}
}

// Leaving the playlist puts the draft back without writing.
func TestSortLeavingPageRestores(t *testing.T) {
	wrote := false
	updatePlaylistOrder = func(int64, ...int64) error { wrote = true; return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	a.open(route{page: pageHome})
	if a.sorting.on {
		t.Error("the sort session follows the page")
	}
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("leaving the page kept the draft: %v", got)
	}
	if wrote {
		t.Error("leaving the page wrote an order")
	}
}

// A second finger cancels the drag but keeps the chosen song and the
// session, so the next tap still selects rather than plays.
func TestSortSecondFingerKeepsSelection(t *testing.T) {
	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	x, y := second.X+second.W/2, second.Y+second.H/2
	tx, ty := third.X+third.W/2, third.Y+third.H-2
	tt.FingerDown(x, y)
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.FingerMove(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.Frame()
	tt.FingerCancel()
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("a canceled drag reordered the playlist: %v", got)
	}
	if !a.sorting.on || a.sorting.track != 2 {
		t.Fatalf("after the cancel: sorting %v, track %d", a.sorting.on, a.sorting.track)
	}
	if err := tt.Click("晴天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.sorting.track != 3 {
		t.Fatalf("the next tap chose %d, want song 3", a.sorting.track)
	}
}

// The desktop header has the same entry, and only a chosen song drags.
func TestDesktopSortEntry(t *testing.T) {
	calls := make(chan []int64, 1)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- slices.Clone(ids)
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	enterSort(t, a, tt)
	chooseSortSong(t, a, tt, "宝船")
	second, _ := tt.Find("宝船")
	third, _ := tt.Find("晴天")
	dragPlaylistRow(tt, second, third)
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("songs after the desktop drop: %v", got)
	}
	if err := tt.Click("完成排序"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, calls, "the desktop order"); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Errorf("sent %v, want 1,3,2", got)
	}
}

// answerSort answers the confirmation in flight, as a window's post would.
func answerSort(t *testing.T, a *app, err error) {
	t.Helper()
	s := a.sorting
	if !s.on {
		t.Fatal("no sort session to answer")
	}
	pl := a.playlists[s.pid]
	commit := playlistSortCommit{pid: s.pid, ids: playlistOrderIDs(pl), profile: a.profile, pl: pl}
	a.sortingAnswered(commit, err)
}

func enterSort(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	if a.phone {
		pl := a.playlists[a.route.id]
		if pl == nil {
			t.Fatalf("missing playlist %d", a.route.id)
		}
		tapPhone(t, tt, "歌单操作："+pl.Name)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("排序歌单"); err != nil {
		t.Fatalf("no 排序 button: %v", err)
	}
	tt.Frame()
	if !a.sorting.on || a.sorting.pid != 10 {
		t.Fatalf("sorting %v for %d, want playlist 10", a.sorting.on, a.sorting.pid)
	}
}

func chooseSortSong(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("no %q row: %v", name, err)
	}
	tt.Frame()
	if a.sorting.track == 0 {
		t.Fatalf("choosing %q left no song chosen", name)
	}
	if a.ls().Reorder == nil {
		t.Fatal("the chosen row cannot reorder")
	}
}

// Reordering visible songs keeps unavailable songs at their place in the full ID order sent to NetEase.
func TestPlaylistReorderKeepsUnavailableSongs(t *testing.T) {
	pl := &netease.Playlist{ID: 10, Tracks: []netease.Track{{ID: 1}, {ID: 3}, {ID: 4}}}
	for _, id := range []int64{1, 2, 3, 4} {
		pl.TrackIDs = append(pl.TrackIDs, struct {
			ID int64 `json:"id"`
		}{id})
	}
	pl.TrackOffset = 4
	_, after, ok := playlistOrderMove(pl, 1, 3)
	if !ok {
		t.Fatal("the move was refused")
	}
	if !slices.Equal(after.ids, []int64{1, 2, 4, 3}) {
		t.Errorf("full IDs %v, want the missing song 2 left before 4", after.ids)
	}
	if got := testTrackIDs(after.tracks); !slices.Equal(got, []int64{1, 4, 3}) {
		t.Errorf("visible songs %v, want 1,4,3", got)
	}
}

// Removing a song also removes its full-order ID, so a later reorder cannot bring it back.
func TestRemoveSongUpdatesFullPlaylistOrder(t *testing.T) {
	removeFromPlaylist = func(pid int64, songs ...int64) error { return nil }
	defer func() { removeFromPlaylist = netease.RemoveFromPlaylist }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	a.removeFrom(10, &pl.Tracks[1])
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3}) {
		t.Fatalf("songs after removal: %v", got)
	}
	if got := testPlaylistIDs(pl); !slices.Equal(got, []int64{1, 3}) {
		t.Fatalf("track IDs after removal: %v", got)
	}
	if pl.TrackOffset != 2 {
		t.Fatalf("resolved prefix %d, want 2", pl.TrackOffset)
	}
}

// A filtered playlist offers no session, since its visible rows are not the
// real order.
func TestFilteredPlaylistDoesNotSort(t *testing.T) {
	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	pl.Tracks[0].Album.Name = "共同"
	pl.Tracks[1].Album.Name = "共同"
	a.playlistFilter.query = "共同"
	if a.canSortPlaylist(pl) {
		t.Error("a filtered playlist offers sorting")
	}
	a.startSorting(10)
	if a.sorting.on {
		t.Error("a filtered playlist began a session")
	}
	if a.canReorderPlaylist(pl, a.playlistFilter.rows(pl)) {
		t.Error("a filtered playlist reorders")
	}
}

// Reordering is limited to fully loaded, unfiltered playlists the listener owns, including liked songs; saved playlists are fixed.
func TestPlaylistReorderGuards(t *testing.T) {
	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	if !a.canReorderPlaylist(pl, nil) {
		t.Fatal("own full playlist cannot reorder")
	}
	if a.canReorderPlaylist(pl, []int{0, 1}) {
		t.Error("filtered playlist can reorder")
	}
	partial := *pl
	partial.TrackOffset = 1
	if a.canReorderPlaylist(&partial, nil) {
		t.Error("partly loaded playlist can reorder")
	}
	saved := *pl
	saved.ID = 20
	if a.canReorderPlaylist(&saved, nil) {
		t.Error("saved playlist can reorder")
	}
	liked := *pl
	liked.ID = 5
	if !a.canReorderPlaylist(&liked, nil) {
		t.Error("liked songs cannot reorder")
	}
}

// Dragging a song in the listener's own playlist reorders it at once, sends the whole order to NetEase, and leaves the playing queue alone.
func TestDragReorderPlaylistSong(t *testing.T) {
	type update struct {
		pid int64
		ids []int64
	}
	calls := make(chan update, 1)
	updatePlaylistOrder = func(pid int64, ids ...int64) error {
		calls <- update{pid, slices.Clone(ids)}
		return nil
	}
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	a.pl.Cue(slices.Clone(pl.Tracks))
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second song row")
	}
	third, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no third song row")
	}
	dragPlaylistRow(tt, second, third)
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("songs after the drop: %v", got)
	}
	if got := testPlaylistIDs(pl); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("track IDs after the drop: %v", got)
	}
	if got := <-calls; got.pid != 10 || !slices.Equal(got.ids, []int64{1, 3, 2}) {
		t.Errorf("sent %+v, want playlist 10 in order 1,3,2", got)
	}
	if got := testTrackIDs(a.pl.Queue()); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("the playing queue changed: %v", got)
	}
}

// Reordering visible songs keeps unavailable songs at their place in the full ID order sent to NetEase.

// Dragging a song upward puts it before the row whose top half it is released over.
func TestDragReorderPlaylistSongUpward(t *testing.T) {
	calls := make(chan []int64, 1)
	updatePlaylistOrder = func(pid int64, ids ...int64) error { calls <- slices.Clone(ids); return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	first, ok := tt.Find("一张相片")
	if !ok {
		t.Fatal("no first song row")
	}
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second song row")
	}
	x, y := second.X+second.W/2, second.Y+second.H/2
	tx, ty := first.X+first.W/2, first.Y+2
	tt.Press(x, y)
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.Move(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.Release(tx, ty)
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{2, 1, 3}) {
		t.Fatalf("songs after dragging upward: %v", got)
	}
	if got := <-calls; !slices.Equal(got, []int64{2, 1, 3}) {
		t.Errorf("sent %v, want 2,1,3", got)
	}
}

// Holding a phone row still, then dragging it, reorders the playlist without turning the first move into scrolling.

// Rapid drops coalesce into one later write, and only the newest failing snapshot rolls back to the newest confirmed order.
func TestPlaylistReorderCoalescesContinuousDrags(t *testing.T) {
	calls := make(chan []int64, 2)
	updatePlaylistOrder = func(pid int64, ids ...int64) error { calls <- slices.Clone(ids); return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	a.reorderPlaylist(10, 1, 0) // 宝船 first: 2,1,3.
	if got := <-calls; !slices.Equal(got, []int64{2, 1, 3}) {
		t.Fatalf("first write %v", got)
	}
	a.reorderPlaylist(10, 2, 0) // Then 晴天 first: 3,2,1.
	select {
	case got := <-calls:
		t.Fatalf("the older write still ran when a newer order %v was pending", got)
	default:
	}
	w := a.orderingPl[10]
	if w == nil || !w.running {
		t.Fatal("the first order write is not running")
	}
	a.playlistReorderAnswered(playlistOrderCommit{writer: w, sent: w.sent}, nil)
	if got := <-calls; !slices.Equal(got, []int64{3, 2, 1}) {
		t.Fatalf("coalesced write %v, want 3,2,1", got)
	}
	a.playlistReorderAnswered(playlistOrderCommit{writer: w, sent: w.sent}, errors.New("offline"))
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{2, 1, 3}) {
		t.Fatalf("after the newest write failed, songs %v, want the confirmed 2,1,3", got)
	}
	if got := testPlaylistIDs(pl); !slices.Equal(got, []int64{2, 1, 3}) {
		t.Fatalf("after the newest write failed, IDs %v, want the confirmed 2,1,3", got)
	}
}

// An older write's failure does not roll back a newer drop; the newer order is written instead.

// An older write's failure does not roll back a newer drop; the newer order is written instead.
func TestPlaylistReorderOlderFailureKeepsNewerDrop(t *testing.T) {
	calls := make(chan []int64, 2)
	updatePlaylistOrder = func(pid int64, ids ...int64) error { calls <- slices.Clone(ids); return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	a.reorderPlaylist(10, 1, 0) // 宝船 first: 2,1,3.
	<-calls
	a.reorderPlaylist(10, 2, 0) // Then 晴天 first: 3,2,1.
	w := a.orderingPl[10]
	a.playlistReorderAnswered(playlistOrderCommit{writer: w, sent: w.sent}, errors.New("offline"))
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{3, 2, 1}) {
		t.Fatalf("the older failure rolled back to %v", got)
	}
	if got := <-calls; !slices.Equal(got, []int64{3, 2, 1}) {
		t.Fatalf("the newer order sent %v, want 3,2,1", got)
	}
	if a.toast == "排序失败，请稍后再试" {
		t.Error("the older failure reported failure while the newer write could still succeed")
	}
}

// Reordering is limited to fully loaded, unfiltered playlists the listener owns; liked songs and saved playlists are fixed.

// A failed order write puts the songs and the full IDs back as they were.
func TestPlaylistReorderFailureRollsBack(t *testing.T) {
	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	before, after, ok := playlistOrderMove(pl, 1, 0)
	if !ok {
		t.Fatal("the move was refused")
	}
	applyPlaylistOrder(pl, after)
	w := &playlistOrderWriter{pid: 10, pl: pl, profile: a.profile, base: before}
	a.orderingPl = map[int64]*playlistOrderWriter{10: w}
	a.playlistReorderAnswered(playlistOrderCommit{writer: w, sent: after}, errors.New("offline"))
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("songs after rollback: %v", got)
	}
	if got := testPlaylistIDs(pl); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("track IDs after rollback: %v", got)
	}
	if a.toast != "排序失败，请稍后再试" {
		t.Errorf("toast %q", a.toast)
	}
}

// Removing a song also removes its full-order ID, so a later reorder cannot bring it back.

// Songs do not drag while a search filters the playlist, where the visible rows are not the real order.
func TestFilteredPlaylistDoesNotReorder(t *testing.T) {
	called := false
	updatePlaylistOrder = func(pid int64, ids ...int64) error { called = true; return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	pl := a.playlists[10]
	pl.Tracks[0].Album.Name = "共同"
	pl.Tracks[1].Album.Name = "共同"
	a.playlistFilter.query = "共同"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	first, ok := tt.Find("一张相片")
	if !ok {
		t.Fatal("no first filtered row")
	}
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second filtered row")
	}
	dragPlaylistRow(tt, first, second)
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("filtered drag changed the songs: %v", got)
	}
	if called {
		t.Error("filtered drag wrote an order")
	}
}

// Dragging a song upward puts it before the row whose top half it is released over.

// Holding a phone row still, then dragging it, reorders the playlist without turning the first move into scrolling.
func TestPhoneLongPressDragReordersPlaylist(t *testing.T) {
	calls := make(chan []int64, 1)
	updatePlaylistOrder = func(pid int64, ids ...int64) error { calls <- slices.Clone(ids); return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second song row")
	}
	third, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no third song row")
	}
	x, y := second.X+second.W/2, second.Y+second.H/2
	tx, ty := third.X+third.W/2, third.Y+third.H-2
	tt.FingerDown(x, y)
	tt.Advance(850 * time.Millisecond)
	tt.Frame()
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.FingerMove(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.FingerUp(tx, ty)
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 3, 2}) {
		t.Fatalf("songs after the phone drag: %v", got)
	}
	if got := <-calls; !slices.Equal(got, []int64{1, 3, 2}) {
		t.Errorf("sent %v, want 1,3,2", got)
	}
}

// A second finger cancels a phone reorder, as iOS does when a pinch begins: the
// drag goes with the first finger and the playlist still answers taps.

// A second finger cancels a phone reorder, as iOS does when a pinch begins: the
// drag goes with the first finger and the playlist still answers taps.
func TestCanceledPhoneReorderLeavesPlaylistUsable(t *testing.T) {
	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second song row")
	}
	third, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no third song row")
	}
	x, y := second.X+second.W/2, second.Y+second.H/2
	tx, ty := third.X+third.W/2, third.Y+third.H-2
	tt.FingerDown(x, y)
	tt.Advance(850 * time.Millisecond)
	tt.Frame()
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.FingerMove(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.Frame()
	tt.FingerCancel()
	tt.Frame()
	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("a canceled drag reordered the playlist: %v", got)
	}
	first, ok := tt.Find("一张相片")
	if !ok {
		t.Fatal("no first song row")
	}
	tt.FingerDown(first.X+first.W/2, first.Y+first.H/2)
	tt.FingerUp(first.X+first.W/2, first.Y+first.H/2)
	tt.Frame()
	if got := a.pl.Current(); got == nil || got.ID != 1 {
		t.Fatalf("a tap after the canceled drag played %+v, want song 1", got)
	}
}

// Holding the playlist top header or pausing briefly (< 800ms) on a song row
// must never start a playlist reorder drag on phone.
func TestPhonePlaylistHeaderAndShortHoldDoNotDrag(t *testing.T) {
	calls := 0
	updatePlaylistOrder = func(pid int64, ids ...int64) error { calls++; return nil }
	defer func() { updatePlaylistOrder = netease.UpdatePlaylistOrder }()

	a := orderedPlaylistTestApp()
	a.phone = true
	pl := a.playlists[10]
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	// Row 0 (the blurred playlist header) must be rejected by ReorderFrom.
	if fn := a.ls().ReorderFrom; fn == nil || fn(0) {
		t.Fatalf("expected ReorderFrom(0) to forbid dragging playlist header")
	}
	// Long-pressing the playlist header and dragging downward must not reorder.
	tt.FingerDown(195, 110)
	tt.Advance(1000 * time.Millisecond)
	tt.Frame()
	tt.FingerMove(195, 360)
	tt.FingerUp(195, 360)
	tt.Frame()

	// Pausing briefly (550ms < 800ms) on a song row and dragging must scroll, not reorder.
	second, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no second song row")
	}
	third, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no third song row")
	}
	x, y := second.X+second.W/2, second.Y+second.H/2
	tx, ty := third.X+third.W/2, third.Y+third.H-2
	tt.FingerDown(x, y)
	tt.Advance(550 * time.Millisecond)
	tt.Frame()
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.FingerMove(x+(tx-x)*f, y+(ty-y)*f)
	}
	tt.FingerUp(tx, ty)
	tt.Frame()

	if got := testTrackIDs(pl.Tracks); !slices.Equal(got, []int64{1, 2, 3}) || calls != 0 {
		t.Fatalf("short hold or header drag reordered playlist: got=%v calls=%d", got, calls)
	}
}

// Rapid drops coalesce into one later write, and only the newest failing snapshot rolls back to the newest confirmed order.
