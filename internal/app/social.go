package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// User-relation endpoints, swapped out in tests.
var (
	userFollows   = netease.UserFollows
	userFolloweds = netease.UserFolloweds
	followUser    = netease.FollowUser
	resourceLike  = netease.ResourceLike
)

// relationKind is whether a relations page shows the people a user
// follows or the people following them.
type relationKind int

const (
	relationFollowing relationKind = iota
	relationFollowers
)

func (k relationKind) title() string {
	if k == relationFollowers {
		return "粉丝"
	}
	return "关注"
}

// relationKey names one user's following or followers list.
type relationKey struct {
	uid  int64
	kind relationKind
}

// relationData is one list's people and rows whose follow write is in
// flight.
type relationData struct {
	items         []netease.UserRelation
	page          paged
	pending       map[int64]bool
	pendingMutual map[int64]bool
	scroll        ui.ScrollState
}

func (a *app) relationState(key relationKey) *relationData {
	if a.relations == nil {
		a.relations = map[relationKey]*relationData{}
	}
	st := a.relations[key]
	if st == nil {
		st = &relationData{pending: map[int64]bool{}, pendingMutual: map[int64]bool{}}
		a.relations[key] = st
	}
	if st.pending == nil {
		st.pending = map[int64]bool{}
	}
	if st.pendingMutual == nil {
		st.pendingMutual = map[int64]bool{}
	}
	return st
}

// loadRelations loads a relation list's first page, or its next one. Both
// relation endpoints paginate by offset; a follower row's time is metadata,
// not a cursor.
func (a *app) loadRelations(key relationKey, more bool) {
	st := a.relationState(key)
	if st.page.loading || st.page.loaded && more && !st.page.more {
		return
	}
	st.page.loading, st.page.err = true, ""
	offset := len(st.items)
	if !st.page.loaded || !more {
		offset = 0
	}
	revision := a.accountRevision
	go func() {
		var people []netease.UserRelation
		var hasMore bool
		var err error
		if key.kind == relationFollowers {
			people, hasMore, err = userFolloweds(key.uid, msgPageSize, offset)
		} else {
			people, hasMore, err = userFollows(key.uid, msgPageSize, offset)
		}
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			st.page.loading = false
			if err != nil {
				st.page.err = "用户列表加载失败"
				return
			}
			if more {
				seen := make(map[int64]bool, len(st.items)+len(people))
				for _, u := range st.items {
					seen[u.UserID] = true
				}
				for _, u := range people {
					if !seen[u.UserID] {
						seen[u.UserID] = true
						st.items = append(st.items, u)
					}
				}
			} else {
				st.items = append([]netease.UserRelation(nil), people...)
			}
			st.page.loaded, st.page.more = true, hasMore && len(people) > 0
		})
	}()
}

// toggleUserFollow follows or unfollows a person optimistically. Rows in
// every loaded relation list move together, and a failure puts them back.
func (a *app) toggleUserFollow(key relationKey, uid int64) {
	st := a.relationState(key)
	var rel *netease.UserRelation
	for i := range st.items {
		if st.items[i].UserID == uid {
			rel = &st.items[i]
			break
		}
	}
	if rel == nil || st.pending[uid] || a.profile == nil || a.profile.UserID == uid {
		return
	}
	before := rel.Followed
	follow := !before
	st.pending[uid] = true
	st.pendingMutual[uid] = rel.Mutual
	a.setUserFollowed(uid, follow)
	revision := a.accountRevision
	go func() {
		err := followUser(uid, follow)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			a.finishUserFollow(key, uid, before, err)
		})
	}()
}

// finishUserFollow settles a follow write: success keeps the optimistic
// state, failure restores what the row had before it.
func (a *app) finishUserFollow(key relationKey, uid int64, before bool, err error) {
	st := a.relationState(key)
	mutual := st.pendingMutual[uid]
	delete(st.pending, uid)
	delete(st.pendingMutual, uid)
	if err == nil {
		return
	}
	a.setUserFollowed(uid, before)
	if mutual && before {
		for _, list := range a.relations {
			for i := range list.items {
				if list.items[i].UserID == uid {
					list.items[i].Mutual = true
				}
			}
		}
	}
	a.toast = "操作失败，请稍后再试"
}

// setUserFollowed applies a relationship change to every loaded list the
// person appears in. Mutual means both sides follow, so unfollowing always
// clears it; following a follower makes it mutual.
func (a *app) setUserFollowed(uid int64, followed bool) {
	for key, st := range a.relations {
		for i := range st.items {
			if st.items[i].UserID != uid {
				continue
			}
			st.items[i].Followed = followed
			switch {
			case !followed:
				st.items[i].Mutual = false
			case key.kind == relationFollowers:
				st.items[i].Mutual = true
			}
		}
	}
}

// eventComments returns the comment state belonging to one event, keeping
// every event's pagination, draft and reply target separate.
func (a *app) eventComments(e *netease.Event) *commentState {
	if a.eventCommentStates == nil {
		a.eventCommentStates = map[int64]*commentState{}
	}
	cs := a.eventCommentStates[e.ID]
	if cs == nil {
		cs = &commentState{track: e.ID, thread: e.ThreadID}
		a.eventCommentStates[e.ID] = cs
	}
	if cs.thread == "" {
		cs.thread = e.ThreadID
	}
	return cs
}

// openEventComments opens an event's discussion. On the desktop a second
// click of its count closes the inline panel; on the phone the sheet's own
// close controls dismiss it.
func (a *app) openEventComments(e *netease.Event) {
	if e.ThreadID == "" {
		return
	}
	if !a.phone && a.eventCommentOpen == e.ID {
		a.closeEventComments()
		return
	}
	a.eventCommentOpen = e.ID
	cs := a.eventComments(e)
	if !cs.loaded && !cs.loading {
		a.loadComments(cs)
	}
}

// closeEventComments dismisses whichever event discussion is open.
func (a *app) closeEventComments() {
	a.eventCommentOpen = 0
}

// toggleEventLike likes an event or takes its like back optimistically.
// The same event can show in the followed feed and on an artist page, so
// every loaded copy moves together.
func (a *app) toggleEventLike(e *netease.Event) {
	if e.ThreadID == "" || a.profile == nil {
		return
	}
	if a.eventLikePending == nil {
		a.eventLikePending = map[int64]bool{}
	}
	if a.eventLikePending[e.ID] {
		return
	}
	before, beforeCount := e.Liked, e.Info.LikedCount
	like := !before
	count := beforeCount
	if like {
		count++
	} else {
		count = max(0, count-1)
	}
	a.eventLikePending[e.ID] = true
	a.setEventLiked(e.ID, like, count)
	thread, revision := e.ThreadID, a.accountRevision
	go func() {
		err := resourceLike(thread, like)
		a.post(func() {
			if revision != a.accountRevision {
				return
			}
			a.finishEventLike(e.ID, before, beforeCount, err)
		})
	}()
}

// finishEventLike settles an event-like write, restoring the optimistic
// heart and count when NetEase refuses it.
func (a *app) finishEventLike(id int64, before bool, beforeCount int, err error) {
	delete(a.eventLikePending, id)
	if err == nil {
		return
	}
	a.setEventLiked(id, before, beforeCount)
	a.toast = "操作失败，请稍后再试"
}

// noteEventCommentSent counts a comment that landed in the event's own
// action row, not just in the discussion state.
func (a *app) noteEventCommentSent(cs *commentState) {
	if a.eventCommentStates[cs.track] != cs {
		return
	}
	for i := range a.feedEvents {
		if a.feedEvents[i].ID == cs.track {
			a.feedEvents[i].Info.CommentCount++
		}
	}
	for _, d := range a.artists {
		for i := range d.events {
			if d.events[i].ID == cs.track {
				d.events[i].Info.CommentCount++
			}
		}
	}
}

// setEventLiked applies an event's heart and count to every loaded copy.
func (a *app) setEventLiked(id int64, liked bool, count int) {
	for i := range a.feedEvents {
		if a.feedEvents[i].ID == id {
			a.feedEvents[i].Liked, a.feedEvents[i].Info.Liked = liked, liked
			a.feedEvents[i].Info.LikedCount = count
		}
	}
	for _, d := range a.artists {
		for i := range d.events {
			if d.events[i].ID == id {
				d.events[i].Liked, d.events[i].Info.Liked = liked, liked
				d.events[i].Info.LikedCount = count
			}
		}
	}
}

// relationsPage is one user's following or followers list, the same rows
// on macOS and iOS with each platform's navigation around them.
func (a *app) relationsPage(c *ui.Context) {
	p := a.pal
	key := relationKey{uid: a.route.id, kind: a.route.relation}
	st := a.relationState(key)
	top, bottom := a.insets(c)
	pad := a.pagePadding()
	scroll := a.ps()
	if !a.phone {
		scroll = &st.scroll
	}
	a.underTop = scroll.Y > 0
	// Rows out of view are not built, their end mark with them:
	// content is under the player unless the end mark shows and
	// says otherwise.
	a.underBottom = true
	title := key.kind.title()
	heading := func() {
		a.heading(c, relationHeading(key.kind), relationOwnerName(a, key.uid))
	}
	switch {
	case st.page.err != "" && !st.page.loaded:
		ui.Scroll(c.Key("relations")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			heading()
			ui.Column(c).AlignItems(ui.Center).Padding(70, 0).Gap(12).Children(func() {
				ui.Text(c, st.page.err).FontSize(13).TextColor(p.muted)
				if a.settingButton(c, "retry", "重试", false).Clicked() {
					a.loadRelations(key, false)
				}
			})
		})
	case !st.page.loaded:
		a.loadRelations(key, false)
		s := a.pageShimmer(c)
		ui.Scroll(c.Key("relations")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			heading()
			for range 8 {
				ui.Row(c).Height(64).Gap(12).AlignItems(ui.Center).Children(func() {
					s.bone(c, 22).Size(44, 44)
					ui.Column(c).Grow(1).Gap(7).Children(func() {
						s.text(c, 14, 1.2).Width(130)
						s.text(c, 12.5, 1.2).Width(200)
					})
				})
			}
		})
	case len(st.items) == 0:
		ui.Scroll(c.Key("relations")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			heading()
			ui.Column(c).AlignItems(ui.Center).Padding(80, 0).Gap(8).Children(func() {
				ui.Icon(c, iconUser).Size(34, 34).TextColor(p.faint)
				ui.Text(c, "还没有"+title).FontSize(14).TextColor(p.muted)
			})
		})
	default:
		items := st.items
		ui.List(c.Key("relations"), a.ls(), len(items)+2, func(i int) {
			switch i {
			case 0:
				ui.Column(c).Children(func() {
					a.startMark(c)
					heading()
				})
			case len(items) + 1:
				ui.Column(c).Children(func() {
					defer a.endMark(c)
					a.pageFoot(c, &st.page, func() { a.loadRelations(key, true) })
				})
			default:
				a.relationRow(c, key, &items[i-1])
			}
		}).Grow(1).TrackScroll(scroll).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
	}
}

// relationHeading names the list without repeating the follow button's
// exact accessibility label: a page title and a control must not collide.
func relationHeading(kind relationKind) string {
	if kind == relationFollowers {
		return "粉丝"
	}
	return "关注的人"
}

// relationOwnerName is the relations page's small descriptor where the
// owner is already in the user cache.
func relationOwnerName(a *app, uid int64) string {
	if d := a.users[uid]; d != nil && d.user != nil {
		return d.user.Nickname
	}
	if a.profile != nil && a.profile.UserID == uid {
		return a.profile.Nickname
	}
	return ""
}

// relationRow is one person: their page on the left, and the follow
// action apart on the right so it does not open the page too.
func (a *app) relationRow(c *ui.Context, key relationKey, u *netease.UserRelation) {
	p := a.pal
	ui.Row(c.Key(u.UserID)).Height(64).Gap(8).AlignItems(ui.Center).Children(func() {
		open := ui.ButtonBase(c.Key("open")).Grow(1).MinWidth(0).Height(56).Padding(0, 8).Gap(12).Radius(10).AlignItems(ui.Center).FocusRing(false).
			Label(u.Nickname)
		if a.phone {
			phonePressScale(c, open, 0.98)
		} else if open.Hovered() {
			open.Background(p.hover)
		}
		if a.phone && open.Pressed() {
			open.Background(p.press)
		}
		open.Children(func() {
			a.avatar(c, u.AvatarURL, 44, p.hover)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, u.Nickname).FontSize(14).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
					if u.Mutual {
						ui.Text(c, "互关").FontSize(10).TextColor(p.accent).Padding(1, 5).Radius(6).Border(0.5, p.accent.Alpha(0.45)).SingleLine()
					}
				})
				if u.Signature != "" {
					ui.Text(c, u.Signature).FontSize(12.5).TextColor(p.muted).SingleLine()
				}
			})
		})
		if open.Clicked() {
			a.open(route{page: pageUser, id: u.UserID})
		}
		if a.profile == nil || a.profile.UserID == u.UserID {
			return
		}
		st := a.relationState(key)
		if st.pending[u.UserID] {
			ui.Row(c).Width(52).Justify(ui.Center).Children(func() {
				ui.Text(c, "…").FontSize(13).TextColor(p.faint)
			})
			return
		}
		label, bg, fg := "关注", p.accent, p.onAccent
		if u.Followed {
			label, bg, fg = "取消关注", p.hover, p.text
		}
		b := ui.ButtonBase(c.Key("follow")).Height(30).PaddingX(10).Radius(15).Center().Background(bg).Label(label).FocusRing(false)
		if a.phone {
			phonePressScale(c, b, 0.94)
		} else if b.Hovered() {
			b.Background(bg.Mix(ui.RGB(255, 255, 255), 0.10))
		}
		b.Children(func() {
			ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(fg).SingleLine()
		})
		if b.Clicked() {
			a.toggleUserFollow(key, u.UserID)
		}
	})
}
