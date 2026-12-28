package app

import (
	"context"
	"log"
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

// NetEase knows a song was played only if the client says so: a stream URL
// leaves nothing in the listener's listening history. So as songs play,
// this starts each playback once and settles qualifying listens at the end.

// Like the reference desktop implementation, skip sub-second/no-play events.
// This is a client policy, not a documented NetEase ingestion guarantee.
const scrobbleMin = time.Second

// playbackBinding owns the ordered network reports of one playback. start
// goes when the song starts. settle sends the final duration of a qualifying
// listen. close releases the binding whether or not the playback counted.
type playbackBinding struct {
	start  func()
	settle func(time.Duration)
	close  func()
}

// scrobbler follows the song playing and how much of it has been heard,
// and settles it when it gives way to another or the app quits.
type scrobbler struct {
	report  func(id int64, played time.Duration)
	bind    func(t *netease.Track) playbackBinding
	binding playbackBinding

	id      int64
	length  time.Duration
	heard   time.Duration // accumulated across pauses and seeks
	last    time.Duration // position at the previous observation
	play    bool          // position advanced by playback since the last observation
	sent    bool          // this playback was handed off, not confirmed ingested
	started bool          // the playback has an account-bound reporter
}

// note follows what plays now: t, at pos, playing or not, and reports the
// song it leaves behind.
func (s *scrobbler) note(t *netease.Track, pos time.Duration, playing bool) {
	if !scrobbled(t) {
		s.stop()
		return
	}
	if t.ID != s.id {
		// Repeats have an explicit player boundary; a seek to zero is not one.
		s.stop()
		s.id, s.length = t.ID, t.Length()
	}
	if playing && !s.started {
		s.started = true
		if s.bind != nil {
			s.binding = s.bind(t)
			if s.binding.start != nil {
				s.binding.start()
			}
		}
	}
	// Seeks explicitly break the interval. Slow callbacks and background
	// playback can span any distance without losing time actually heard.
	if s.play {
		s.heard += max(0, pos-s.last)
	}
	s.last, s.play = pos, playing
	// Crossing 80% qualifies a listen. Sending then would permanently
	// truncate the time of every song that continues to play.
	if !playing && s.length > 0 && pos >= s.length {
		s.stop()
	}
}

// scrobbled reports whether t is a song NetEase may be told about: one of
// its own, not a local file and not a podcast episode.
func scrobbled(t *netease.Track) bool {
	return t != nil && t.ID > 0 && t.ProgramID == 0 && t.LocalPath == ""
}

// counted reports whether the heard part is a completed listen. NetEase's
// desktop client does not count every skipped second as a finished play;
// the reference implementation waits for about four fifths of the song.
func (s *scrobbler) counted(played time.Duration) bool {
	if played < scrobbleMin {
		return false
	}
	if s.length <= 0 {
		return true
	}
	return played*5 >= s.length*4
}

// reportIfEnough reports the song once it has been heard enough.
func (s *scrobbler) reportIfEnough() {
	if s.sent || s.id == 0 {
		return
	}
	played := s.heard
	if !s.counted(played) {
		return
	}
	s.sent = true
	if s.length > 0 && played > s.length {
		played = s.length
	}
	if s.binding.settle != nil {
		s.binding.settle(played)
	} else if s.report != nil {
		s.report(s.id, played)
	}
}

// stop settles the song followed, reporting it if it was heard enough.
func (s *scrobbler) stop() {
	binding := s.binding
	s.reportIfEnough()
	*s = scrobbler{report: s.report, bind: s.bind}
	if binding.close != nil {
		binding.close()
	}
}

// noteScrobble notes what plays now, if someone is signed in whose
// listening history may be told.
func (a *app) noteScrobble() {
	if a.quitting {
		return
	}
	if a.profile == nil {
		a.scrob.stop()
		a.scrobbleUser = 0
		return
	}
	if a.scrobbleUser != a.profile.UserID {
		a.scrob.stop()
		a.scrobbleUser = a.profile.UserID
	}
	// Playing is the requested state, even for an unavailable track
	// about to be skipped. Only a loaded output can start a listen.
	if !a.pl.Ready() {
		a.scrob.stop()
		return
	}
	a.scrob.note(a.pl.Current(), a.pl.Position(), a.pl.Playing() && !a.pl.Loading())
	// iOS reports suspend on entry to the background, even while audio
	// continues. A pause there may be the last chance to send the play.
	if a.phoneSuspended && !a.pl.Playing() {
		a.scrob.reportIfEnough()
	}
}

// endScrobble closes only an existing listen. A radio can call Ended again
// when its next batch arrives, with the previous output still attached.
func (a *app) endScrobble() {
	if a.scrob.started {
		a.noteScrobble()
	}
	a.scrob.stop()
}

// beforeSeek counts the audio up to the jump. Changed supplies the new
// baseline, including when a second seek replaces one still fading out.
func (a *app) beforeSeek() {
	a.noteScrobble()
	a.scrob.play = false
}

type playbackEvent struct {
	action string
	send   func(context.Context) error
}

// bindPlayback captures the account when the song starts. Its channel keeps
// _plv before _pld even when a short song finishes before the first
// response returns; network failures never block audio playback.
func (a *app) bindPlayback(t *netease.Track) playbackBinding {
	id := t.ID
	reporter := netease.NewPlaybackReporter(id, t.Length())
	events := make(chan playbackEvent, 3) // all there are, so none blocks
	var closeOnce sync.Once
	a.scrobbleWork.Add(1)
	go func() {
		defer a.scrobbleWork.Done()
		for event := range events {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := event.send(ctx)
			cancel()
			if err != nil {
				// Do not log URLs, cookies or raw server bodies. A lost response can
				// mean the server accepted it, so do not blindly replay this play.
				log.Printf("listening history: %s song=%d: %s; not confirmed", event.action, id, netease.PlaybackFailure(err))
			}
		}
	}()
	enqueue := func(action string, send func(context.Context) error) {
		events <- playbackEvent{action: action, send: send}
	}
	return playbackBinding{
		start: func() {
			enqueue("_plv", reporter.Start)
			enqueue("device name", reporter.NameDevice)
		},
		settle: func(played time.Duration) {
			enqueue("_pld", func(ctx context.Context) error { return reporter.Play(ctx, played) })
		},
		close: func() { closeOnce.Do(func() { close(events) }) },
	}
}
