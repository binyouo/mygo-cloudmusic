package netease

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// The listener's private messages (私信), which is where NetEase delivers
// the pushes of the artists they follow: a new song or album arrives as a
// message from the artist's own account, or an official one's, with a
// card of the release. The website reads them through the weapi.

// Conversation is a thread of private messages: the account at the other
// end, its last message and how many of them are unread.
type Conversation struct {
	Peer       User
	Last       MessageContent
	LastTime   int64 // Unix milliseconds
	LastFromMe bool  // the listener sent its last message
	Unread     int
}

// ChatMessage is one message of a conversation.
type ChatMessage struct {
	ID      int64 `json:"id"`
	FromMe  bool  `json:"-"`
	Time    int64 `json:"time"` // Unix milliseconds
	From    User  `json:"fromUser"`
	To      User  `json:"toUser"`
	Content MessageContent
}

// MessageContent is what a message's "msg" JSON says: text, and maybe a
// card of what it shares or pushes, which opens a page or plays.
type MessageContent struct {
	Text       string // the message's own words
	Title      string // a card's caption: 新专辑, 新歌, 歌单 and the like
	Name       string // the shared song, album, playlist, artist, mv or program's name
	Sub        string // a card's second line, often its artist
	Pic        string // a card's cover
	AlbumID    int64  // the page a card opens, if it has one
	PlaylistID int64
	ArtistID   int64
	SongID     int64 // a shared song, which plays on tap
	SongName   string
	ProgramID  int64  // a podcast's episode
	RadioID    int64  // the podcast it's of
	MVID       int64  // a video the app can't play
	Link       string // an orpheus:// or music.163.com link, unhandled
}

// msgJSON is the raw shape of a message's content string, as the weapi
// sends it: loosely, across every message kind.
type msgJSON struct {
	Msg   string `json:"msg"`
	Type  int    `json:"type"`
	Title string `json:"title"`
	Sub   string `json:"subTitle"`
	Pic   string `json:"picUrl"`
	Cover string `json:"coverPic"`
	Link  string `json:"promotionUrl"`
	Song  *struct {
		legacyTrack
		Ar     []Artist `json:"ar"`
		Al     Album    `json:"al"`
		PicURL string   `json:"picUrl"`
	} `json:"song"`
	Album *struct {
		AlbumProfile
		Artist Artist `json:"artist"`
	} `json:"album"`
	Playlist *Playlist      `json:"playlist"`
	Artist   *ArtistProfile `json:"artist"`
	MV       *struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		ImgURL string `json:"imgurl"`
	} `json:"mv"`
	Program *struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		CoverURL string `json:"coverUrl"`
		Radio    struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"radio"`
	} `json:"program"`
}

// msgMap reads a message's content string as a JSON object, tolerantly:
// a quoted copy of the object parses as well as the object itself.
func msgMap(s string) (map[string]any, bool) {
	s = strings.TrimSpace(s)
	for range 2 {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) == nil {
			return m, true
		}
		var un string
		if json.Unmarshal([]byte(s), &un) != nil {
			return nil, false
		}
		s = un
	}
	return nil, false
}

func msgStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// decodeMessage reads a message's content string: the card fields it
// names, wherever they sit, over NetEase's numbered kinds.
func decodeMessage(s string) MessageContent {
	m, ok := msgMap(s)
	if !ok {
		// Some senders write plain text, unquoted.
		return MessageContent{Text: strings.TrimSpace(s)}
	}
	return decodeMap(m, 0)
}

func decodeMap(m map[string]any, depth int) MessageContent {
	c := MessageContent{
		Text:  msgStr(m, "msg", "text"),
		Title: msgStr(m, "title"),
		Name:  msgStr(m, "name"),
		Sub:   msgStr(m, "subTitle", "sub", "subtitle"),
		Link:  msgStr(m, "promotionUrl", "url", "webUrl", "linkUrl"),
		Pic:   msgStr(m, "picUrl", "pic", "coverPic", "coverUrl"),
	}
	// The "msg" of a shared card is itself the card's JSON object, as a
	// string or nested: the caption sits outside it.
	if depth < 2 {
		if inner, isMap := m["msg"].(map[string]any); isMap {
			c.merge(decodeMap(inner, depth+1))
		} else if innerMap, isJSON := msgMap(c.Text); isJSON {
			inner := decodeMap(innerMap, depth+1)
			c.merge(inner)
			// The JSON body is the card, not words to print.
			c.Text = inner.Text
		}
	}
	var j msgJSON
	raw, _ := json.Marshal(m)
	json.Unmarshal(raw, &j)
	switch {
	case j.Song != nil && j.Song.ID > 0:
		t := j.Song.track()
		if len(t.Artists) == 0 {
			t.Artists = j.Song.Ar
		}
		if t.Album.ID == 0 && j.Song.Al.ID != 0 {
			t.Album = j.Song.Al
		}
		if t.Album.PicURL == "" {
			t.Album.PicURL = j.Song.Al.PicURL
		}
		c.SongID, c.SongName = t.ID, t.Name
		if t.Name != "" {
			c.Name = t.Name
		}
		if pic := firstNonEmpty(j.Song.PicURL, t.Album.PicURL); pic != "" {
			c.Pic = pic
		}
		if c.Sub == "" {
			c.Sub = t.ArtistNames()
		}
		if c.Title == "" {
			c.Title = "单曲"
		}
	case j.Album != nil && j.Album.ID > 0:
		c.AlbumID = j.Album.ID
		if j.Album.Name != "" {
			c.Name = j.Album.Name
		}
		if j.Album.PicURL != "" {
			c.Pic = j.Album.PicURL
		}
		if c.Sub == "" {
			c.Sub = j.Album.ArtistNames()
			if c.Sub == "" {
				c.Sub = j.Album.Artist.Name
			}
		}
		if c.Title == "" {
			c.Title = "专辑"
		}
	case j.Playlist != nil && j.Playlist.ID > 0:
		c.PlaylistID = j.Playlist.ID
		if j.Playlist.Name != "" {
			c.Name = j.Playlist.Name
		}
		if cover := j.Playlist.Cover(); cover != "" {
			c.Pic = cover
		}
		if c.Sub == "" && j.Playlist.Creator.Nickname != "" {
			c.Sub = "by " + j.Playlist.Creator.Nickname
		}
		if c.Title == "" {
			c.Title = "歌单"
		}
	case j.Artist != nil && j.Artist.ID > 0:
		c.ArtistID = j.Artist.ID
		if j.Artist.Name != "" {
			c.Name = j.Artist.Name
		}
		if j.Artist.Avatar != "" {
			c.Pic = j.Artist.Avatar
		}
		if c.Title == "" {
			c.Title = "歌手"
		}
	case j.MV != nil && j.MV.ID > 0:
		c.MVID = j.MV.ID
		if j.MV.Name != "" {
			c.Name = j.MV.Name
		}
		if j.MV.ImgURL != "" {
			c.Pic = j.MV.ImgURL
		}
		if c.Title == "" {
			c.Title = "MV"
		}
	case j.Program != nil && j.Program.ID > 0:
		c.ProgramID, c.RadioID = j.Program.ID, j.Program.Radio.ID
		if j.Program.Name != "" {
			c.Name = j.Program.Name
		}
		if j.Program.CoverURL != "" {
			c.Pic = j.Program.CoverURL
		}
		if c.Sub == "" {
			c.Sub = j.Program.Radio.Name
		}
		if c.Title == "" {
			c.Title = "节目"
		}
	default:
		// A push without a typed card still links where it points, as a
		// new-release notice's orpheus URL does.
		c.applyLink()
	}
	if c.Pic == "" {
		c.Pic = firstNonEmpty(j.Cover, j.Pic)
	}
	return c
}

// merge fills what this content lacks from a nested card's fields.
func (c *MessageContent) merge(inner MessageContent) {
	if c.Name == "" {
		c.Name = inner.Name
	}
	if c.Sub == "" {
		c.Sub = inner.Sub
	}
	if c.Pic == "" {
		c.Pic = inner.Pic
	}
	for _, id := range []struct {
		dst *int64
		src int64
	}{{&c.AlbumID, inner.AlbumID}, {&c.PlaylistID, inner.PlaylistID}, {&c.ArtistID, inner.ArtistID},
		{&c.SongID, inner.SongID}, {&c.ProgramID, inner.ProgramID}, {&c.RadioID, inner.RadioID}, {&c.MVID, inner.MVID}} {
		if *id.dst == 0 {
			*id.dst = id.src
		}
	}
	if c.SongName == "" {
		c.SongName = inner.SongName
	}
}

// applyLink reads a promotion or page URL for the card's target: the
// orpheus links of pushes name the page in their host.
func (c *MessageContent) applyLink() {
	u, err := url.Parse(c.Link)
	if err != nil {
		return
	}
	id := func() int64 {
		for _, key := range []string{"id", "aid", "pid", "uid", "rid"} {
			if n, err := strconv.ParseInt(u.Query().Get(key), 10, 64); err == nil {
				return n
			}
		}
		// orpheus://album/123 names it in the path instead.
		if n, err := strconv.ParseInt(strings.Trim(u.Path, "/"), 10, 64); err == nil {
			return n
		}
		return 0
	}
	switch strings.ToLower(u.Host) {
	case "album":
		c.AlbumID = id()
	case "song":
		c.SongID = id()
	case "playlist":
		c.PlaylistID = id()
	case "artist":
		c.ArtistID = id()
	case "djradio":
		c.RadioID = id()
	case "program":
		c.ProgramID = id()
	case "mv":
		c.MVID = id()
	}
	// Web links carry their page in the path instead.
	if u.Host == "music.163.com" || u.Host == "y.music.163.com" {
		switch strings.Trim(u.Path, "/") {
		case "album":
			c.AlbumID = id()
		case "song":
			c.SongID = id()
		case "playlist":
			c.PlaylistID = id()
		case "artist":
			c.ArtistID = id()
		case "djradio":
			c.RadioID = id()
		case "program":
			c.ProgramID = id()
		case "mv":
			c.MVID = id()
		}
	}
}

// HasCard reports whether the content renders as a card rather than
// words alone.
func (c *MessageContent) HasCard() bool {
	return c.Pic != "" || c.SongID != 0 || c.AlbumID != 0 || c.PlaylistID != 0 ||
		c.ArtistID != 0 || c.ProgramID != 0 || c.MVID != 0
}

// rawConversation is one entry of the conversation list, and
// rawChatMessage one entry of a history: the weapi nests them alike.
type rawConversation struct {
	FromUser    User   `json:"fromUser"`
	ToUser      User   `json:"toUser"`
	LastMsg     string `json:"lastMsg"`
	LastMsgTime int64  `json:"lastMsgTime"`
	Unread      int    `json:"newMsgCount"`
}

type rawChatMessage struct {
	ChatMessage
	Msg string `json:"msg"`
}

// Conversations returns the listener's private-message threads, the most
// recently active first, and whether there are more. The peer of each is
// the user that isn't the listener, self. It wants the listener signed in.
func Conversations(self int64, limit, offset int) (convs []Conversation, more bool, err error) {
	var res struct {
		apiError
		Msgs []rawConversation `json:"msgs"`
		More bool              `json:"more"`
	}
	data := map[string]any{"offset": offset, "limit": limit, "total": "true", "getcounts": "true"}
	if err := weapiPost("/api/msg/private/users", data, &res); err != nil {
		return nil, false, err
	}
	if res.Code != 200 {
		return nil, false, fmt.Errorf("netease: private users: code %d %s", res.Code, firstNonEmpty(res.Message, res.Msg))
	}
	for _, m := range res.Msgs {
		convs = append(convs, Conversation{
			Peer:       m.peer(self),
			Last:       decodeMessage(m.LastMsg),
			LastTime:   m.LastMsgTime,
			LastFromMe: m.FromUser.UserID == self,
			Unread:     m.Unread,
		})
	}
	return convs, res.More, nil
}

// peer chooses which of a message's users is the other end, the one that
// isn't the listener.
func (m *rawConversation) peer(self int64) User {
	if m.FromUser.UserID == self {
		return m.ToUser
	}
	return m.FromUser
}

// MessageHistory returns up to limit of a thread's messages from before
// a time in Unix milliseconds, the newest first, and whether older ones
// remain. A before of -1 asks for the newest page and has NetEase report
// the thread read, which is how it clears the unread count; 0 asks for
// the newest page without reporting it. It wants the listener signed in.
func MessageHistory(self, uid int64, limit int, before int64) (msgs []ChatMessage, more bool, err error) {
	var res struct {
		apiError
		Msgs []rawChatMessage `json:"msgs"`
		More bool             `json:"more"`
	}
	data := map[string]any{"userId": strconv.FormatInt(uid, 10), "limit": limit, "time": before, "total": "true"}
	if err := weapiPost("/api/msg/private/history", data, &res); err != nil {
		return nil, false, err
	}
	if res.Code != 200 {
		return nil, false, fmt.Errorf("netease: private history: code %d %s", res.Code, firstNonEmpty(res.Message, res.Msg))
	}
	for _, m := range res.Msgs {
		m.Content = decodeMessage(m.Msg)
		m.FromMe = m.From.UserID == self
		msgs = append(msgs, m.ChatMessage)
	}
	return msgs, res.More, nil
}

// SendMessage texts a private message to uid, returning the message as it
// was sent if NetEase echoes it. It wants the listener signed in.
func SendMessage(self, uid int64, text string) (*ChatMessage, error) {
	var res struct {
		apiError
		NewMsgs []rawChatMessage `json:"newMsgs"`
		Msgs    []rawChatMessage `json:"msgs"`
	}
	data := map[string]any{
		"type":    "text",
		"msg":     text,
		"userIds": `["` + strconv.FormatInt(uid, 10) + `"]`,
		"time":    "-1",
	}
	if err := weapiPost("/api/msg/private/send", data, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: send: code %d %s", res.Code, firstNonEmpty(res.Message, res.Msg))
	}
	raw := res.NewMsgs
	if len(raw) == 0 {
		raw = res.Msgs
	}
	if len(raw) == 0 {
		return nil, nil
	}
	m := raw[0]
	m.Content = decodeMessage(m.Msg)
	m.FromMe = m.From.UserID == self
	return &m.ChatMessage, nil
}
