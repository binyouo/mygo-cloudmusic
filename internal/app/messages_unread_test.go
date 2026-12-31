package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func newMessageApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	return a
}

// A category's count goes quiet once it is read, though NetEase keeps
// counting it, across restarts too; what comes after still shows.
func TestNoticeCountStaysReadUntilMoreArrive(t *testing.T) {
	defer stubMessages(nil)()
	a := newMessageApp()
	a.applyMessageCounts(netease.MessageCount{Notices: 3})
	if got := a.messageBadge(); got != 3 {
		t.Fatalf("badge %d before reading", got)
	}
	a.route = route{page: pageMessages, section: messageNotices}
	a.applyNotifications(messageNotices, []netease.Notification{{ID: 1, Time: 100}}, 100, false, false)
	a.route = route{page: pageHome}
	a.applyMessageCounts(netease.MessageCount{Notices: 3})
	if got := a.messageBadge(); got != 0 {
		t.Fatalf("badge %d after reading", got)
	}
	// A restart keeps the settings alone.
	b := newMessageApp()
	b.settings = a.settings
	b.applyMessageCounts(netease.MessageCount{Notices: 3})
	if got := b.messageBadge(); got != 0 {
		t.Fatalf("badge %d after a restart", got)
	}
	b.applyMessageCounts(netease.MessageCount{Notices: 4})
	if got := b.messageBadge(); got != 1 {
		t.Fatalf("badge %d for a new notice", got)
	}
	// NetEase clearing its count starts the counting over.
	b.applyMessageCounts(netease.MessageCount{})
	b.applyMessageCounts(netease.MessageCount{Notices: 2})
	if got := b.messageBadge(); got != 2 {
		t.Fatalf("badge %d after NetEase cleared its count", got)
	}
	// Another account has seen nothing.
	b.profile = &netease.Profile{UserID: 2}
	b.applyMessageCounts(netease.MessageCount{Notices: 3})
	if got := b.messageBadge(); got != 3 {
		t.Fatalf("badge %d on another account", got)
	}
}

// The entry opens the category its badge is about, whose tab wears a dot.
func TestMessagesEntryLeadsToUnread(t *testing.T) {
	defer stubMessages(nil)()
	a := newMessageApp()
	a.applyMessageCounts(netease.MessageCount{Mentions: 1, Notices: 2})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("消息"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageMessages, section: messageMentions}) {
		t.Fatalf("the entry opened %+v", a.route)
	}
	tt.Frame()
	if _, ok := tt.Find("通知有未读消息"); !ok {
		t.Fatal("the 通知 tab has no dot")
	}
	if _, ok := tt.Find("评论有未读消息"); ok {
		t.Fatal("the 评论 tab has a dot with nothing unread")
	}
}

// An unread private message puts no badge on the entry and no dot on its
// tab or its row, on the desktop or the phone, and still opens.
func TestPrivateMessagesStayQuiet(t *testing.T) {
	defer stubMessages(nil)()
	for _, phone := range []bool{false, true} {
		a := newMessageApp()
		a.phone = phone
		a.msgConvs = []netease.Conversation{{
			Peer: netease.User{UserID: 7, Nickname: "乐迷"}, Last: netease.MessageContent{Text: "在吗"},
			LastTime: 100, Unread: 3,
		}}
		a.applyMessageCounts(netease.MessageCount{Private: 3})
		if got := a.messageBadge(); got != 0 {
			t.Fatalf("badge %d for private messages", got)
		}
		a.open(a.messagesEntry())
		w := 1200
		if phone {
			w = 390
		}
		tt := ui.NewTester(a.view, w, 844)
		tt.Frame()
		for _, label := range []string{"有未读消息", "私信有未读消息"} {
			if _, ok := tt.Find(label); ok {
				t.Fatalf("phone %v: %s", phone, label)
			}
		}
		if phone {
			tapPhone(t, tt, "乐迷")
		} else if err := tt.Click("乐迷"); err != nil {
			t.Fatal(err)
		}
		if a.route.id != 7 {
			t.Fatalf("phone %v: the conversation opened %+v", phone, a.route)
		}
	}
}

// Coming back to a loaded category reads it, and dots only the rows that
// are new since the last visit.
func TestReturnToLoadedCategoryReadsIt(t *testing.T) {
	defer stubMessages(nil)()
	a := newMessageApp()
	a.settings.NoticeRead = map[string]int64{"comments": 100}
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	st.items = []netease.Notification{{ID: 2, Time: 200}, {ID: 1, Time: 100}}
	if got := a.messageBadge(); got != 1 {
		t.Fatalf("badge %d", got)
	}
	a.load(route{page: pageMessages, section: messageComments})
	if got := a.messageBadge(); got != 0 {
		t.Fatalf("badge %d after opening the category", got)
	}
	if !st.isFresh(&st.items[0]) || st.isFresh(&st.items[1]) {
		t.Fatal("the new row isn't the one marked")
	}
	a.load(route{page: pageMessages, section: messageComments})
	if st.isFresh(&st.items[0]) {
		t.Fatal("the row is still marked on the next visit")
	}
}

// Opening a thread loaded before asks for what arrived since, and shows it.
func TestReopenedThreadFetchesNewMessages(t *testing.T) {
	defer stubMessages(nil)()
	asked := make(chan int64, 1)
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		asked <- before
		return nil, false, nil
	}
	a := newMessageApp()
	th := a.thread(7)
	th.page.loaded = true
	text := func(id, at int64) netease.ChatMessage {
		return netease.ChatMessage{ID: id, Time: at, Content: netease.MessageContent{Text: "在吗"}}
	}
	th.msgs = []netease.ChatMessage{text(1, 100)}
	a.open(route{page: pageMessages, id: 7})
	if got := wait(t, asked, "the reopened thread"); got != -1 {
		t.Fatalf("asked before %d, want the read report", got)
	}
	a.mergeThread(th, []netease.ChatMessage{text(2, 200), text(1, 100)}, true, true)
	if len(th.msgs) != 2 || th.msgs[1].ID != 2 || a.settings.MsgRead[7] != 200 {
		t.Fatalf("messages %+v, read %v", th.msgs, a.settings.MsgRead)
	}
	// A page that doesn't reach the old messages replaces them.
	a.mergeThread(th, []netease.ChatMessage{text(9, 900), text(8, 800)}, true, false)
	if len(th.msgs) != 2 || th.msgs[0].ID != 8 {
		t.Fatalf("a gap was left: %+v", th.msgs)
	}
}

// Refreshing keeps the pages scrolled in, in the inbox and a category.
func TestRefreshKeepsLoadedPages(t *testing.T) {
	a := newMessageApp()
	conv := func(uid, at int64, unread int) netease.Conversation {
		return netease.Conversation{Peer: netease.User{UserID: uid}, LastTime: at, Unread: unread}
	}
	a.msgConvs = []netease.Conversation{conv(1, 400, 0), conv(2, 300, 0), conv(3, 200, 1)}
	a.msgPage.more = false
	a.applyConversations([]netease.Conversation{conv(4, 500, 1), conv(1, 400, 0)}, true, false)
	if len(a.msgConvs) != 4 || a.msgConvs[0].Peer.UserID != 4 || a.msgPage.more {
		t.Fatalf("inbox %+v more %v", a.msgConvs, a.msgPage.more)
	}
	st := a.noticeStateFor(messageComments)
	st.page.loaded, st.before = true, 100
	st.items = []netease.Notification{{ID: 2, Time: 200}, {ID: 1, Time: 100}}
	a.applyNotifications(messageComments, []netease.Notification{{ID: 3, Time: 300}, {ID: 2, Time: 200}}, 200, true, false)
	if len(st.items) != 3 || st.items[0].ID != 3 || st.before != 100 {
		t.Fatalf("comments %+v before %d", st.items, st.before)
	}
}

// With NM_FRAMES set, saves the message center with unread categories.
func TestUnreadFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	defer stubMessages(nil)()
	a := newMessageApp()
	now := time.Now().UnixMilli()
	a.applyMessageCounts(netease.MessageCount{Comments: 1, Notices: 2})
	a.settings.NoticeRead = map[string]int64{"comments": now - 5000_000}
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	st.items = []netease.Notification{
		{ID: 2, Time: now - 60_000, User: netease.User{UserID: 7, Nickname: "乐迷"}, Action: "回复了你", Text: "这张真好听"},
		{ID: 1, Time: now - 9000_000, User: netease.User{UserID: 8, Nickname: "朋友"}, Action: "评论了你", Text: "同感"},
	}
	a.open(a.messagesEntry())
	tt := ui.NewTester(a.view, 1200, 500)
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "unread.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
