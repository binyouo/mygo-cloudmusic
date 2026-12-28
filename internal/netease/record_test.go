package netease

import (
	"encoding/json"
	"testing"
)

// Listening rank rows preserve song metadata, play counts, and scores cleanly.
func TestNormalizePlayRecordRows(t *testing.T) {
	raw := `[{"playCount":42,"score":100,"song":{"id":101,"name":"Snooze","ar":[{"id":1,"name":"SZA"}],"al":{"id":2,"name":"SOS","picUrl":"https://p.example/1.jpg"},"dt":201000}}]`
	var rows []playRecordRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("unmarshal play record rows: %v", err)
	}
	got := normalizePlayRecordRows(rows, false)
	if len(got) != 1 || got[0].PlayCount != 42 || got[0].Score != 100 || got[0].Track.ID != 101 || got[0].Track.Name != "Snooze" || got[0].Track.ArtistNames() != "SZA" {
		t.Fatalf("unexpected play rank item: %+v", got)
	}
}

// Cloud disk entries fall back to top-level song metadata when simpleSong omits fields.
func TestNormalizeCloudEntries(t *testing.T) {
	raw := `[
		{"songId":501,"songName":"本地上传Demo","artist":"独立音乐人","album":"未发行","simpleSong":{"id":0}},
		{"songId":502,"songName":"覆盖名","artist":"忽略","album":"忽略","simpleSong":{"id":502,"name":"晴天","ar":[{"id":1,"name":"周杰伦"}],"al":{"id":2,"name":"叶惠美"}}}
	]`
	var entries []cloudTrackEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		t.Fatalf("unmarshal cloud entries: %v", err)
	}
	got := normalizeCloudEntries(entries)
	if len(got) != 2 {
		t.Fatalf("expected 2 cloud tracks, got %d", len(got))
	}
	if got[0].ID != 501 || got[0].Name != "本地上传Demo" || got[0].ArtistNames() != "独立音乐人" || got[0].Album.Name != "未发行" {
		t.Fatalf("fallback cloud entry mismatch: %+v", got[0])
	}
	if got[1].ID != 502 || got[1].Name != "晴天" || got[1].ArtistNames() != "周杰伦" || got[1].Album.Name != "叶惠美" {
		t.Fatalf("populated cloud entry mismatch: %+v", got[1])
	}
}
