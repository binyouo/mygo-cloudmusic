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
// conversations given, histories and notification categories none.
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
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	mentionNotifications = func(limit, offset int) ([]netease.Notification, bool, error) {
		return nil, false, nil
	}
	systemNotifications = func(limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	messageCounts = func() (netease.MessageCount, error) {
		return netease.MessageCount{}, nil
	}
	return func() {
		msgConversations = netease.Conversations
		msgHistory = netease.MessageHistory
		msgSend = netease.SendMessage
		commentNotifications = netease.CommentNotifications
		mentionNotifications = netease.MentionNotifications
		systemNotifications = netease.SystemNotifications
		messageCounts = netease.MessageCounts
	}
}

// Opening a thread asks for its newest page with -1, which is NetEase's
// read report: a plain fetch would leave the unread count on the server.
func TestOpenThreadReportsItRead(t *testing.T) {
	defer stubMessages(nil)()
	asked := make(chan int64, 2)
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		asked <- before
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 7, Nickname: "薛之谦"},
		LastTime: 100,
		Unread:   2,
	}}
	a.open(route{page: pageMessages, id: 7})
	if got := wait(t, asked, "the thread's history"); got != -1 {
		t.Fatalf("asked for history before %d, want the read report", got)
	}
}

// Polling an open thread shows what arrived without reporting it read;
// only opening the thread does that.
func TestPollThreadKeepsUnread(t *testing.T) {
	defer stubMessages(nil)()
	asked := make(chan int64, 2)
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		asked <- before
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.thread(7).page.loaded = true
	a.pollThread(7)
	if got := wait(t, asked, "the poll's history"); got != 0 {
		t.Fatalf("polled with before %d, want a plain fetch", got)
	}
}

// The focus that follows launch leaves the inbox alone: launch has just
// loaded it, and asking again is the second fetch a startup used to make.
// Quick switches away and back ask nothing either.
func TestFocusRefreshQuietAfterLaunchLoad(t *testing.T) {
	defer stubMessages(nil)()
	asks, restore := stubMessageAsks()
	defer restore()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.msgPage.loaded = true
	a.msgFresh = time.Now()
	a.refreshMessages()
	if a.msgPage.loading || a.countsLoading {
		t.Fatal("the focus after launch asked for the inbox again")
	}
	// The heading's button asks at once, though the window is still quiet.
	a.reloadMessages()
	if !a.msgPage.loading || !a.countsLoading {
		t.Fatal("an explicit refresh didn't ask for the inbox")
	}
	asks.answered(t)
}

// A focus later on, after the quiet window, refreshes the inbox as it
// always did.
func TestFocusRefreshAfterQuietWindow(t *testing.T) {
	defer stubMessages(nil)()
	asks, restore := stubMessageAsks()
	defer restore()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.msgPage.loaded = true
	a.msgFresh = time.Now().Add(-msgRefreshInterval)
	a.refreshMessages()
	if !a.msgPage.loading {
		t.Fatal("a focus later on never refreshed the inbox")
	}
	asks.answered(t)
}

// The inbox heading's refresh asks again even though the inbox was just
// loaded, where a focus would wait out the quiet window.
func TestInboxRefreshButtonAsksNow(t *testing.T) {
	defer stubMessages(nil)()
	asks, restore := stubMessageAsks()
	defer restore()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgFresh = time.Now()
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("刷新私信"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, asks.inbox, "the inbox refresh"); got != 0 {
		t.Fatalf("asked for offset %d", got)
	}
	wait(t, asks.counts, "the counts refresh")
}

// messageAsks reports the inbox and counts requests a test starts.
type messageAsks struct {
	inbox  chan int
	counts chan struct{}
}

// stubMessageAsks answers the inbox and the counts offline and reports
// each ask. A test that starts a load drains both, so its goroutine can't
// run on into the next test's stubs.
func stubMessageAsks() (asks messageAsks, restore func()) {
	asks = messageAsks{inbox: make(chan int, 8), counts: make(chan struct{}, 8)}
	oldInbox, oldCounts := msgConversations, messageCounts
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		asks.inbox <- offset
		return nil, false, nil
	}
	messageCounts = func() (netease.MessageCount, error) {
		asks.counts <- struct{}{}
		return netease.MessageCount{}, nil
	}
	return asks, func() { msgConversations, messageCounts = oldInbox, oldCounts }
}

// answered waits for a load the test started to reach its stub, so no
// goroutine outlives the test's stubs.
func (m messageAsks) answered(t *testing.T) {
	t.Helper()
	wait(t, m.inbox, "the inbox ask")
	wait(t, m.counts, "the counts ask")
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
			{ID: 2, Time: 1_699_999_200_000, From: netease.User{UserID: 7, Nickname: "薛之谦"},
				Content: netease.MessageContent{Title: "分享单曲", Name: "Sports car", Sub: "Tate McRae", SongID: 101}},
			{ID: 3, Time: 1_699_999_500_000, From: netease.User{UserID: 7, Nickname: "薛之谦"},
				Content: netease.MessageContent{Text: "顺便听听这张", Title: "新专辑", Name: "守村人", Sub: "薛之谦", AlbumID: 42}},
			{ID: 4, Time: 1_700_000_000_000, FromMe: true, From: netease.User{UserID: 1},
				Content: netease.MessageContent{Text: "新歌好听"}},
			{ID: 5, Time: 1_700_000_100_000, FromMe: true, From: netease.User{UserID: 1},
				Content: netease.MessageContent{Title: "分享专辑", Name: "boy", Sub: "2hollis", AlbumID: 88}},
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
		a.switchPhoneTab(pagePodcasts)
		save("phone-podcasts"+suffix+".png", a, 390, 844, dark)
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
	a.loadNotifications(messageComments, false)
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

// Coming back to the message center or a relations list does not fetch
// its first page again; the polls and focus refresh what is loaded.
func TestLoadedPagesDoNotRefetchOnReturn(t *testing.T) {
	oldConvs, oldComments := msgConversations, commentNotifications
	oldFollows, oldFolloweds := userFollows, userFolloweds
	requested := make(chan int, 1)
	defer func() {
		msgConversations, commentNotifications = oldConvs, oldComments
		userFollows, userFolloweds = oldFollows, oldFolloweds
	}()
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		requested <- offset
		return nil, false, nil
	}
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	userFollows = func(uid int64, limit, offset int) ([]netease.UserRelation, bool, error) {
		return nil, false, nil
	}
	userFolloweds = func(uid int64, limit, offset int) ([]netease.UserRelation, bool, error) {
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.msgPage.loaded = true
	a.noticeStateFor(messageComments).page.loaded = true
	rels := a.relationState(relationKey{uid: 7, kind: relationFollowers})
	rels.page.loaded = true
	a.load(route{page: pageMessages})
	a.load(route{page: pageMessages, section: messageComments})
	a.load(route{page: pageRelations, id: 7, relation: relationFollowers})
	if a.msgPage.loading || a.noticeStateFor(messageComments).page.loading || rels.page.loading {
		t.Fatal("a loaded page fetched its first page again")
	}
	a.msgPage.loaded = false
	a.load(route{page: pageMessages})
	if !a.msgPage.loading {
		t.Fatal("an unloaded inbox never asked for its first page")
	}
	// Let the worker read this test's stub before restoring it for the next test.
	if offset := wait(t, requested, "the first inbox page"); offset != 0 {
		t.Fatalf("first page started at offset %d", offset)
	}
}

// The inbox asks for its next page only once the foot of the list scrolls
// into view, not on the way in.
func TestInboxLoadsNextPageOnScroll(t *testing.T) {
	defer stubMessages(nil)()
	offsets := make(chan int, 2)
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		offsets <- offset
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgPage.more = true
	for i := range 60 {
		a.msgConvs = append(a.msgConvs, netease.Conversation{Peer: netease.User{UserID: int64(i + 2), Nickname: fmt.Sprintf("乐迷 %d", i)}, LastTime: 1})
	}
	a.route = route{page: pageMessages}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.msgPage.loading {
		t.Fatal("the next page loaded before the list was scrolled")
	}
	tt.Scroll(500, 420, 0, 100000)
	// The foot builds on the frame it scrolls in, and asks on the next.
	tt.Frame()
	tt.Frame()
	if got := wait(t, offsets, "the next inbox page"); got != 60 {
		t.Fatalf("asked for offset %d", got)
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

// Switching message-center categories on the phone keeps the category
// header where it was; the regression used the push that opened the center
// again, sliding the whole page in from the right.
func TestPhoneMessageCategorySwitchKeepsHeaderInPlace(t *testing.T) {
	defer stubMessages(nil)()
	old := commentNotifications
	defer func() { commentNotifications = old }()
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	st := a.noticeStateFor(messageComments)
	st.page.loaded = true
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	before, ok := tt.Find("评论")
	if !ok {
		t.Fatal("the comments tab is missing")
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after, ok := tt.Find("评论")
	if !ok {
		t.Fatal("the comments tab disappeared during the switch")
	}
	if after.X >= 390 || after.X < before.X-1 || after.X > before.X+1 {
		t.Fatalf("the comments tab moved from x %.1f to %.1f during an in-place switch", before.X, after.X)
	}
}

// Message-center categories are subsections of one phone page, not new
// pages; the regression keyed each section as its own page, so switching
// faded the whole interface out and in under the tabs.
func TestPhoneMessageCategoriesSharePageIdentity(t *testing.T) {
	defer stubMessages(nil)()
	old := commentNotifications
	defer func() { commentNotifications = old }()
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.noticeStateFor(messageComments).page.loaded = true
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	before := a.phonePageKey()
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if after := a.phonePageKey(); after != before {
		t.Fatalf("category switch changed the phone page key from %+v to %+v", before, after)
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

// Promotional release cards from artist or official accounts stay out of
// the inbox and its unread badge; a normal listener sharing the same card
// is still a real private message.
func TestPromotionalConversationsStayOutOfInboxAndBadge(t *testing.T) {
	promo := netease.Conversation{
		Peer:     netease.User{UserID: 7, Nickname: "歌手", UserType: 4},
		Last:     netease.MessageContent{Title: "新歌", SongID: 42},
		LastTime: 100,
		Unread:   2,
	}
	normalShare := netease.Conversation{
		Peer:     netease.User{UserID: 8, Nickname: "乐迷"},
		Last:     netease.MessageContent{SongID: 42},
		LastTime: 200,
		Unread:   3,
	}
	artistText := netease.Conversation{
		Peer:     netease.User{UserID: 9, Nickname: "歌手本人", UserType: 4},
		Last:     netease.MessageContent{Text: "谢谢你的来信"},
		LastTime: 300,
		Unread:   1,
	}
	if !promotionConversation(&promo) {
		t.Fatal("an artist release card was treated as a normal private message")
	}
	if promotionConversation(&normalShare) {
		t.Fatal("a listener sharing music was treated as a promotion")
	}
	if promotionConversation(&artistText) {
		t.Fatal("an artist's plain reply was treated as a promotion")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.msgConvs = []netease.Conversation{promo, normalShare, artistText}
	visible := visibleConversations(a.msgConvs)
	if len(visible) != 2 || visible[0].Peer.UserID != 8 || visible[1].Peer.UserID != 9 {
		t.Fatalf("visible conversations %+v", visible)
	}
	if got := a.msgBadge(); got != 4 {
		t.Fatalf("badge counted promotions: %d", got)
	}
}

// When promotions filter a whole loaded page away, the inbox still asks
// for the next page instead of deciding there are no private messages.
func TestInboxLoadsPastHiddenPromotionPage(t *testing.T) {
	defer stubMessages(nil)()
	offsets := make(chan int, 1)
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		offsets <- offset
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgPage.more = true
	a.msgConvs = []netease.Conversation{{
		Peer: netease.User{UserID: 7, Nickname: "歌手", UserType: 4},
		Last: netease.MessageContent{Title: "新歌", SongID: 42},
	}}
	// The state is already loaded: opening through open would first refresh
	// the page, while this checks what the filtered list does with it.
	a.route = route{page: pageMessages}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if got := wait(t, offsets, "the next inbox page"); got != 1 {
		t.Fatalf("asked for offset %d", got)
	}
}

// A conversation's unread affordance is a red dot rather than a count of
// messages; the count lives on the entry that opens the center.
func TestUnreadMessagesShowDotWithoutCount(t *testing.T) {
	defer stubMessages(nil)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.phone = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 7, Nickname: "乐迷"},
		Last:     netease.MessageContent{Text: "在吗"},
		LastTime: 100,
		Unread:   3,
	}}
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if _, ok := tt.Find("有未读消息"); !ok {
		t.Fatal("unread mail did not show its red dot")
	}
	if _, ok := tt.Find("3"); ok {
		t.Fatal("the unread dot still tells how many messages wait")
	}
}

// 全部已读 walks every unread conversation, including pages the inbox has
// not shown yet, and reads its history because NetEase treats that as read.
func TestReadAllMessagesReadsEveryUnreadConversation(t *testing.T) {
	defer stubMessages(nil)()
	histories := make(chan [2]int64, 8)
	msgConversations = func(self int64, limit, offset int) ([]netease.Conversation, bool, error) {
		if offset == 0 {
			return []netease.Conversation{{Peer: netease.User{UserID: 7}, LastTime: 100, Unread: 2}}, true, nil
		}
		return []netease.Conversation{{Peer: netease.User{UserID: 8}, LastTime: 200, Unread: 1}}, false, nil
	}
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		histories <- [2]int64{uid, before}
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.open(route{page: pageMessages})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("全部已读"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int64{7, 8} {
		got := wait(t, histories, "a conversation read")
		if got[0] != want {
			t.Fatalf("read conversation %d", got[0])
		}
		if got[1] != -1 {
			t.Fatalf("read conversation %d with before %d, want the read report", got[0], got[1])
		}
	}
}

// Applying a finished read cleanup quiets the conversations it read and
// keeps their read marks for the badge.
func TestReadAllCompletionMarksConversationsRead(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.msgConvs = []netease.Conversation{{
		Peer:     netease.User{UserID: 7, Nickname: "乐迷"},
		LastTime: 100,
		Unread:   2,
	}, {
		Peer:     netease.User{UserID: 8, Nickname: "朋友"},
		LastTime: 200,
		Unread:   1,
	}}
	a.finishReadAllMessages([]int64{7}, 1)
	if a.msgConvs[0].Unread != 0 || a.settings.MsgRead[7] != 100 {
		t.Fatalf("read conversation %+v, marks %+v", a.msgConvs[0], a.settings.MsgRead)
	}
	if a.msgConvs[1].Unread == 0 {
		t.Fatal("a failed conversation was marked read")
	}
	if a.toast == "" {
		t.Fatal("a partial cleanup finished without telling the listener")
	}
}

// A desktop conversation header is compact: the top bar's room does not
// become part of the profile button, which used to make a tall blank strip
// look selected and pushed the chat down.
func TestThreadHeaderIsCompact(t *testing.T) {
	defer stubMessages(nil)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgConvs = []netease.Conversation{{Peer: netease.User{UserID: 7, Nickname: "周傳雄"}}}
	tg := a.thread(7)
	tg.page.loaded = true
	a.open(route{page: pageMessages, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	head, ok := tt.Find("周傳雄")
	if !ok {
		t.Fatal("the peer header is missing")
	}
	if head.H > 52 {
		t.Fatalf("the peer header is %.1f tall", head.H)
	}
}

// Entering an unloaded conversation lands straight at the newest messages
// once history arrives: previously the loading row was anchored in the same
// FollowAnimation list, so initial load slid from the top, triggered an extra
// older-page fetch, and snapped right-aligned rows on the second frame.
func TestUnloadedThreadOpensAtEndWithoutJump(t *testing.T) {
	defer stubMessages(nil)()
	fetches := make(chan int64, 4)
	msgHistory = func(self, uid int64, limit int, before int64) ([]netease.ChatMessage, bool, error) {
		fetches <- before
		return nil, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgConvs = []netease.Conversation{{Peer: netease.User{UserID: 7, Nickname: "乐迷"}}}
	a.open(route{page: pageMessages, id: 7})

	tt := ui.NewTester(a.view, 1200, 800)
	// Render while still loading from the network.
	tt.Frame()
	if got := wait(t, fetches, "initial thread fetch"); got != -1 {
		t.Fatalf("initial fetch before=%d, want -1", got)
	}

	msgs := make([]netease.ChatMessage, 30)
	// NetEase returns newest first.
	for i := range msgs {
		n := 30 - i
		msgs[i] = netease.ChatMessage{
			ID:     int64(n),
			FromMe: n%2 == 0,
			Time:   1_700_000_000_000 + int64(n)*1000,
			From:   netease.User{UserID: 7, Nickname: "乐迷"},
			Content: netease.MessageContent{
				Text: fmt.Sprintf("第 %d 条消息", n),
			},
		}
	}
	tg := a.thread(7)
	tg.page.loading = false
	a.applyThreadHistory(tg, 7, msgs, false, true)

	// First frame with messages: newest message must already sit in view at its
	// final position, with no glide animation from the top.
	tt.Frame()
	firstRect, ok := tt.Find("第 30 条消息")
	if !ok {
		t.Fatal("newest message missing on first loaded frame")
	}
	if firstRect.Y < 400 || firstRect.Y+firstRect.H > 800 {
		t.Fatalf("newest message landed at y=%.1f..%.1f on first frame, want near bottom", firstRect.Y, firstRect.Y+firstRect.H)
	}
	if !tg.list.AtEnd() {
		t.Fatal("list was not at the end on first loaded frame")
	}
	if tt.FramePending() {
		t.Fatal("initial load started a follow animation instead of landing directly at the end")
	}
	// Second frame and after advancing: neither X nor Y should snap/jump.
	tt.Frame()
	secondRect, ok := tt.Find("第 30 条消息")
	if !ok {
		t.Fatal("newest message disappeared on second frame")
	}
	if math.Abs(float64(secondRect.X-firstRect.X)) > 1 || math.Abs(float64(secondRect.Y-firstRect.Y)) > 1 {
		t.Fatalf("newest message jumped from (%.1f, %.1f) to (%.1f, %.1f)", firstRect.X, firstRect.Y, secondRect.X, secondRect.Y)
	}
	// Opening a full page at the bottom must not immediately fetch older history.
	select {
	case before := <-fetches:
		t.Fatalf("initial open spuriously fetched older history before=%d", before)
	default:
	}
}

// Shared music cards display the song or album's actual name instead of the
// generic share caption, keep a compact card width, and open their target on
// click.
func TestSharedMusicCardShowsNameAndOpens(t *testing.T) {
	defer stubMessages(nil)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	tg := a.thread(7)
	tg.peer = netease.User{UserID: 7, Nickname: "乐迷"}
	tg.page.loaded = true
	tg.msgs = []netease.ChatMessage{
		{ID: 1, Time: 1_700_000_000_000, From: tg.peer,
			Content: netease.MessageContent{Title: "分享单曲", Name: "Sports car", Sub: "Tate McRae", SongID: 101}},
		{ID: 2, Time: 1_700_000_010_000, FromMe: true, From: netease.User{UserID: 1},
			Content: netease.MessageContent{Title: "分享专辑", Name: "boy", Sub: "2hollis", AlbumID: 202}},
	}
	a.open(route{page: pageMessages, id: 7})

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	songCard, ok := tt.Find("Sports car")
	if !ok {
		t.Fatal("shared song card did not use the song's name")
	}
	if songCard.W > 300 {
		t.Fatalf("standalone song card is too wide: %.1f", songCard.W)
	}
	albumCard, ok := tt.Find("boy")
	if !ok {
		t.Fatal("shared album card did not use the album's name")
	}
	tt.Frame()
	albumCard2, _ := tt.Find("boy")
	if math.Abs(float64(albumCard2.X-albumCard.X)) > 1 {
		t.Fatalf("right-aligned album card snapped from x=%.1f to %.1f", albumCard.X, albumCard2.X)
	}
	if err := tt.Click("boy"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, id: 202}) {
		t.Fatalf("clicking shared album opened %+v, want album 202", a.route)
	}
}

// 全部已读 is available on every message-center tab and clears private mail,
// comments, @mentions, and notices together so the total badge drops to zero.
func TestReadAllClearsAllMessageCategories(t *testing.T) {
	defer stubMessages(nil)()
	commentsRead := make(chan int64, 2)
	mentionsRead := make(chan int, 2)
	noticesRead := make(chan int64, 2)
	commentNotifications = func(uid int64, limit int, before int64) ([]netease.Notification, int64, bool, error) {
		commentsRead <- before
		return []netease.Notification{{ID: 10, Kind: netease.NoticeComment, Time: 300}}, 300, false, nil
	}
	mentionNotifications = func(limit, offset int) ([]netease.Notification, bool, error) {
		mentionsRead <- offset
		return []netease.Notification{{ID: 11, Kind: netease.NoticeMention, Time: 400}}, false, nil
	}
	systemNotifications = func(limit int, before int64) ([]netease.Notification, int64, bool, error) {
		noticesRead <- before
		return []netease.Notification{{ID: 12, Kind: netease.NoticeSystem, Time: 500}}, 500, false, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.msgPage.loaded = true
	a.msgConvs = []netease.Conversation{{Peer: netease.User{UserID: 7}, LastTime: 200, Unread: 1}}
	a.msgCounts = netease.MessageCount{Comments: 2, Mentions: 1, Notices: 3}
	a.countsLoaded = true
	a.noticeStateFor(messageComments).page.loaded = true
	a.noticeStateFor(messageComments).items = []netease.Notification{{ID: 10, Kind: netease.NoticeComment, Time: 300}}
	// NetEase's two comments win over the one row loaded so far.
	if got := a.messageBadge(); got != 7 {
		t.Fatalf("initial badge %d, want 7", got)
	}

	// Open the 评论 tab: 全部已读 must be present and click cleanly from there.
	a.open(route{page: pageMessages, section: messageComments})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("全部已读"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, commentsRead, "comments read"); got != -1 {
		t.Fatalf("comments read before=%d, want -1", got)
	}
	if got := wait(t, mentionsRead, "mentions read"); got != 0 {
		t.Fatalf("mentions read offset=%d, want 0", got)
	}
	if got := wait(t, noticesRead, "notices read"); got != -1 {
		t.Fatalf("notices read before=%d, want -1", got)
	}

	// Apply the completion and verify every category's unread badge clears.
	a.msgCleanupTimes = map[int64]int64{7: 200}
	cleared := a.applyReadAllNotices([]noticePageResult{
		{section: messageComments, items: []netease.Notification{{ID: 10, Kind: netease.NoticeComment, Time: 300}}, last: 300},
		{section: messageMentions, items: []netease.Notification{{ID: 11, Kind: netease.NoticeMention, Time: 400}}},
		{section: messageNotices, items: []netease.Notification{{ID: 12, Kind: netease.NoticeSystem, Time: 500}}, last: 500},
	})
	a.finishReadAll([]int64{7}, cleared, 0)
	if cleared != 3 {
		t.Fatalf("cleared %d notification categories, want 3", cleared)
	}
	if got := a.messageBadge(); got != 0 {
		t.Fatalf("badge after 全部已读 = %d, want 0", got)
	}
	if a.settings.NoticeRead["comments"] != 300 || a.settings.NoticeRead["mentions"] != 400 || a.settings.NoticeRead["notices"] != 500 {
		t.Fatalf("notice read marks not updated: %+v", a.settings.NoticeRead)
	}
}
