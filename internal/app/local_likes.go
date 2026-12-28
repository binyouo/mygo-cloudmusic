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

// Local songs the listener hearts are kept here. They show in the liked
// songs playlist with the songs liked on NetEase.

func localLikesPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "local-likes.json"), nil
}

func readLocalLikes(path string) ([]int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ids []int64
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil, err
	}
	return ids, nil
}

func saveLocalLikes(path string, ids []int64) error {
	data, err := json.Marshal(ids)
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

func (a *app) loadLocalLikes() {
	path, err := localLikesPath()
	if err != nil {
		return
	}
	ids, err := readLocalLikes(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		if a.localError == "" {
			a.localError = "本地红心读取失败：" + err.Error()
		}
		return
	}
	a.localLikes = ids
}

func (a *app) localLiked(id int64) bool {
	return slices.Contains(a.localLikes, id)
}

// toggleLocalLike hearts or unhearts a local song, keeping the choice here
// and updating the liked songs playlist if it is loaded.
func (a *app) toggleLocalLike(tr *netease.Track) {
	if tr == nil || tr.LocalPath == "" {
		return
	}
	path, err := localLikesPath()
	if err != nil {
		a.toast = "操作失败，请稍后再试"
		return
	}
	before := slices.Clone(a.localLikes)
	if at := slices.Index(a.localLikes, tr.ID); at >= 0 {
		a.localLikes = slices.Delete(slices.Clone(a.localLikes), at, at+1)
	} else {
		a.localLikes = append(slices.Clone(a.localLikes), tr.ID)
	}
	if err := saveLocalLikes(path, a.localLikes); err != nil {
		a.localLikes = before
		a.toast = "操作失败，请稍后再试"
		return
	}
	if pid := a.likedPlaylist(); pid != 0 {
		if order, ok := a.localOrders[pid]; ok {
			next := withoutOrderID(order, tr.ID)
			if a.localLiked(tr.ID) {
				next = insertLocalOrderID(order, tr.ID)
			}
			if err := a.storeLocalOrder(pid, next); err != nil {
				a.localLikes = before
				_ = saveLocalLikes(path, a.localLikes)
				a.toast = "操作失败，请稍后再试"
				return
			}
		}
		if pl := a.playlists[pid]; pl != nil {
			a.mergeLocalPlaylistTracks(pl)
			a.invalidatePlaylistFilter()
		}
	}
}
