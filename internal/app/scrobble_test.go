package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

// recorded is a report the scrobbler sent, for the tests to read.
type recorded struct {
	id     int64
	played time.Duration
}

func newScrobbler(got *[]recorded) *scrobbler {
	s := &scrobbler{}
	s.report = func(id int64, played time.Duration) {
		*got = append(*got, recorded{id, played})
	}
	return s
}

// boundScrobbler records when start and play leave the scrobbler.
func boundScrobbler(started *[]int64, got *[]recorded, closed *int) *scrobbler {
	s := &scrobbler{}
	s.bind = func(tr *netease.Track) playbackBinding {
		id := tr.ID
		return playbackBinding{
			start: func() { *started = append(*started, id) },
			settle: func(played time.Duration) {
				*got = append(*got, recorded{id, played})
			},
			close: func() { *closed = *closed + 1 },
		}
	}
	return s
}

// Regression: startplay was deferred to settlement; it is sent once playback starts, not on pause or resume.
func TestScrobbleStartsOnlyOnPlayback(t *testing.T) {
	var started []int64
	var got []recorded
	closed := 0
	s := boundScrobbler(&started, &got, &closed)
	a, b := &netease.Track{ID: 7, Duration: 200000}, &netease.Track{ID: 8, Duration: 200000}
	s.note(a, 0, false)
	if len(started) != 0 {
		t.Fatal("started a paused song")
	}
	s.note(a, 0, true)
	if len(started) != 1 || started[0] != 7 {
		t.Fatalf("starts before settlement %v", started)
	}
	if len(got) != 0 {
		t.Fatalf("settled when playback started: %v", got)
	}
	s.note(a, 5*time.Second, true)
	s.note(a, 5*time.Second, false)
	s.note(a, 5*time.Second, true)
	s.note(b, 0, true)
	if len(started) != 2 || started[0] != 7 || started[1] != 8 {
		t.Fatalf("starts %v", started)
	}
	if closed != 1 {
		t.Fatalf("closed %d bindings", closed)
	}
}

// Switching tracks after four fifths settles the outgoing play once with its measured duration.
func TestScrobbleSettlesOnTrackChange(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 70000}
	for pos := time.Duration(0); pos <= 60*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	if len(got) != 0 {
		t.Fatalf("reported before the song ended: %v", got)
	}
	s.note(&netease.Track{ID: 8, Duration: 70000}, 0, true)
	if len(got) != 1 || got[0].id != 7 || got[0].played != 60*time.Second {
		t.Fatalf("reported %v", got)
	}
	s.stop()
	if len(got) != 1 {
		t.Fatalf("reported twice: %v", got)
	}
}

// A sub-second playback is not sent as a completed listening event.
func TestScrobbleNeedsEnough(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 200000}
	s.note(tr, 0, true)
	s.note(tr, 500*time.Millisecond, false)
	s.stop()
	if len(got) != 0 {
		t.Fatalf("reported %v", got)
	}
}

// Regression: even a one-second skip used to become playend; under four fifths heard is not a completed play.
func TestScrobbleSkipsPartialPlays(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 100000}
	for pos := time.Duration(0); pos <= 75*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.stop()
	if len(got) != 0 {
		t.Fatalf("reported a partial play: %v", got)
	}
}

// Exactly four fifths of a song heard is enough to settle the play.
func TestScrobbleCountsFourFifths(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 100000}
	for pos := time.Duration(0); pos <= 80*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.stop()
	if len(got) != 1 || got[0].played != 80*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// A seek forward does not inflate the measured listening duration.
func TestScrobbleDoesNotCountASeek(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9}
	var got []recorded
	a.scrob = *newScrobbler(&got)
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 60000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	a.pl.BeforeSeek = a.beforeSeek
	a.pl.Changed = a.noteScrobble
	a.noteScrobble()
	out.Seek(30 * time.Second) // uninterrupted output up to the seek
	a.pl.Seek(41 * time.Second)
	out.Seek(60 * time.Second)
	a.noteScrobble()
	a.scrob.stop()
	if len(got) != 1 || got[0].played != 49*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// Picking a song up where it was left does not count what was heard before.
func TestScrobbleResumesFromWhereItStopped(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 40000}
	s.note(tr, 5*time.Second, false)
	for pos := 5 * time.Second; pos <= 37*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.note(tr, 37*time.Second, true)
	s.stop()
	if len(got) != 1 || got[0].played != 32*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// Half of a short song is still a partial play and is not sent as complete.
func TestScrobbleLeavesAHalfOfAShortSong(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 20000}
	s.note(tr, 0, true)
	s.note(tr, 10*time.Second, true)
	s.stop()
	if len(got) != 0 {
		t.Fatalf("reported %v", got)
	}
}

// A song from the listener's own files or a podcast episode is not a
// NetEase song, and is not reported.
func TestScrobbleLeavesLocalAndPodcastSongs(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	for _, tr := range []*netease.Track{
		{ID: 7, LocalPath: "/tmp/song.mp3", Duration: 200000},
		{ID: 8, ProgramID: 9, Duration: 200000},
		{ID: 0, Duration: 200000},
	} {
		for pos := time.Duration(0); pos <= 60*time.Second; pos += 5 * time.Second {
			s.note(tr, pos, true)
		}
	}
	if len(got) != 0 {
		t.Fatalf("reported %v", got)
	}
}

// The app notes what the player says it plays, and what it has heard of it.
func TestNoteScrobbleFollowsThePlayer(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9, Nickname: "听歌的人"}
	var got []recorded
	a.scrob.report = func(id int64, played time.Duration) {
		got = append(got, recorded{id, played})
	}
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 40000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	out.Seek(5 * time.Second) // where a restored song waits
	a.pl.Attach(out)
	a.noteScrobble()
	if len(got) != 0 {
		t.Fatalf("reported a resumed song at once: %v", got)
	}
	out.Seek(37 * time.Second)
	a.noteScrobble()
	a.scrob.stop()
	if len(got) != 1 || got[0].id != 7 || got[0].played != 32*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// Signed out, nothing plays into a listening history.
func TestScrobbleNeedsALogin(t *testing.T) {
	a := newTestApp()
	var got []recorded
	a.scrob.report = func(id int64, played time.Duration) {
		got = append(got, recorded{id, played})
	}
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	a.noteScrobble()
	out.Seek(200 * time.Second)
	a.noteScrobble()
	a.scrob.stop()
	if len(got) != 0 {
		t.Fatalf("reported %v signed out", got)
	}
}

// Finishing the last song settles it even when no next track is selected.
func TestScrobbleSettlesAtEnd(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 40000}
	for pos := time.Duration(0); pos < 40*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.note(tr, 40*time.Second, false)
	if len(got) != 1 || got[0].played != 40*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// A settled playback uses the account-bound closure from its start.
func TestScrobbleKeepsBoundReporter(t *testing.T) {
	account, got := 1, 0
	s := &scrobbler{bind: func(*netease.Track) playbackBinding {
		owner := account
		return playbackBinding{settle: func(time.Duration) { got = owner }}
	}}
	tr := &netease.Track{ID: 7, Duration: 40000}
	for pos := time.Duration(0); pos <= 32*time.Second; pos += 4 * time.Second {
		s.note(tr, pos, true)
	}
	account = 2
	s.stop()
	if got != 1 {
		t.Fatalf("reported as account %d", got)
	}
}

// Seeking back to zero is still the same playback and must not submit it early.
func TestScrobbleSeekToZeroDoesNotSettle(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 40000}
	s.note(tr, 0, true)
	s.note(tr, 5*time.Second, true)
	s.note(tr, 0, true)
	if len(got) != 0 {
		t.Fatal("seek ended the listening session")
	}
	for pos := 5 * time.Second; pos <= 35*time.Second; pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.stop()
	if len(got) != 1 || got[0].played != 40*time.Second {
		t.Fatalf("reported %v", got)
	}
}

// A pause before backgrounding flushes a qualified listen once and keeps a partial listen resumable.
func TestScrobbleBackgroundWhilePaused(t *testing.T) {
	for _, seconds := range []int{70, 80} {
		a := newTestApp()
		a.phone = true
		a.profile = &netease.Profile{UserID: 9}
		var started []int64
		var got []recorded
		closed := 0
		a.scrob = *boundScrobbler(&started, &got, &closed)
		a.pl.Cue([]netease.Track{{ID: 7, Duration: 100000}})
		out := audio.NewPlayer(&silence{})
		defer out.Close()
		a.pl.Attach(out)
		a.pl.Changed = a.noteScrobble
		a.noteScrobble()
		out.Seek(time.Duration(seconds) * time.Second)
		a.pl.Interrupt()
		if len(got) != 0 {
			t.Fatalf("foreground pause settled %v", got)
		}
		a.phoneSuspended = true
		a.noteScrobble()
		want := 90 * time.Second
		if seconds == 80 {
			want = 80 * time.Second
			if len(got) != 1 {
				t.Fatalf("backgrounding lost the paused listen: %v", got)
			}
		} else if len(got) != 0 {
			t.Fatalf("settled a partial listen: %v", got)
		}
		a.phoneSuspended = false
		a.pl.Attach(out)
		a.noteScrobble()
		out.Seek(90 * time.Second)
		a.endScrobble()
		if len(started) != 1 || len(got) != 1 || got[0].played != want || closed != 1 {
			t.Fatalf("paused at %ds: starts %v, reports %v, closed %d", seconds, started, got, closed)
		}
	}
}

// Regression: loading or skipping before an output exists used to create a recent play.
func TestScrobbleWaitsForAudio(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9}
	var started []int64
	var got []recorded
	closed := 0
	a.scrob = *boundScrobbler(&started, &got, &closed)
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 100000}})
	a.pl.Hold(0)
	a.noteScrobble()
	a.scrob.stop()
	if len(started) != 0 {
		t.Fatalf("reported before audio loaded: %v", started)
	}
}

// Regression: repeated small seeks used to count as listening even with no audio progress.
func TestScrobbleShortSeeks(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9}
	var got []recorded
	a.scrob = *newScrobbler(&got)
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 40000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	a.pl.BeforeSeek = a.beforeSeek
	a.pl.Changed = a.noteScrobble
	a.noteScrobble()
	for i := 1; i <= 4; i++ {
		a.pl.Seek(time.Duration(i) * 8 * time.Second)
	}
	a.scrob.stop()
	if len(got) != 0 {
		t.Fatalf("reported only seeks as listening: %v", got)
	}
}

// Regression: a delayed main-thread callback used to discard continuous playback as a seek.
func TestScrobbleDelayedObservation(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 100000}
	s.note(tr, 0, true)
	s.note(tr, 40*time.Second, true)
	s.note(tr, 85*time.Second, true)
	s.stop()
	if len(got) != 1 || got[0].played != 85*time.Second {
		t.Fatalf("continuous 85s listen reported %v", got)
	}
}

// Regression: settling at the threshold discarded the last fifth of every uninterrupted song.
func TestScrobbleFullDuration(t *testing.T) {
	var got []recorded
	s := newScrobbler(&got)
	tr := &netease.Track{ID: 7, Duration: 200000}
	for pos := time.Duration(0); pos <= tr.Length(); pos += 5 * time.Second {
		s.note(tr, pos, true)
	}
	s.stop()
	if len(got) != 1 || got[0].played != tr.Length() {
		t.Fatalf("full 200s listen reported %v", got)
	}
}

// Regression: revisiting the rank after a play used to reuse the first result until logout.
func TestScrobbleRankRevisit(t *testing.T) {
	old := playRecord
	defer func() { playRecord = old }()
	playRecord = func(int64, bool) ([]netease.PlayRankItem, error) { return nil, nil }
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9}
	a.playRankWeekLoaded, a.playRankAllLoaded = true, true
	a.load(route{page: pageRank})
	if !a.playRankWeekLoading {
		t.Fatal("reopened rank without refreshing this week's count")
	}
}

// Regression: replacing an already ended radio track must not start it again while the output remains attached.
func TestScrobbleRepeatedEnd(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 9}
	var started []int64
	var got []recorded
	closed := 0
	a.scrob = *boundScrobbler(&started, &got, &closed)
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 40000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	a.noteScrobble()
	out.Seek(40 * time.Second)
	a.endScrobble()
	a.endScrobble()
	if len(started) != 1 || len(got) != 1 || got[0].played != 40*time.Second || closed != 1 {
		t.Fatalf("starts %v, reports %v, closed %d", started, got, closed)
	}
}

// Going into the background while music continues should keep counting until the lock-screen pause.
func TestScrobbleBackgroundAudio(t *testing.T) {
	a := newTestApp()
	a.phone = true
	a.profile = &netease.Profile{UserID: 9}
	var started []int64
	var got []recorded
	closed := 0
	a.scrob = *boundScrobbler(&started, &got, &closed)
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 100000}})
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	a.pl.Changed = a.noteScrobble
	a.noteScrobble()
	out.Seek(81 * time.Second)
	a.phoneSuspended = true
	a.noteScrobble()
	if len(got) != 0 {
		t.Fatalf("settled while background audio was still playing: %v", got)
	}
	out.Seek(96 * time.Second)
	a.pl.Interrupt()
	if len(got) != 1 || got[0].played != 96*time.Second {
		t.Fatalf("background pause reported %v", got)
	}
	a.phoneSuspended = false
	a.pl.Attach(out)
	a.noteScrobble()
	out.Seek(100 * time.Second)
	a.endScrobble()
	if len(started) != 1 || len(got) != 1 || closed != 1 {
		t.Fatalf("resume duplicated playback: starts %v, plays %v, closed %d", started, got, closed)
	}
}
