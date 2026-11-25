package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The listener's private messages (私信): the inbox's conversation list,
// an open thread's history, and the unread badge on its entries. Swapped
// out in tests.
var (
	msgConversations = netease.Conversations
	msgHistory       = netease.MessageHistory
	msgSend          = netease.SendMessage
	messageCounts    = netease.MessageCounts
	programRadio     = netease.ProgramRadio
)

// msgPageSize is how many conversations or messages a page asks for.
const msgPageSize = 30

// msgShown reports whether a history row is a bubble: NetEase interleaves
// rows that are only markers, and an empty one would paint as a bubble of
// nothing.
func msgShown(m *netease.ChatMessage) bool {
	return strings.TrimSpace(m.Content.Text) != "" || m.Content.HasCard()
}

// msgThread is an open conversation: the other account, its messages the
// oldest first, where its list is scrolled, and what the reply field says.
type msgThread struct {
	uid     int64
	peer    netease.User
	msgs    []netease.ChatMessage // the oldest first
	page    paged
	list    ui.ListState
	draft   string
	sending bool
	focused bool // the composer took the desktop's focus once
}

// messageUnread returns how much of a conversation is unread: NetEase's
// count, gone once the thread has been read past its last message.
func (a *app) conversationUnread(cv *netease.Conversation) int {
	if cv.LastTime <= a.settings.MsgRead[cv.Peer.UserID] {
		return 0
	}
	return cv.Unread
}

// msgBadge is the total the private-message entries badge.
func (a *app) msgBadge() int {
	total := 0
	for i := range a.msgConvs {
		total += a.conversationUnread(&a.msgConvs[i])
	}
	return total
}

// markThreadRead forgets the conversation's unread, past its newest
// message seen: it stays read until another arrives.
func (a *app) markThreadRead(uid int64) {
	if a.settings.MsgRead == nil {
		a.settings.MsgRead = map[int64]int64{}
	}
	var newest int64
	for i := range a.msgConvs {
		if a.msgConvs[i].Peer.UserID == uid {
			newest = max(newest, a.msgConvs[i].LastTime)
			a.msgConvs[i].Unread = 0
		}
	}
	if t := a.msgThreads[uid]; t != nil && len(t.msgs) > 0 {
		newest = max(newest, t.msgs[len(t.msgs)-1].Time)
	}
	if newest > a.settings.MsgRead[uid] {
		a.settings.MsgRead[uid] = newest
		a.settings.save()
	}
}

// thread returns the conversation with uid, making it the first time.
func (a *app) thread(uid int64) *msgThread {
	if a.msgThreads == nil {
		a.msgThreads = map[int64]*msgThread{}
	}
	t := a.msgThreads[uid]
	if t == nil {
		t = &msgThread{uid: uid}
		t.list.FollowEnd = true
		t.list.FollowAnimation = &ui.Smooth
		// Row 0 is the past's loader, over the oldest message at 1.
		t.list.Key = func(i int) any {
			if i == 0 {
				return "head"
			}
			return t.msgs[i-1].ID
		}
		for i := range a.msgConvs {
			if a.msgConvs[i].Peer.UserID == uid {
				t.peer = a.msgConvs[i].Peer
			}
		}
		a.msgThreads[uid] = t
	}
	return t
}

// openThread loads a conversation's history and marks it read.
func (a *app) openThread(uid int64) {
	a.loadThread(uid, false)
	a.markThreadRead(uid)
}

// loadThread loads a conversation's newest messages, or the page before
// its oldest loaded one for older.
func (a *app) loadThread(uid int64, older bool) {
	if a.profile == nil {
		return
	}
	t := a.thread(uid)
	if t.page.loading || (t.page.loaded && (!older || !t.page.more)) {
		return
	}
	t.page.loading, t.page.err = true, ""
	var before int64
	if older && len(t.msgs) > 0 {
		before = t.msgs[0].Time
	}
	self, revision := a.profile.UserID, a.accountRevision
	go func() {
		msgs, more, err := msgHistory(self, uid, msgPageSize, before)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			t.page.loading = false
			if err != nil {
				t.page.err = "消息加载失败"
				return
			}
			// The history answers newest first; the list reads oldest
			// first. Rows carrying nothing — NetEase's markers rather
			// than messages — leave no bubble.
			merged := make([]netease.ChatMessage, 0, len(t.msgs)+len(msgs))
			for i := len(msgs) - 1; i >= 0; i-- {
				if msgShown(&msgs[i]) {
					merged = append(merged, msgs[i])
				}
			}
			if t.peer.UserID == 0 && len(msgs) > 0 {
				t.peer = msgs[0].From
				if msgs[0].FromMe {
					t.peer = msgs[0].To
				}
			}
			if older {
				t.msgs = append(merged, t.msgs...)
			} else {
				t.msgs = merged
			}
			t.page.loaded, t.page.more = true, more
			if a.route.page == pageMessages && a.route.id == uid {
				a.markThreadRead(uid)
			}
		})
	}()
}

// pollThread picks up messages that arrived while the thread is open.
func (a *app) pollThread(uid int64) {
	t := a.thread(uid)
	if !t.page.loaded || t.page.loading {
		return
	}
	t.page.loading = true
	self, revision := a.profile.UserID, a.accountRevision
	go func() {
		msgs, _, err := msgHistory(self, uid, 20, 0)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			t.page.loading = false
			if err != nil {
				return
			}
			have := make(map[int64]bool, len(t.msgs))
			mine := make(map[int64]bool, len(t.msgs))
			for _, m := range t.msgs {
				have[m.ID] = true
				if m.FromMe {
					mine[m.Time] = true
				}
			}
			added := false
			for i := len(msgs) - 1; i >= 0; i-- {
				// An own message echoed back without its real ID is
				// known by when it went instead.
				if have[msgs[i].ID] || msgs[i].FromMe && mine[msgs[i].Time] || !msgShown(&msgs[i]) {
					continue
				}
				t.msgs = append(t.msgs, msgs[i])
				added = true
			}
			if added && a.route.page == pageMessages && a.route.id == uid {
				a.markThreadRead(uid)
			}
		})
	}()
}

// sendMessage sends the conversation's draft as a text message.
func (a *app) sendMessage(uid int64) {
	if a.profile == nil {
		return
	}
	t := a.thread(uid)
	text := strings.TrimSpace(t.draft)
	if text == "" || t.sending {
		return
	}
	t.sending, t.draft = true, ""
	self, revision := a.profile.UserID, a.accountRevision
	go func() {
		m, err := msgSend(self, uid, text)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			t.sending = false
			if err != nil {
				t.draft = text
				a.toast = "发送失败，请稍后再试"
				return
			}
			if m == nil {
				m = &netease.ChatMessage{FromMe: true, Content: netease.MessageContent{Text: text}}
			}
			if m.Time == 0 {
				m.Time = time.Now().UnixMilli()
			}
			if m.ID == 0 {
				// An echo without an ID still needs a stable key of its own.
				m.ID = -m.Time
			}
			t.msgs = append(t.msgs, *m)
			// The conversation moves to the top of the inbox, as just said to.
			for i := range a.msgConvs {
				if a.msgConvs[i].Peer.UserID == uid {
					cv := a.msgConvs[i]
					cv.Last, cv.LastTime, cv.LastFromMe, cv.Unread = netease.MessageContent{Text: text}, m.Time, true, 0
					a.msgConvs = append([]netease.Conversation{cv}, append(a.msgConvs[:i], a.msgConvs[i+1:]...)...)
					break
				}
			}
			t.list.ScrollToEnd()
			a.markThreadRead(uid)
		})
	}()
}

// loadConversations loads the inbox's first page, or its next one for
// more: the threads most recently active first. Once the inbox is
// loaded, asking for its first page again quietly refreshes it, which
// the app's polls and focus do.
func (a *app) loadConversations(more bool) {
	if a.profile == nil || a.msgPage.loading {
		return
	}
	if a.msgPage.loaded && more && !a.msgPage.more {
		return
	}
	a.msgPage.loading, a.msgPage.err = true, ""
	offset := 0
	if more {
		offset = len(a.msgConvs)
	}
	self, revision := a.profile.UserID, a.accountRevision
	go func() {
		convs, hasMore, err := msgConversations(self, msgPageSize, offset)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			a.msgPage.loading = false
			if err != nil {
				a.msgPage.err = "私信加载失败"
				return
			}
			if more {
				seen := make(map[int64]bool, len(a.msgConvs))
				for i := range a.msgConvs {
					seen[a.msgConvs[i].Peer.UserID] = true
				}
				for _, cv := range convs {
					if !seen[cv.Peer.UserID] {
						a.msgConvs = append(a.msgConvs, cv)
					}
				}
			} else {
				a.msgConvs = convs
			}
			a.msgPage.loaded = true
			a.msgPage.more = hasMore && len(convs) > 0
		})
	}()
}

// refreshMessages asks the inbox anew, as the app's polls and its
// window coming to the front do.
func (a *app) refreshMessages() {
	a.loadMessageCounts()
	if a.route.page == pageMessages && a.route.id == 0 && a.route.section != messagePrivate {
		a.loadNotifications(a.route.section, false)
		return
	}
	a.loadConversations(false)
}

// clearMessages forgets the inbox and its threads, as signing out does.
func (a *app) clearMessages() {
	a.msgConvs, a.msgThreads, a.msgPage = nil, nil, paged{}
}

// Poll for unread mail while the app is in front, as watchLikedSongs does
// for likes: a quiet badge rather than a push.
const msgRefreshInterval = 60 * time.Second

func (a *app) watchMessages() {
	a.msgTimer = time.AfterFunc(msgRefreshInterval, func() {
		a.post(func() {
			if a.quitting {
				return
			}
			awake := a.phone && !a.phoneSuspended || a.win.IsFocused() || a.wallpaper.active
			if a.profile != nil && awake {
				a.loadMessageCounts()
				if a.route.page == pageMessages && a.route.id == 0 && a.route.section != messagePrivate {
					a.loadNotifications(a.route.section, false)
				} else {
					a.loadConversations(false)
				}
				if a.route.page == pageMessages && a.route.id != 0 {
					a.pollThread(a.route.id)
				}
			}
			a.watchMessages()
		})
	})
}

// messageSection is one category of the message center. Zero is private
// messages so existing routes keep meaning the inbox.
type messageSection int

const (
	messagePrivate messageSection = iota
	messageComments
	messageMentions
	messageNotices
)

func (s messageSection) key() string {
	switch s {
	case messageComments:
		return "comments"
	case messageMentions:
		return "mentions"
	case messageNotices:
		return "notices"
	}
	return "private"
}

// Notification endpoints, swapped out in tests.
var (
	commentNotifications = netease.CommentNotifications
	mentionNotifications = netease.MentionNotifications
	systemNotifications  = netease.SystemNotifications
)

// noticeState is one notification category: its rows, cursor and paging.
type noticeState struct {
	items  []netease.Notification
	page   paged
	before int64
	scroll ui.ScrollState
}

func (a *app) noticeStateFor(section messageSection) *noticeState {
	if a.notices == nil {
		a.notices = map[messageSection]*noticeState{}
	}
	st := a.notices[section]
	if st == nil {
		st = &noticeState{}
		a.notices[section] = st
	}
	return st
}

// loadNotifications loads a category's first page, or its next one for
// more, off the UI thread and through post.
func (a *app) loadNotifications(section messageSection, more bool) {
	if a.profile == nil || section == messagePrivate {
		return
	}
	st := a.noticeStateFor(section)
	if st.page.loading || st.page.loaded && more && !st.page.more {
		return
	}
	st.page.loading, st.page.err = true, ""
	before, offset := st.before, len(st.items)
	if !st.page.loaded || !more {
		before, offset = -1, 0
	}
	uid, revision := a.profile.UserID, a.accountRevision
	go func() {
		var items []netease.Notification
		var last int64
		var hasMore bool
		var err error
		switch section {
		case messageComments:
			items, last, hasMore, err = commentNotifications(uid, msgPageSize, before)
		case messageMentions:
			items, hasMore, err = mentionNotifications(msgPageSize, offset)
		case messageNotices:
			items, last, hasMore, err = systemNotifications(msgPageSize, before)
		}
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			st.page.loading = false
			if err != nil {
				st.page.err = "消息加载失败"
				return
			}
			if more {
				seen := make(map[string]bool, len(st.items)+len(items))
				for _, n := range st.items {
					seen[noticeKey(n)] = true
				}
				for _, n := range items {
					if !seen[noticeKey(n)] {
						seen[noticeKey(n)] = true
						st.items = append(st.items, n)
					}
				}
			} else {
				st.items = append([]netease.Notification(nil), items...)
			}
			st.page.loaded, st.page.more = true, hasMore && len(items) > 0
			if last != 0 {
				st.before = last
			} else if len(st.items) > 0 {
				st.before = st.items[len(st.items)-1].Time
			}
			if a.route.page == pageMessages && a.route.id == 0 && a.route.section == section {
				a.markNoticesRead(section)
			}
		})
	}()
}

func noticeKey(n netease.Notification) string {
	if n.ID != 0 {
		return fmt.Sprint(int(n.Kind), "/", n.ID)
	}
	return fmt.Sprint(int(n.Kind), "/", n.User.UserID, "/", n.Time, "/", n.Text)
}

// markNoticesRead quiets a category up to the newest row it has shown.
func (a *app) markNoticesRead(section messageSection) {
	st := a.noticeStateFor(section)
	var newest int64
	for _, n := range st.items {
		newest = max(newest, n.Time)
	}
	if newest == 0 {
		return
	}
	if a.settings.NoticeRead == nil {
		a.settings.NoticeRead = map[string]int64{}
	}
	key := section.key()
	if newest > a.settings.NoticeRead[key] {
		a.settings.NoticeRead[key] = newest
		a.settings.save()
	}
}

func (a *app) noticeUnread(section messageSection) int {
	read := a.settings.NoticeRead[section.key()]
	unread := 0
	for _, n := range a.noticeStateFor(section).items {
		if n.Time > read {
			unread++
		}
	}
	return unread
}

// loadMessageCounts refreshes the server-side category counts. They let
// the entry badge reflect categories whose first page has not been opened.
func (a *app) loadMessageCounts() {
	if a.profile == nil || a.countsLoading {
		return
	}
	a.countsLoading = true
	revision := a.accountRevision
	go func() {
		counts, err := messageCounts()
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			a.countsLoading = false
			if err == nil {
				a.msgCounts, a.countsLoaded = counts, true
			}
		})
	}()
}

// messageBadge is the total unread count of the message-center entry.
func (a *app) messageBadge() int {
	total := a.msgBadge()
	server := []int{a.msgCounts.Comments, a.msgCounts.Mentions, a.msgCounts.Notices}
	for i, section := range []messageSection{messageComments, messageMentions, messageNotices} {
		unread := a.noticeUnread(section)
		// Before a category has loaded, the server's count is all there is;
		// after it has, its local read mark is the quieter and fresher one.
		if a.countsLoaded && !a.noticeStateFor(section).page.loaded {
			unread = server[i]
		}
		total += unread
	}
	return total
}

// clearSocial forgets the message center and social feeds, as signing out
// or changing accounts does.
func (a *app) clearSocial() {
	a.clearMessages()
	a.inboxScroll = ui.ScrollState{}
	a.notices = nil
	a.relations = nil
	a.eventLikePending = nil
	a.eventCommentStates, a.eventCommentOpen = nil, 0
	a.msgCounts, a.countsLoaded, a.countsLoading = netease.MessageCount{}, false, false
	a.feedEvents, a.feedPage, a.feedBefore = nil, paged{}, 0
}
