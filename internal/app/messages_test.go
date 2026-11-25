package app

import (
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// stubMessages keeps the loaders off the network: the inbox answers the
// conversations given, histories none.
func stubMessages(convs []netease.Conversation) func() {
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		if offset > 0 {
			return nil, false, nil
		}
		return convs, false, nil
	}
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		return nil, false, nil
	}
	msgSend = func(self, uid int64, text string) (*netease.ChatMessage, error) {
		return nil, errors.New("offline")
	}
	return func() {
		msgConversations = netease.Conversations
		msgHistory = netease.MessageHistory
		msgSend = netease.SendMessage
	}
}

// A conversation's row opens its thread and quiets its unread count,
// which the badge reads.
func TestConversationOpensThreadRead(t *testing.T) {
	defer stubMessages(nil)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 7, Nickname: "薛之谦"},
		Last:     netease.MessageContent{Text: "新歌上线了"},
		LastTime: 1_700_000_000_000,
		Unread:   3,
	}}
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("薛之谦"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageMessages || a.route.id != 7 {
		t.Fatalf("the conversation didn't open: %+v", a.route)
	}
	if a.msgConvs[0].Unread != 0 {
		t.Error("the conversation stays unread")
	}
	if a.settings.MsgRead[7] != a.msgConvs[0].LastTime {
		t.Error("the read mark wasn't kept")
	}
}

// The composer sends its draft to the conversation's peer and clears it.
func TestMessageSend(t *testing.T) {
	defer stubMessages(nil)()
	sent := make(chan int64, 1)
	vars := make(chan string, 1)
	msgSend = func(self, uid int64, text string) (*netease.ChatMessage, error) {
		sent <- uid
		vars <- text
		return nil, errors.New("offline")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 7, Nickname: "薛之谦"},
		LastTime: 1_700_000_000_000,
	}}
	a.open(route{page: pageMessages, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	tg := a.thread(7)
	tg.draft = "新歌好听"
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	select {
	case text := <-vars:
		if text != "新歌好听" {
			t.Fatalf("sent %q", text)
		}
	case <-time.After(time.Second):
		t.Fatal("the draft was never sent")
	}
	if uid := <-sent; uid != 7 {
		t.Fatalf("sent to %d", uid)
	}
	if tg.draft != "" {
		t.Error("the draft stays after sending")
	}
}

// msgPreview names what the last message was where it has no words, and
// says who sent one the listener wrote.
func TestMessagePreview(t *testing.T) {
	if got := msgPreview(&netease.MessageContent{Text: "新歌"}, false); got != "新歌" {
		t.Fatalf("preview %q", got)
	}
	if got := msgPreview(&netease.MessageContent{AlbumID: 1}, false); got != "[专辑]" {
		t.Fatalf("preview %q", got)
	}
	if got := msgPreview(&netease.MessageContent{Text: "好"}, true); got != "我: 好" {
		t.Fatalf("preview %q", got)
	}
}

// With NM_FRAMES set, saves the inbox, a thread, and the phone's drawer,
// light and dark.
func TestMessagesFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	defer stubMessages(nil)()
	setup := func(phone bool) *app {
		a := newTestApp()
		a.settings = defaultSettings()
		a.phone = phone
		a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
		a.msgPage.loaded = true
		a.msgConvs = []netease.Conversation{{
			Peer:     netease.User{UserID: 7, Nickname: "薛之谦"},
			Last:     netease.MessageContent{Text: "新专辑《守村人》已上线，快来听听看", Title: "新专辑"},
			LastTime: 1_700_000_000_000,
			Unread:   2,
		}, {
			Peer:       netease.User{UserID: 8, Nickname: "网易云音乐"},
			Last:       netease.MessageContent{Text: "周报已送达"},
			LastTime:   1_699_000_000_000,
			LastFromMe: true,
		}}
		tg := a.thread(7)
		tg.page.loaded = true
		tg.msgs = []netease.ChatMessage{
			{ID: 1, Time: 1_699_999_000_000, From: netease.User{UserID: 7, Nickname: "薛之谦"},
				Content: netease.MessageContent{Text: "新歌《守村人》今天上线"}},
			{ID: 2, Time: 1_699_999_500_000, From: netease.User{UserID: 7, Nickname: "薛之谦"},
				Content: netease.MessageContent{Title: "新专辑", Sub: "薛之谦", AlbumID: 42}},
			{ID: 3, Time: 1_700_000_000_000, FromMe: true, From: netease.User{UserID: 1},
				Content: netease.MessageContent{Text: "新歌好听"}},
		}
		return a
	}
	save := func(name string, a *app, w, h int, dark bool) {
		tt := ui.NewTester(a.view, w, h)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		suffix := "-light"
		if dark {
			suffix = "-dark"
		}
		a := setup(false)
		a.open(route{page: pageMessages})
		save("inbox"+suffix+".png", a, 1200, 800, dark)

		a = setup(false)
		a.open(route{page: pageMessages, id: 7})
		save("thread"+suffix+".png", a, 1200, 800, dark)

		a = setup(true)
		a.open(route{page: pageMessages})
		save("phone-inbox"+suffix+".png", a, 390, 844, dark)

		a = setup(true)
		a.open(route{page: pageMessages, id: 7})
		save("phone-thread"+suffix+".png", a, 390, 844, dark)

		a = setup(true)
		a.phoneDrawer = true
		save("phone-drawer"+suffix+".png", a, 390, 844, dark)

		a = setup(true)
		a.switchPhoneTab(pagePodcasts)
		save("phone-tab-avatar"+suffix+".png", a, 390, 844, dark)
	}
}

// A message category loads through its own cursor, opening it marks only
// that category read, and signing out drops its state.
func TestMessageCenterState(t *testing.T) {
	oldComments, oldMentions, oldNotices := commentNotifications, mentionNotifications, systemNotifications
	defer func() {
		commentNotifications, mentionNotifications, systemNotifications = oldComments, oldMentions, oldNotices
	}()
	befores := make(chan int64, 2)
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		befores <- before
		return []netease.Notification{{ID: 1, Kind: netease.NoticeComment, Time: 200, User: netease.User{UserID: 7}}}, 200, true, nil
	}
	mentionNotifications = func(limit, offset int) ([]netease.Notification, bool, error) {
		return nil, false, nil
	}
	systemNotifications = func(limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	st := a.noticeStateFor(messageComments)
	st.items = []netease.Notification{{ID: 1, Kind: netease.NoticeComment, Time: 100}}
	st.page.loaded, st.page.more = true, true
	st.before = 100
	a.load(route{page: pageMessages, section: messageComments})
	select {
	case before := <-befores:
		if before != -1 {
			t.Fatalf("first comments page started from %d", before)
		}
	case <-time.After(time.Second):
		t.Fatal("the comments category never loaded")
	}
	st.page.loading = false
	a.loadNotifications(messageComments, true)
	select {
	case before := <-befores:
		if before != 100 {
			t.Fatalf("continued comments from %d", before)
		}
	case <-time.After(time.Second):
		t.Fatal("the comments category never paginated")
	}

	st.items = append(st.items, netease.Notification{ID: 2, Kind: netease.NoticeComment, Time: 200}, netease.Notification{ID: 3, Kind: netease.NoticeComment, Time: 150})
	a.markNoticesRead(messageComments)
	if a.settings.NoticeRead["comments"] != 200 {
		t.Fatalf("comment read mark %+v", a.settings.NoticeRead)
	}
	if _, ok := a.settings.NoticeRead["mentions"]; ok {
		t.Fatal("opening comments marked mentions read")
	}

	a.noticeStateFor(messageMentions).items = []netease.Notification{{ID: 4, Kind: netease.NoticeMention, Time: 300}}
	a.feedEvents = []netease.Event{{ID: 9}}
	a.clearSocial()
	if a.notices != nil || len(a.feedEvents) != 0 {
		t.Fatal("signing out kept social state")
	}
}

// The message badge combines private-message unread counts with unread
// rows already loaded in notification categories.
func TestMessageCenterBadge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.msgConvs = []netease.Conversation{{Peer: netease.User{UserID: 7}, LastTime: 100, Unread: 2}}
	st := a.noticeStateFor(messageComments)
	st.items = []netease.Notification{{ID: 1, Time: 100}, {ID: 2, Time: 200}, {ID: 3, Time: 300}}
	a.settings.NoticeRead = map[string]int64{"comments": 200}
	if got := a.messageBadge(); got != 3 {
		t.Fatalf("badge %d", got)
	}
}

// The message center's category tab switches routes without losing the
// loaded category, and a music notification opens what it points to.
func TestMessageCenterTabsAndNotificationOpen(t *testing.T) {
	defer stubMessages(nil)()
	old := commentNotifications
	defer func() { commentNotifications = old }()
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	st.items = []netease.Notification{{
		ID: 1, Kind: netease.NoticeComment, Time: 1_700_000_000_000,
		User: netease.User{UserID: 7, Nickname: "乐迷"}, Action: "评论了你", Text: "这张真好听",
		AlbumID: 42, ResourceName: "叶惠美",
	}}
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageMessages || a.route.section != messageComments {
		t.Fatalf("category route %+v", a.route)
	}
	if err := tt.Click("叶惠美"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, id: 42}) {
		t.Fatalf("notification opened %+v", a.route)
	}
}

// The desktop sidebar and phone drawer both call the entry 消息 and open
// the message center.
func TestMessageEntriesUseMessageCenterName(t *testing.T) {
	defer stubMessages(nil)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("消息"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageMessages}) {
		t.Fatalf("desktop entry opened %+v", a.route)
	}

	a = newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.phoneDrawer = true
	a.msgPage.loaded = true
	tt = ui.NewTester(a.view, 390, 844)
	tt.Frame()
	tapPhone(t, tt, "消息")
	if a.route != (route{page: pageMessages}) {
		t.Fatalf("phone entry opened %+v", a.route)
	}
}

// Switching message-center categories on the desktop keeps the inbox's
// scroll place, as it already does for each notification category.
func TestMessageCenterKeepsInboxScroll(t *testing.T) {
	defer stubMessages(nil)()
	old := commentNotifications
	defer func() { commentNotifications = old }()
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	for i := range 60 {
		a.msgConvs = append(a.msgConvs, netease.Conversation{Peer: netease.User{UserID: int64(i + 2), Nickname: fmt.Sprintf("乐迷 %d", i)}, LastTime: 1})
	}
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Scroll(500, 420, 0, 1200)
	tt.Advance(time.Second)
	tt.Frame()
	scrolled := a.inboxScroll.Y
	if scrolled == 0 {
		t.Fatal("the inbox did not scroll")
	}
	// The tabs themselves have scrolled away with the long inbox; switching
	// them is what must not lose the inbox's place.
	a.show(route{page: pageMessages, section: messageComments})
	tt.Frame()
	a.show(route{page: pageMessages})
	tt.Frame()
	if math.Abs(float64(a.inboxScroll.Y-scrolled)) > 5 {
		t.Fatalf("inbox scroll %v, want about %v", a.inboxScroll.Y, scrolled)
	}
}

// The phone avatar's red dot means the whole message center, not private
// mail alone, matching the badge in the drawer it opens.
func TestPhoneAccountDotIncludesNotices(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	st.items = []netease.Notification{{ID: 1, Time: 100}}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if _, ok := tt.Find("有未读消息"); !ok {
		t.Fatal("a comment notification did not put the dot on the account avatar")
	}
}
