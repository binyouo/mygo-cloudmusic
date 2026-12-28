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

// promotionConversation reports whether a conversation is an artist or
// official account's release push rather than a listener's private message.
// NetEase marks normal listeners as userType zero; artists are 4 and other
// official or special accounts nonzero. A plain reply from even one of
// those accounts is still a real message.
func promotionConversation(cv *netease.Conversation) bool {
	return cv != nil && !cv.LastFromMe && cv.Peer.UserType != 0 && cv.Last.HasCard()
}

// visibleConversations is the inbox with promotional pushes taken out. The
// conversations remain in msgConvs so a cleanup can still read them and a
// direct route can still open one.
func visibleConversations(convs []netease.Conversation) []netease.Conversation {
	visible := make([]netease.Conversation, 0, len(convs))
	for _, cv := range convs {
		if !promotionConversation(&cv) {
			visible = append(visible, cv)
		}
	}
	return visible
}

// msgBadge is the total the private-message entries badge, without the
// release pushes the inbox hides.
func (a *app) msgBadge() int {
	total := 0
	for i := range a.msgConvs {
		if !promotionConversation(&a.msgConvs[i]) {
			total += a.conversationUnread(&a.msgConvs[i])
		}
	}
	return total
}

// applyThreadRead forgets the conversation's unread at newest: it stays
// read until another message arrives.
func (a *app) applyThreadRead(uid, newest int64) {
	if a.settings.MsgRead == nil {
		a.settings.MsgRead = map[int64]int64{}
	}
	for i := range a.msgConvs {
		if a.msgConvs[i].Peer.UserID == uid {
			a.msgConvs[i].Unread = 0
		}
	}
	if newest > a.settings.MsgRead[uid] {
		a.settings.MsgRead[uid] = newest
		a.settings.save()
	}
}

// markThreadRead reads a conversation at its newest loaded message.
func (a *app) markThreadRead(uid int64) {
	var newest int64
	for i := range a.msgConvs {
		if a.msgConvs[i].Peer.UserID == uid {
			newest = max(newest, a.msgConvs[i].LastTime)
		}
	}
	if t := a.msgThreads[uid]; t != nil && len(t.msgs) > 0 {
		newest = max(newest, t.msgs[len(t.msgs)-1].Time)
	}
	a.applyThreadRead(uid, newest)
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
	// -1 asks for the newest page and has NetEase report the thread read,
	// which clears its unread count; zero would only fetch it. Older pages
	// name the time before their first message.
	before := int64(-1)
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
			a.applyThreadHistory(t, uid, msgs, older, more)
		})
	}()
}

// applyThreadHistory merges a fetched history page into t, scrolling straight
// to the newest messages on initial load so FollowAnimation does not slide the
// whole history down from the top.
func (a *app) applyThreadHistory(t *msgThread, uid int64, msgs []netease.ChatMessage, older, more bool) {
	// The history answers newest first; the list reads oldest first. Rows
	// carrying nothing — NetEase's markers rather than messages — leave no
	// bubble.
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
		t.list.ScrollToEnd()
	}
	t.page.loaded, t.page.more = true, more
	if a.route.page == pageMessages && a.route.id == uid {
		a.markThreadRead(uid)
	}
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
		// Latest page without a time: polling shows what arrived, it does
		// not report the thread read the way opening it does.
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
			a.msgFresh = time.Now()
		})
	}()
}

// unreadConversationPages walks the whole inbox and returns every
// conversation NetEase still counts unread, including pages not shown yet.
func unreadConversationPages(self int64) ([]netease.Conversation, error) {
	var unread []netease.Conversation
	seen := map[int64]bool{}
	for offset := 0; ; {
		convs, more, err := msgConversations(self, msgPageSize, offset)
		if err != nil {
			return unread, err
		}
		for _, cv := range convs {
			uid := cv.Peer.UserID
			if cv.Unread > 0 && !seen[uid] {
				seen[uid] = true
				unread = append(unread, cv)
			}
		}
		if !more || len(convs) == 0 {
			return unread, nil
		}
		offset += len(convs)
	}
}

// noticePageResult is one notification category fetched during a 全部已读 pass.
type noticePageResult struct {
	section messageSection
	items   []netease.Notification
	last    int64
	hasMore bool
	err     error
}

// readAllMessages marks every unread message in the message center read:
// private conversations, comments, @mentions and system notices. NetEase has
// no separate read endpoint, so opening each unread conversation's history and
// each notification category's latest page is what clears the server's counts.
func (a *app) readAllMessages() {
	if a.profile == nil || a.msgCleaning {
		return
	}
	a.msgCleaning = true
	self, revision := a.profile.UserID, a.accountRevision
	go func() {
		unread, listErr := unreadConversationPages(self)
		read := make([]int64, 0, len(unread))
		readTimes := make(map[int64]int64, len(unread))
		for _, cv := range unread {
			readTimes[cv.Peer.UserID] = cv.LastTime
		}
		failed := 0
		for _, cv := range unread {
			// -1 is the read report: NetEase treats the newest page of a
			// history opened without a time as read, and zero as a plain
			// fetch that leaves the unread count where it was.
			_, _, err := msgHistory(self, cv.Peer.UserID, msgPageSize, -1)
			if err != nil {
				failed++
			} else {
				read = append(read, cv.Peer.UserID)
			}
		}
		// Reading each notification category's first page clears its
		// server-side unread count and refreshes its rows locally.
		sections := []messageSection{messageComments, messageMentions, messageNotices}
		notices := make([]noticePageResult, 0, len(sections))
		for _, sec := range sections {
			var res noticePageResult
			res.section = sec
			switch sec {
			case messageComments:
				res.items, res.last, res.hasMore, res.err = commentNotifications(self, msgPageSize, -1)
			case messageMentions:
				res.items, res.hasMore, res.err = mentionNotifications(msgPageSize, 0)
			case messageNotices:
				res.items, res.last, res.hasMore, res.err = systemNotifications(msgPageSize, -1)
			}
			if res.err != nil {
				failed++
			}
			notices = append(notices, res)
		}
		a.post(func() {
			if revision != a.accountRevision {
				a.msgCleaning = false
				return
			}
			a.msgCleanupTimes = readTimes
			readNotices := a.applyReadAllNotices(notices)
			a.finishReadAll(read, readNotices, failed)
			if listErr != nil {
				a.toast = "消息清理失败，请稍后再试"
			}
			a.loadConversations(false)
			a.loadMessageCounts()
		})
	}()
}

// applyReadAllNotices updates every notification category that 全部已读 fetched
// and marks its rows read locally, returning how many categories actually had
// unread items cleared.
func (a *app) applyReadAllNotices(results []noticePageResult) int {
	cleared := 0
	for _, res := range results {
		if res.err != nil {
			continue
		}
		hadUnread := a.noticeUnread(res.section) > 0
		switch res.section {
		case messageComments:
			if a.countsLoaded && a.msgCounts.Comments > 0 {
				hadUnread = true
			}
			a.msgCounts.Comments = 0
		case messageMentions:
			if a.countsLoaded && a.msgCounts.Mentions > 0 {
				hadUnread = true
			}
			a.msgCounts.Mentions = 0
		case messageNotices:
			if a.countsLoaded && a.msgCounts.Notices > 0 {
				hadUnread = true
			}
			a.msgCounts.Notices = 0
		}
		st := a.noticeStateFor(res.section)
		st.items = append([]netease.Notification(nil), res.items...)
		st.page.loaded = true
		st.page.more = res.hasMore && len(res.items) > 0
		st.page.err = ""
		if res.last != 0 {
			st.before = res.last
		} else if len(st.items) > 0 {
			st.before = st.items[len(st.items)-1].Time
		}
		if a.noticeUnread(res.section) > 0 {
			hadUnread = true
		}
		a.markNoticesRead(res.section)
		if hadUnread {
			cleared++
		}
	}
	return cleared
}

// finishReadAllMessages applies the conversations a cleanup read. failed
// is how many it could not read, so the listener knows some red dots may
// remain without turning the toast into a count of messages.
func (a *app) finishReadAllMessages(read []int64, failed int) {
	a.finishReadAll(read, 0, failed)
}

func (a *app) finishReadAll(read []int64, readNotices, failed int) {
	a.msgCleaning = false
	for _, uid := range read {
		if newest := a.msgCleanupTimes[uid]; newest != 0 {
			// The cleanup walks conversations the inbox may not have loaded
			// yet; their list times are still the times to remember.
			a.applyThreadRead(uid, newest)
		} else {
			a.markThreadRead(uid)
		}
	}
	a.msgCleanupTimes = nil
	switch {
	case failed > 0:
		a.toast = "部分消息暂时无法标为已读"
	case len(read) > 0 || readNotices > 0:
		a.toast = "消息已全部标为已读"
	default:
		a.toast = "没有未读消息"
	}
}

// refreshMessages asks the inbox anew, as the app's polls and its
// window coming to the front do. The inbox is polled while the app is in
// front, so a focus only catches up after the app was away long enough
// for a poll to be missed: switching back and forth asks nothing.
func (a *app) refreshMessages() {
	if a.msgPage.loaded && time.Since(a.msgFresh) < msgRefreshInterval {
		return
	}
	a.reloadMessages()
}

// reloadMessages refreshes the counts and whatever the message center
// shows: a category's page, the inbox, or nothing beyond the counts for
// an open thread. The heading's refresh button asks it directly, past
// refreshMessages' quiet window.
func (a *app) reloadMessages() {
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
	a.msgFresh = time.Time{}
	a.msgCleaning = false
	a.msgCleanupTimes = nil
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
