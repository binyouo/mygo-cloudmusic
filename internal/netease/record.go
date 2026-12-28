package netease

import (
	"fmt"
	"strconv"
)

// PlayRankItem is one ranked song in a listener's listening history
// (/api/v1/play/record), carrying its play count and relative score (0..100).
type PlayRankItem struct {
	Track     Track
	PlayCount int
	Score     int
}

type playRecordRow struct {
	PlayCount int   `json:"playCount"`
	Score     int   `json:"score"`
	Song      Track `json:"song"`
}

// PlayRecord returns up to 100 most-played songs for uid: week=true requests
// the last 7 days (type=1), week=false requests all time (type=0).
func PlayRecord(uid int64, week bool) ([]PlayRankItem, error) {
	recordType := "0"
	if week {
		recordType = "1"
	}
	var res struct {
		Code     int             `json:"code"`
		WeekData []playRecordRow `json:"weekData"`
		AllData  []playRecordRow `json:"allData"`
	}
	err := eapiPost("/api/v1/play/record", map[string]any{
		"uid":  strconv.FormatInt(uid, 10),
		"type": recordType,
	}, &res)
	if err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: play record: code %d", res.Code)
	}
	rows := res.AllData
	if week {
		rows = res.WeekData
	}
	if len(rows) > 100 {
		rows = rows[:100]
	}
	return normalizePlayRecordRows(rows, true), nil
}

func normalizePlayRecordRows(rows []playRecordRow, enrich bool) []PlayRankItem {
	items := make([]PlayRankItem, len(rows))
	songs := make([]Track, len(rows))
	for i, r := range rows {
		songs[i] = r.Song
		items[i] = PlayRankItem{
			PlayCount: r.PlayCount,
			Score:     r.Score,
		}
	}
	if enrich && len(songs) > 0 {
		detailPrivileges(songs)
	}
	for i := range items {
		items[i].Track = songs[i]
	}
	return items
}

type cloudTrackEntry struct {
	SongID     int64  `json:"songId"`
	SongName   string `json:"songName"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	SimpleSong Track  `json:"simpleSong"`
}

// CloudTracks returns a page of songs stored in the signed-in listener's
// NetEase Cloud Disk (/api/v1/cloud/get), along with whether more exist.
func CloudTracks(limit, offset int) ([]Track, bool, error) {
	if limit <= 0 {
		limit = 100
	}
	var res struct {
		Code    int               `json:"code"`
		HasMore bool              `json:"hasMore"`
		Data    []cloudTrackEntry `json:"data"`
	}
	err := eapiPost("/api/v1/cloud/get", map[string]any{
		"limit":  limit,
		"offset": offset,
	}, &res)
	if err != nil {
		return nil, false, err
	}
	if res.Code != 200 {
		return nil, false, fmt.Errorf("netease: cloud tracks: code %d", res.Code)
	}
	return normalizeCloudEntries(res.Data), res.HasMore, nil
}

func normalizeCloudEntries(entries []cloudTrackEntry) []Track {
	tracks := make([]Track, 0, len(entries))
	for _, e := range entries {
		tr := e.SimpleSong
		if tr.ID == 0 {
			tr.ID = e.SongID
		}
		if tr.ID == 0 {
			continue
		}
		if tr.Name == "" {
			tr.Name = e.SongName
		}
		if len(tr.Artists) == 0 && e.Artist != "" {
			tr.Artists = []Artist{{Name: e.Artist}}
		}
		if tr.Album.Name == "" && e.Album != "" {
			tr.Album.Name = e.Album
		}
		tracks = append(tracks, tr)
	}
	return tracks
}
