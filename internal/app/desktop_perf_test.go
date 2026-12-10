package app

import (
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

func desktopRecorder(view func(*ui.Context)) *ui.Recorder {
	return ui.NewRecorder(view, ui.RecorderOptions{
		Width:     2880,
		Height:    1800,
		Scale:     2,
		FrameRate: 120,
	})
}

func sampleBilingualLyrics(n int) []lyrics.Line {
	lines := make([]lyrics.Line, n)
	for i := range lines {
		at := time.Duration(i) * 3 * time.Second
		text := fmt.Sprintf("These are all the things we remembered from night %d", i)
		l := lyrics.Line{
			At:          at,
			End:         at + 2500*time.Millisecond,
			Text:        text,
			Translation: fmt.Sprintf("这是第 %d 个夜晚留在记忆里的事", i),
		}
		l.Words = lyrics.SpreadWords(text, l.At, l.End)
		lines[i] = l
	}
	return lines
}

func sampleCharts(n int) []netease.Playlist {
	charts := make([]netease.Playlist, n)
	for i := range charts {
		charts[i] = netease.Playlist{
			ID:         int64(i + 1),
			Name:       fmt.Sprintf("榜单 %d", i),
			UpdateFreq: "每日更新",
			PlayCount:  float64((i + 1) * 123456),
			Preview: []netease.ChartLine{
				{First: fmt.Sprintf("流行歌曲 %d", i), Second: "歌手甲"},
				{First: fmt.Sprintf("最新单曲 %d", i), Second: "歌手乙"},
				{First: fmt.Sprintf("经典金曲 %d", i), Second: "歌手丙"},
			},
		}
	}
	return charts
}

func samplePlaylists(base int64, n int) []netease.Playlist {
	out := make([]netease.Playlist, n)
	for i := range out {
		out[i] = netease.Playlist{
			ID:         base + int64(i),
			Name:       fmt.Sprintf("我的精选歌单 %03d", i),
			PlayCount:  float64((i + 1) * 54321),
			TrackCount: 40 + i%100,
		}
	}
	return out
}

func sampleTracks(n int) []netease.Track {
	out := make([]netease.Track, n)
	for i := range out {
		out[i] = netease.Track{
			ID:       int64(i + 1),
			Name:     fmt.Sprintf("歌曲名称 %04d", i),
			Duration: 215000,
			Artists:  []netease.Artist{{ID: int64(1000 + i%50), Name: fmt.Sprintf("歌手 %02d", i%50)}},
			Album:    netease.Album{ID: int64(2000 + i%50), Name: fmt.Sprintf("专辑 %02d", i%50)},
		}
	}
	return out
}

func BenchmarkDesktopSidebar300Playlists(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.mine = samplePlaylists(1000, 200)
	a.saved = samplePlaylists(2000, 100)
	a.route = route{page: pageLocal}
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		s := r.Frame(at)
		_ = len(s.Ops)
	}
}

func BenchmarkDesktopHomeSteady(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.featured = samplePlaylists(100, 30)
	a.recPlaylists = samplePlaylists(500, 16)
	a.charts = sampleCharts(70)
	a.daily = sampleTracks(30)
	a.route = route{page: pageHome}
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopChartsSteady(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.charts = sampleCharts(70)
	a.route = route{page: pageCharts}
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopPlaylist10kSteady(b *testing.B) {
	a, _ := playlistSearchApp(10000)
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopLyricsOpen(b *testing.B) {
	lines := sampleBilingualLyrics(140)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.LyricsBlur = true
		a.nowPlaying, a.npPane = true, paneLyrics
		a.npT = 1
		a.pl.Cue([]netease.Track{{ID: 31, Name: "测试曲目", LocalPath: "/test/song.mp3", Duration: 420000}})
		a.pl.SetLyrics(lines)
		a.pl.Hold(140 * time.Second)
		r := desktopRecorder(a.view)
		b.StartTimer()
		r.Frame(0)
		r.Frame(16 * time.Millisecond)
		b.StopTimer()
		r.Close()
	}
}

func BenchmarkDesktopLyricsSteady(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsBlur = true
	a.nowPlaying, a.npPane = true, paneLyrics
	a.npT = 1
	a.pl.Cue([]netease.Track{{ID: 31, Name: "测试曲目", LocalPath: "/test/song.mp3", Duration: 420000}})
	a.pl.SetLyrics(sampleBilingualLyrics(140))
	a.pl.Hold(141 * time.Second)
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(2 * time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 3 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		a.pl.Hold(141*time.Second + (at-3*time.Second)%time.Second)
		r.Frame(at)
	}
}

func BenchmarkDesktopLyricsKaraokeSecond(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsBlur = true
	a.settings.Smoke = false
	a.settings.MotionArtwork = false
	a.nowPlaying, a.npPane = true, paneLyrics
	a.npT = 1
	a.pl.Cue([]netease.Track{{ID: 31, Name: "测试曲目", LocalPath: "/test/song.mp3", Duration: 420000}})
	a.pl.SetLyrics(sampleBilingualLyrics(140))
	a.pl.Hold(141 * time.Second)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.view(c)
	}, 1440, 900)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	totalBuilds := 0
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		builds = 0
		for i := range 30 {
			a.pl.Hold(141*time.Second + time.Duration(i)*time.Second/30)
			tt.Advance(time.Second / 30)
		}
		totalBuilds += builds
	}
	b.ReportMetric(float64(totalBuilds)/float64(b.N), "builds/sec")
}

func BenchmarkDesktopLyricsLineGlide(b *testing.B) {
	lines := sampleBilingualLyrics(140)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsBlur = true
	a.settings.Smoke = false
	a.settings.MotionArtwork = false
	a.nowPlaying, a.npPane = true, paneLyrics
	a.npT = 1
	a.pl.Cue([]netease.Track{{ID: 31, Name: "测试曲目", LocalPath: "/test/song.mp3", Duration: 420000}})
	a.pl.SetLyrics(lines)
	a.pl.Hold(120 * time.Second)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.view(c)
	}, 1440, 900)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	totalBuilds := 0
	step := 0
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		step = (step + 1) % 30
		a.pl.Hold(time.Duration(120+step*3)*time.Second + 100*time.Millisecond)
		builds = 0
		for range 30 {
			tt.Advance(time.Second / 60)
		}
		totalBuilds += builds
	}
	b.ReportMetric(float64(totalBuilds)/float64(b.N), "builds/glide")
}

func BenchmarkDesktopStage(b *testing.B) {
	lines := sampleBilingualLyrics(40)
	for _, style := range stageStyles {
		name := style.id
		if name == "" {
			name = "classic"
		}
		b.Run(name, func(b *testing.B) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.StageStyle = style.id
			a.settings.StageSparks = true
			a.nowPlaying, a.npPane = true, paneStage
			a.npT = 1
			a.pl.Cue([]netease.Track{{ID: 31, Name: "测试曲目", LocalPath: "/test/song.mp3", Duration: 420000}})
			a.pl.SetLyrics(lines)
			a.pl.Hold(15*time.Second + 400*time.Millisecond)
			r := desktopRecorder(a.view)
			defer r.Close()
			r.Frame(0)
			r.Frame(time.Second)
			b.ReportAllocs()
			b.ResetTimer()
			var at time.Duration = 2 * time.Second
			for b.Loop() {
				at += 16 * time.Millisecond
				a.pl.Hold(15*time.Second + 400*time.Millisecond + (at-2*time.Second)%time.Second)
				r.Frame(at)
			}
		})
	}
}

func BenchmarkDesktopWall500(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.nowPlaying, a.npPane = true, paneWall
	a.npT = 1
	a.pl.Cue(sampleTracks(500))
	a.pl.Hold(15 * time.Second)
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopComments200(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.nowPlaying, a.npPane = true, paneComments
	a.npT = 1
	tr := netease.Track{ID: 31, Name: "测试曲目", Duration: 420000}
	a.pl.Cue([]netease.Track{tr})
	cs := &commentState{track: tr.ID, thread: tr.Thread(), loaded: true, total: 200}
	for i := range 15 {
		cm := netease.Comment{
			ID: int64(i + 1), Content: fmt.Sprintf("这是一条精彩评论内容第 %d 条，旋律太好听了！", i), LikedCount: 1000 - i*10, Time: time.Now().UnixMilli() - int64(i)*60000,
		}
		cm.User.ID, cm.User.Nickname = int64(i+1), fmt.Sprintf("热评用户 %d", i)
		cs.hot = append(cs.hot, cm)
	}
	for i := range 185 {
		cm := netease.Comment{
			ID: int64(1000 + i), Content: fmt.Sprintf("最新评论第 %d 条，桌面端性能测试。", i), LikedCount: i % 50, Time: time.Now().UnixMilli() - int64(i)*60000,
		}
		cm.User.ID, cm.User.Nickname = int64(1000+i), fmt.Sprintf("评论用户 %d", i)
		cs.latest = append(cs.latest, cm)
	}
	a.comments = cs
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopCaptions500(b *testing.B) {
	prev := systemCaptions
	systemCaptions = true
	defer func() { systemCaptions = prev }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Captions = true
	a.nowPlaying, a.npPane = true, paneCaptions
	a.npT = 1
	tr := netease.Track{ID: 31, ProgramID: 99, Name: "测试播客", Duration: 1800000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.Hold(600 * time.Second)
	a.captions.program = 99
	a.captions.lines = sampleBilingualLyrics(500)
	r := desktopRecorder(a.view)
	defer r.Close()
	r.Frame(0)
	r.Frame(time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	var at time.Duration = 2 * time.Second
	for b.Loop() {
		at += 16 * time.Millisecond
		r.Frame(at)
	}
}

func BenchmarkDesktopArtworkBackdrop(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	for y := range 600 {
		for x := range 600 {
			img.SetRGBA(x, y, color.RGBA{uint8((x * 255) / 600), uint8((y * 255) / 600), uint8(((x + y) * 127) / 600), 255})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = dominantColor(img)
		_ = albumPalette(img)
		_ = blurImage(img)
	}
}

// Playback within a sung line on desktop updates the karaoke wipe without rebuilding the whole view.
func TestDesktopKaraokePaintsWithoutRebuild(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Smoke = false
	a.settings.MotionArtwork = false
	a.nowPlaying, a.npPane = true, paneLyrics
	a.npT = 1
	a.pl.Cue([]netease.Track{{ID: 7, Name: "歌曲", LocalPath: "/test/song.mp3", Duration: 120000}})
	line := lyrics.Line{At: time.Second, End: 20 * time.Second, Text: "A long line with words still being sung"}
	line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
	a.pl.SetLyrics([]lyrics.Line{line})
	a.pl.Hold(4 * time.Second)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.view(c)
	}, 1200, 800)
	tt.Advance(2 * time.Second)
	builds = 0
	for i := range 18 {
		a.pl.Hold(4*time.Second + time.Duration(i)*time.Second/30)
		tt.Advance(time.Second / 30)
	}
	if builds > 1 {
		t.Fatalf("desktop karaoke rebuilt the whole view %d times during one sung line", builds)
	}
}

// A new lyric line on desktop glides into place via poses without rebuilding the view every frame.
func TestDesktopLyricGlideFrameBudget(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Smoke = false
	a.settings.MotionArtwork = false
	a.nowPlaying, a.npPane = true, paneLyrics
	a.npT = 1
	a.pl.Cue([]netease.Track{{ID: 7, Name: "歌曲", LocalPath: "/test/song.mp3", Duration: 120000}})
	var lrc string
	for i := range 12 {
		at := time.Duration(i) * 3 * time.Second
		lrc += fmt.Sprintf("[%02d:%02d.00]line %d of the song\n", int(at/time.Minute), int(at/time.Second)%60, i)
	}
	a.pl.SetLyrics(lyrics.Build(lrc, "", ""))
	a.pl.Hold(8*time.Second + 900*time.Millisecond)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.view(c)
	}, 1200, 800)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	a.pl.Hold(9*time.Second + 100*time.Millisecond)
	builds = 0
	for range 30 {
		tt.Advance(time.Second / 60)
	}
	if builds > 4 {
		t.Fatalf("desktop lyric line change rebuilt the view %d times in 500ms", builds)
	}
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	first, ok := tt.Find("line 3 of the song")
	if !ok {
		t.Fatal("the active line is not on screen")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	second, ok := tt.Find("line 3 of the song")
	if !ok {
		t.Fatal("the active line is not on screen")
	}
	if dy := second.Y - first.Y; dy < -1 || dy > 1 {
		t.Fatalf("the active line still moves after the glide: %v", dy)
	}
}

// A desktop sidebar with 300 playlists virtualizes its rows so off-screen playlists are not built.
func TestDesktopSidebar300PlaylistsVirtual(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.mine = samplePlaylists(1000, 200)
	a.saved = samplePlaylists(2000, 100)
	a.route = route{page: pageLocal}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("我的精选歌单 000"); !ok {
		t.Fatal("the first sidebar playlist does not show")
	}
	if _, ok := tt.Find("我的精选歌单 180"); ok {
		t.Fatal("an off-screen sidebar playlist was built")
	}
}

// A desktop comments pane with 200 comments virtualizes its rows so off-screen comments are not built.
func TestDesktopComments200Virtual(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.nowPlaying, a.npPane = true, paneComments
	a.npT = 1
	tr := netease.Track{ID: 31, Name: "测试曲目", Duration: 420000}
	a.pl.Cue([]netease.Track{tr})
	cs := &commentState{track: tr.ID, thread: tr.Thread(), loaded: true, total: 200}
	for i := range 200 {
		cm := netease.Comment{
			ID: int64(1000 + i), Content: fmt.Sprintf("最新评论第 %03d 条", i), Time: time.Now().UnixMilli(),
		}
		cm.User.ID, cm.User.Nickname = int64(1000+i), fmt.Sprintf("评论用户 %03d", i)
		cs.latest = append(cs.latest, cm)
	}
	a.comments = cs
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("最新评论第 000 条"); !ok {
		t.Fatal("the first comment does not show")
	}
	if _, ok := tt.Find("最新评论第 180 条"); ok {
		t.Fatal("an off-screen comment was built")
	}
}
