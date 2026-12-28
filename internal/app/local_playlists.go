package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// Local songs added to the listener's NetEase playlists are kept here, by
// playlist and local track ID: NetEase does not know the local songs.

func localPlaylistsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "local-playlists.json"), nil
}

func readLocalPlaylists(path string) (map[int64][]int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lists map[int64][]int64
	if err := json.Unmarshal(data, &lists); err != nil {
		return nil, err
	}
	if lists == nil {
		lists = map[int64][]int64{}
	}
	return lists, nil
}

func saveLocalPlaylists(path string, lists map[int64][]int64) error {
	data, err := json.Marshal(lists)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".part", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

func localOrdersPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "local-playlist-orders.json"), nil
}

func readLocalOrders(path string) (map[int64][]int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var orders map[int64][]int64
	if err := json.Unmarshal(data, &orders); err != nil {
		return nil, err
	}
	if orders == nil {
		orders = map[int64][]int64{}
	}
	return orders, nil
}

func saveLocalOrders(path string, orders map[int64][]int64) error {
	data, err := json.Marshal(orders)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".part", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

// loadLocalOrders reads the full order of playlists that contain local songs.
func (a *app) loadLocalOrders() {
	path, err := localOrdersPath()
	if err != nil {
		return
	}
	orders, err := readLocalOrders(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		if a.localError == "" {
			a.localError = "本地歌单顺序读取失败：" + err.Error()
		}
		return
	}
	a.localOrders = orders
}

// storeLocalOrder keeps the full order of playlist pid when it has local
// songs, and forgets it once no local song remains there.
func (a *app) storeLocalOrder(pid int64, ids []int64) error {
	ids = slices.Clone(ids)
	hasLocal := slices.ContainsFunc(ids, func(id int64) bool { return id < 0 })
	before, had := a.localOrders[pid]
	restore := func() {
		if had {
			a.localOrders[pid] = before
		} else {
			delete(a.localOrders, pid)
		}
	}
	if !hasLocal {
		if !had {
			return nil
		}
		delete(a.localOrders, pid)
	} else {
		if a.localOrders == nil {
			a.localOrders = map[int64][]int64{}
		}
		a.localOrders[pid] = ids
	}
	path, err := localOrdersPath()
	if err != nil {
		restore()
		return err
	}
	if err := saveLocalOrders(path, a.localOrders); err != nil {
		restore()
		return err
	}
	return nil
}

func insertLocalOrderID(order []int64, id int64) []int64 {
	at := 0
	for i, existing := range order {
		if existing < 0 {
			at = i + 1
		}
	}
	return slices.Insert(slices.Clone(order), at, id)
}

func withoutOrderID(order []int64, id int64) []int64 {
	return slices.DeleteFunc(slices.Clone(order), func(existing int64) bool { return existing == id })
}

// loadLocalPlaylists reads which local songs were put in which playlists.
func (a *app) loadLocalPlaylists() {
	a.loadLocalOrders()
	path, err := localPlaylistsPath()
	if err != nil {
		return
	}
	lists, err := readLocalPlaylists(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		if a.localError == "" {
			a.localError = "本地歌单读取失败：" + err.Error()
		}
		return
	}
	a.localPlaylists = lists
}

// localPlaylistTracks returns the local library tracks in playlist pid, in
// the order they were added, skipping songs no longer in the library.
func (a *app) localPlaylistTracks(pid int64) []netease.Track {
	ids := a.localPlaylists[pid]
	if pid != 0 && pid == a.likedPlaylist() && len(a.localLikes) > 0 {
		ids = append(slices.Clone(a.localLikes), ids...)
	}
	if len(ids) == 0 || len(a.localTracks) == 0 {
		return nil
	}
	byID := make(map[int64]netease.Track, len(a.localTracks))
	for _, tr := range a.localTracks {
		byID[tr.ID] = tr
	}
	out := make([]netease.Track, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		if tr, ok := byID[id]; ok {
			out = append(out, tr)
			seen[id] = true
		}
	}
	return out
}

func (a *app) localPlaylistCount(pid int64) int {
	return len(a.localPlaylistTracks(pid))
}

// playlistTrackCount is how many songs playlist pl lists: NetEase's, and
// the local songs added here.
func (a *app) playlistTrackCount(pl *netease.Playlist) int {
	if pl == nil {
		return 0
	}
	n := pl.TrackCount
	if m := len(pl.TrackIDs); m > n {
		n = m
	}
	if n <= 0 {
		for _, tr := range pl.Tracks {
			if tr.LocalPath == "" {
				n++
			}
		}
	}
	return n + a.localPlaylistCount(pl.ID)
}

// mergeLocalPlaylistTracks puts the playlist's local songs with its
// NetEase songs, keeping the saved full order when there is one, or
// putting local songs first so songs loaded later append after the queue's
// prefix.
func (a *app) mergeLocalPlaylistTracks(pl *netease.Playlist) {
	if pl == nil {
		return
	}
	remote := make([]netease.Track, 0, len(pl.Tracks))
	for _, tr := range pl.Tracks {
		if tr.LocalPath == "" {
			remote = append(remote, tr)
		}
	}
	local := a.localPlaylistTracks(pl.ID)
	if len(local) == 0 {
		pl.Tracks = remote
		return
	}
	saved := a.localOrders[pl.ID]
	if len(saved) == 0 {
		pl.Tracks = append(local, remote...)
		return
	}
	byID := make(map[int64]netease.Track, len(remote)+len(local))
	for _, tr := range remote {
		byID[tr.ID] = tr
	}
	for _, tr := range local {
		byID[tr.ID] = tr
	}
	ordered := make([]netease.Track, 0, len(byID))
	seen := make(map[int64]bool, len(byID))
	for _, id := range saved {
		if tr, ok := byID[id]; ok && !seen[id] {
			ordered = append(ordered, tr)
			seen[id] = true
		}
	}
	var missingLocal, missingRemote []netease.Track
	for _, tr := range local {
		if !seen[tr.ID] {
			missingLocal = append(missingLocal, tr)
		}
	}
	for _, tr := range remote {
		if !seen[tr.ID] {
			missingRemote = append(missingRemote, tr)
		}
	}
	if len(missingLocal) == 0 && len(missingRemote) == 0 {
		pl.Tracks = ordered
		return
	}
	merged := make([]netease.Track, 0, len(byID))
	merged = append(merged, missingLocal...)
	merged = append(merged, missingRemote...)
	merged = append(merged, ordered...)
	pl.Tracks = merged
}

func (a *app) syncLocalPlaylists() {
	for _, pl := range a.playlists {
		a.mergeLocalPlaylistTracks(pl)
	}
	a.invalidatePlaylistFilter()
}

func playlistHasLocalTracks(pl *netease.Playlist) bool {
	if pl == nil {
		return false
	}
	for _, tr := range pl.Tracks {
		if tr.LocalPath != "" {
			return true
		}
	}
	return false
}

// addLocalPlaylistTrack puts a local song into one of the listener's
// playlists, keeping the change here.
func (a *app) addLocalPlaylistTrack(pid int64, tr *netease.Track) {
	if tr == nil || tr.LocalPath == "" {
		return
	}
	if slices.Contains(a.localPlaylists[pid], tr.ID) {
		a.toast = "歌曲已在歌单中"
		return
	}
	path, err := localPlaylistsPath()
	if err != nil {
		a.toast = "添加失败，请稍后再试"
		return
	}
	if a.localPlaylists == nil {
		a.localPlaylists = map[int64][]int64{}
	}
	before := slices.Clone(a.localPlaylists[pid])
	a.localPlaylists[pid] = append(a.localPlaylists[pid], tr.ID)
	if err := saveLocalPlaylists(path, a.localPlaylists); err != nil {
		if len(before) == 0 {
			delete(a.localPlaylists, pid)
		} else {
			a.localPlaylists[pid] = before
		}
		a.toast = "添加失败，请稍后再试"
		return
	}
	if order, ok := a.localOrders[pid]; ok {
		if err := a.storeLocalOrder(pid, insertLocalOrderID(order, tr.ID)); err != nil {
			if len(before) == 0 {
				delete(a.localPlaylists, pid)
			} else {
				a.localPlaylists[pid] = before
			}
			_ = saveLocalPlaylists(path, a.localPlaylists)
			a.toast = "添加失败，请稍后再试"
			return
		}
	}
	if pl := a.playlists[pid]; pl != nil {
		a.mergeLocalPlaylistTracks(pl)
		a.invalidatePlaylistFilter()
	}
	a.toast = "已添加到歌单"
}

// removeLocalPlaylistTrack takes a local song out of playlist pid, keeping
// the change here.
func (a *app) removeLocalPlaylistTrack(pid int64, tr *netease.Track) {
	if tr == nil || tr.LocalPath == "" {
		return
	}
	ids := a.localPlaylists[pid]
	at := slices.Index(ids, tr.ID)
	if at < 0 {
		return
	}
	path, err := localPlaylistsPath()
	if err != nil {
		a.toast = "移除失败，请稍后再试"
		return
	}
	before := slices.Clone(ids)
	ids = slices.Delete(slices.Clone(ids), at, at+1)
	if len(ids) == 0 {
		delete(a.localPlaylists, pid)
	} else {
		a.localPlaylists[pid] = ids
	}
	if err := saveLocalPlaylists(path, a.localPlaylists); err != nil {
		a.localPlaylists[pid] = before
		a.toast = "移除失败，请稍后再试"
		return
	}
	if order, ok := a.localOrders[pid]; ok {
		if err := a.storeLocalOrder(pid, withoutOrderID(order, tr.ID)); err != nil {
			a.localPlaylists[pid] = before
			_ = saveLocalPlaylists(path, a.localPlaylists)
			a.toast = "移除失败，请稍后再试"
			return
		}
	}
	if pl := a.playlists[pid]; pl != nil {
		a.mergeLocalPlaylistTracks(pl)
		a.invalidatePlaylistFilter()
	}
	a.toast = "已从歌单中移除"
}

// removeLocalTrackFromPlaylists drops a song leaving the local library
// from every playlist it was added to.
func (a *app) removeLocalTrackFromPlaylists(id int64) {
	if at := slices.Index(a.localLikes, id); at >= 0 {
		a.localLikes = slices.Delete(slices.Clone(a.localLikes), at, at+1)
		if path, err := localLikesPath(); err == nil {
			_ = saveLocalLikes(path, a.localLikes)
		}
	}
	changed := false
	for pid, ids := range a.localPlaylists {
		at := slices.Index(ids, id)
		if at < 0 {
			continue
		}
		ids = slices.Delete(slices.Clone(ids), at, at+1)
		if len(ids) == 0 {
			delete(a.localPlaylists, pid)
		} else {
			a.localPlaylists[pid] = ids
		}
		changed = true
	}
	if changed {
		if path, err := localPlaylistsPath(); err == nil {
			_ = saveLocalPlaylists(path, a.localPlaylists)
		}
	}
	ordersChanged := false
	for pid, order := range a.localOrders {
		if !slices.Contains(order, id) {
			continue
		}
		next := withoutOrderID(order, id)
		if !slices.ContainsFunc(next, func(existing int64) bool { return existing < 0 }) {
			delete(a.localOrders, pid)
		} else {
			a.localOrders[pid] = next
		}
		ordersChanged = true
	}
	if ordersChanged {
		if path, err := localOrdersPath(); err == nil {
			_ = saveLocalOrders(path, a.localOrders)
		}
	}
}

// forgetLocalPlaylist drops a deleted playlist's local songs and order.
func (a *app) forgetLocalPlaylist(id int64) {
	_, hadLocal := a.localPlaylists[id]
	_, hadOrder := a.localOrders[id]
	if !hadLocal && !hadOrder {
		return
	}
	if hadLocal {
		delete(a.localPlaylists, id)
		if path, err := localPlaylistsPath(); err == nil {
			_ = saveLocalPlaylists(path, a.localPlaylists)
		}
	}
	if hadOrder {
		delete(a.localOrders, id)
		if path, err := localOrdersPath(); err == nil {
			_ = saveLocalOrders(path, a.localOrders)
		}
	}
}
