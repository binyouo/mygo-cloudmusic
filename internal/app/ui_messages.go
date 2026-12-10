package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// messagesPage is 消息: the private-message inbox or one notification
// category, or one conversation open as route.id names the other account.
func (a *app) messagesPage(c *ui.Context) {
	if a.profile == nil {
		a.centered(c, "登录后查看消息", a.openLogin)
		return
	}
	if a.route.id != 0 {
		a.threadPage(c, a.route.id)
		return
	}
	if a.route.section == messagePrivate {
		a.inboxPage(c)
	} else {
		a.noticesPage(c, a.route.section)
	}
}

// messageCategoryLabels is the order the message center's tabs show in;
// messageSection's values are the indexes into it.
func messageCategoryLabels() []string {
	return []string{"私信", "评论", "@我", "通知"}
}

// messageTabs chooses the message center's category. It replaces the
// current route rather than pushing every tab onto the back history.
func (a *app) messageTabs(c *ui.Context) {
	labels := messageCategoryLabels()
	selected := int(a.route.section)
	changed := false
	if a.phone {
		changed = a.phoneSegmented(c.Key("message-tabs"), &selected, labels)
	} else {
		changed = segmented(c.Key("message-tabs"), &selected, labels...)
	}
	if changed {
		a.show(route{page: pageMessages, section: messageSection(selected)})
	}
}

// messageSectionBadges returns unread counts aligned with messageCategoryLabels
// ([私信, 评论, @我, 通知]) so native iOS segmented tabs can show per-tab dots.
func (a *app) messageSectionBadges() []int {
	badges := make([]int, 4)
	badges[0] = a.msgBadge()
	server := []int{a.msgCounts.Comments, a.msgCounts.Mentions, a.msgCounts.Notices}
	for i, section := range []messageSection{messageComments, messageMentions, messageNotices} {
		unread := a.noticeUnread(section)
		if a.countsLoaded && !a.noticeStateFor(section).page.loaded {
			unread = server[i]
		}
		badges[i+1] = unread
	}
	return badges
}

// messageHeading is the page's title and category tabs, shared by its
// loading, empty and loaded lists. On the phone, the compact top bar
// carries the inline title and 全部已读, leaving the full row width to
// the native segmented control (pinned in PhoneGlassTopBarView on iOS).
func (a *app) messageHeading(c *ui.Context) {
	if a.phone {
		if a.chromeActive {
			// Native iOS 26 PhoneGlassTopBarView pins the Liquid Glass segmented bar
			// directly beneath the 44pt navigation bar; reserve exact resting height.
			ui.Box(c.Key("message-tabs-slot")).Height(40).Margin(0, 0, 14, 0).AccessHidden(true)
			return
		}
		ui.Row(c).Margin(0, 0, 14, 0).Children(func() {
			a.messageTabs(c)
		})
		return
	}
	p := a.pal
	a.heading(c, "消息", "")
	ui.Box(c).Margin(-6, 0, 14, 0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			a.messageTabs(c)
			ui.Box(c).Grow(1)
			a.inboxRefreshButton(c)
			label := "全部已读"
			if a.msgCleaning {
				label = "正在清理…"
			}
			b := ui.ButtonBase(c.Key("read-all")).Height(24).PaddingX(10).Radius(6).Center().FocusRing(false).
				Label(label).Disabled(a.msgCleaning)
			if a.msgCleaning {
				b.Opacity(0.45)
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.accent).SingleLine()
			})
			if b.Clicked() {
				a.readAllMessages()
			}
		})
	})
}

// inboxRefreshButton asks the inbox and the counts again now, past the
// quiet window the window's focus keeps, because the listener asked.
func (a *app) inboxRefreshButton(c *ui.Context) {
	p := a.pal
	size := float32(24)
	if a.phone {
		size = 36
	}
	b := ui.ButtonBase(c.Key("inbox-refresh")).Size(size, size).Radius(6).Center().FocusRing(false).
		Label("刷新私信")
	if b.Hovered() || a.phone && b.Pressed() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconReload).Size(size*0.58, size*0.58).TextColor(p.muted)
	})
	if b.Clicked() {
		a.reloadMessages()
	}
}

// inboxPage is the list of conversations, newest first as NetEase sends
// them: each row the peer's avatar, name, what the last message said and
// a red unread dot.
func (a *app) inboxPage(c *ui.Context) {
	p := a.pal
	top, bottom := a.insets(c)
	pad := a.pagePadding()
	scroll := a.ps()
	if !a.phone {
		scroll = &a.inboxScroll
	}
	a.underTop = scroll.Y > 0
	// Rows out of view are not built, their end mark with them:
	// content is under the player unless the end mark shows and
	// says otherwise.
	a.underBottom = true
	switch {
	case a.msgPage.err != "" && !a.msgPage.loaded:
		a.centered(c, a.msgPage.err, func() { a.loadConversations(false) })
	case !a.msgPage.loaded:
		a.loadConversations(false)
		s := a.pageShimmer(c)
		ui.Scroll(c.Key("inbox")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.messageHeading(c)
			for range 7 {
				ui.Row(c).Height(64).Gap(12).AlignItems(ui.Center).Children(func() {
					s.bone(c, 22).Size(44, 44)
					ui.Column(c).Grow(1).Gap(7).Children(func() {
						s.text(c, 14, 1.3).Width(110)
						s.text(c, 12.5, 1.3).Width(190)
					})
				})
			}
		})
	case len(visibleConversations(a.msgConvs)) == 0 && !a.msgPage.more:
		emptyScroll := ui.Scroll(c.Key("inbox")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
		if a.phone {
			a.msgRefresh.Refreshing = a.msgPage.loading
			if emptyScroll.PullToRefresh(&a.msgRefresh) {
				a.reloadMessages()
			}
		}
		emptyScroll.Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.messageHeading(c)
			ui.Column(c).AlignItems(ui.Center).Padding(80, 0).Gap(8).Children(func() {
				ui.Icon(c, iconMail).Size(34, 34).TextColor(p.faint)
				ui.Text(c, "还没有私信").FontSize(14).TextColor(p.muted)
				ui.Text(c, "新的私信会出现在这里").FontSize(12).TextColor(p.faint)
			})
		})
	default:
		convs := visibleConversations(a.msgConvs)
		list := ui.List(c.Key("inbox"), a.ls(), len(convs)+2, func(i int) {
			switch i {
			case 0:
				ui.Column(c).Children(func() {
					a.startMark(c)
					a.messageHeading(c)
				})
			case len(convs) + 1:
				ui.Column(c).Children(func() {
					defer a.endMark(c)
					a.pageFoot(c, &a.msgPage, func() { a.loadConversations(true) })
				})
			default:
				a.conversationRow(c, &convs[i-1])
			}
		}).Grow(1).TrackScroll(scroll).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
		if a.phone {
			a.msgRefresh.Refreshing = a.msgPage.loading
			if list.PullToRefresh(&a.msgRefresh) {
				a.reloadMessages()
			}
		}
	}
}

// noticeScroll keeps each desktop category's place; on the phone the
// route-keyed page scroll already does, including edge-swipe continuity.
func (a *app) noticeScroll(st *noticeState) *ui.ScrollState {
	if a.phone {
		return a.ps()
	}
	return &st.scroll
}

// noticesPage is one notification category's list: who acted, what they
// said or did, and the music or page it opens.
func (a *app) noticesPage(c *ui.Context, section messageSection) {
	p := a.pal
	st := a.noticeStateFor(section)
	top, bottom := a.insets(c)
	pad := a.pagePadding()
	scroll := a.noticeScroll(st)
	a.underTop = scroll.Y > 0
	// Rows out of view are not built, their end mark with them:
	// content is under the player unless the end mark shows and
	// says otherwise.
	a.underBottom = true
	emptyIcon, emptyText := iconComment, "还没有评论消息"
	switch section {
	case messageMentions:
		emptyIcon, emptyText = iconUser, "还没有人提到你"
	case messageNotices:
		emptyIcon, emptyText = iconMail, "还没有通知"
	}
	switch {
	case st.page.err != "" && !st.page.loaded:
		ui.Scroll(c.Key("notices")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.messageHeading(c)
			ui.Column(c).AlignItems(ui.Center).Padding(70, 0).Gap(12).Children(func() {
				ui.Text(c, st.page.err).FontSize(13).TextColor(p.muted)
				if a.settingButton(c, "retry", "重试", false).Clicked() {
					a.loadNotifications(section, false)
				}
			})
		})
	case !st.page.loaded:
		a.loadNotifications(section, false)
		s := a.pageShimmer(c)
		ui.Scroll(c.Key("notices")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.messageHeading(c)
			for range 6 {
				ui.Row(c).Height(76).Gap(12).AlignItems(ui.Center).Children(func() {
					s.bone(c, 22).Size(44, 44)
					ui.Column(c).Grow(1).Gap(7).Children(func() {
						s.text(c, 13.5, 1.2).Width(150)
						s.text(c, 12.5, 1.2).Width(230)
					})
				})
			}
		})
	case len(st.items) == 0:
		ui.Scroll(c.Key("notices")).TrackScroll(scroll).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.messageHeading(c)
			ui.Column(c).AlignItems(ui.Center).Padding(80, 0).Gap(8).Children(func() {
				ui.Icon(c, emptyIcon).Size(34, 34).TextColor(p.faint)
				ui.Text(c, emptyText).FontSize(14).TextColor(p.muted)
			})
		})
	default:
		items := st.items
		list := ui.List(c.Key("notices"), a.ls(), len(items)+2, func(i int) {
			switch i {
			case 0:
				ui.Column(c).Children(func() {
					a.startMark(c)
					a.messageHeading(c)
				})
			case len(items) + 1:
				ui.Column(c).Children(func() {
					defer a.endMark(c)
					a.pageFoot(c, &st.page, func() { a.loadNotifications(section, true) })
				})
			default:
				a.noticeRow(c, &items[i-1])
			}
		}).Grow(1).TrackScroll(scroll).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
		if a.phone {
			a.msgRefresh.Refreshing = st.page.loading
			if list.PullToRefresh(&a.msgRefresh) {
				a.loadNotifications(section, false)
			}
		}
	}
}

// noticeRow is one message-center notification. The row opens what the
// notice points at, or whoever acted when it names nothing else.
func (a *app) noticeRow(c *ui.Context, n *netease.Notification) {
	p := a.pal
	name := n.User.Nickname
	if name == "" {
		name = "网易云音乐"
	}
	label := n.ResourceName
	if label == "" {
		label = name
		if n.Action != "" {
			label += " " + n.Action
		}
	}
	b := ui.ButtonBase(c.Key(noticeKey(*n))).MinHeight(74).Padding(6, 8).Gap(12).Radius(10).AlignItems(ui.Center).FocusRing(false).
		Label(label)
	if a.phone {
		phonePressScale(c, b, 0.98)
	} else if b.Hovered() {
		b.Background(p.hover)
	}
	if a.phone && b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		a.avatar(c, n.User.AvatarURL, 44, p.hover)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(13.5).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if n.Action != "" {
					ui.Text(c, n.Action).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
				}
			})
			if n.Text != "" {
				ui.Text(c, n.Text).FontSize(12.5).TextColor(p.text).SingleLine()
			}
			sub := n.ResourceName
			if n.Quote != "" {
				if sub != "" {
					sub += " · "
				}
				sub += "“" + n.Quote + "”"
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine()
			}
		})
		ui.Text(c, msgTime(n.Time, c.Now())).FontSize(11).TextColor(p.faint).SingleLine().AlignSelf(ui.Start).Padding(2, 0, 0, 0)
	})
	if b.Clicked() {
		a.openNotification(n)
	}
}

// openNotification opens the resource a notification is about where the
// app has a page for it; a shared song plays, and an event returns to 动态.
func (a *app) openNotification(n *netease.Notification) {
	switch {
	case n.AlbumID != 0:
		a.open(route{page: pageAlbum, id: n.AlbumID})
	case n.PlaylistID != 0:
		a.open(route{page: pagePlaylist, id: n.PlaylistID})
	case n.ArtistID != 0:
		a.open(route{page: pageArtist, id: n.ArtistID})
	case n.RadioID != 0:
		a.open(route{page: pagePodcast, id: n.RadioID})
	case n.ProgramID != 0:
		a.openProgramNotification(n.ProgramID)
	case n.EventID != 0:
		a.open(route{page: pageFeed})
	case n.SongID != 0:
		a.playMsgSong(n.SongID)
	case n.MVID != 0:
		a.toast = "暂不支持打开视频"
	case n.UserID != 0:
		a.open(route{page: pageUser, id: n.UserID})
	case n.User.UserID != 0:
		a.open(route{page: pageUser, id: n.User.UserID})
	}
}

// openProgramNotification resolves the podcast a program episode belongs
// to, then opens that podcast. A notification names the episode, while the
// app's podcast pages are keyed by their radio.
func (a *app) openProgramNotification(id int64) {
	go func() {
		radio, err := programRadio(id)
		a.post(func() {
			if err != nil || radio == 0 {
				a.toast = "无法打开节目"
				return
			}
			a.open(route{page: pagePodcast, id: radio})
		})
	}()
}

// conversationRow is one inbox row, as NetEase's own app draws it.
func (a *app) conversationRow(c *ui.Context, cv *netease.Conversation) {
	p := a.pal
	b := ui.ButtonBase(c.Key(cv.Peer.UserID)).Height(64).Padding(0, 8).Gap(12).Radius(10).AlignItems(ui.Center).FocusRing(false).
		Label(cv.Peer.Nickname)
	if a.phone {
		phonePressScale(c, b, 0.98)
	} else if b.Hovered() {
		b.Background(p.hover)
	}
	if a.phone && b.Pressed() {
		b.Background(p.press)
	}
	uid := cv.Peer.UserID
	b.Children(func() {
		a.avatar(c, cv.Peer.AvatarURL, 44, p.hover)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, cv.Peer.Nickname).FontSize(14).FontWeight(600).SingleLine()
			ui.Text(c, msgPreview(&cv.Last, cv.LastFromMe)).FontSize(12.5).TextColor(p.muted).SingleLine()
		})
		ui.Column(c).AlignItems(ui.End).Justify(ui.Center).Gap(6).Children(func() {
			ui.Text(c, msgTime(cv.LastTime, c.Now())).FontSize(11).TextColor(p.faint).SingleLine()
			if n := a.conversationUnread(cv); n > 0 {
				ui.Box(c).Height(16).Center().Children(func() { unreadDot(c) })
			} else {
				ui.Box(c).Height(16)
			}
		})
	})
	if b.Clicked() {
		a.open(route{page: pageMessages, id: uid})
	}
}

// unreadDot is the red mark of messages waiting, on a conversation or a
// navigation item. It deliberately does not say how many there are.
func unreadDot(c *ui.Context) {
	ui.Box(c).Size(8, 8).Radius(4).Background(ui.RGB(250, 80, 78)).Label("有未读消息")
}

// threadPage is one conversation open: the peer's messages to the left,
// the listener's to the right, a composer at the foot.
func (a *app) threadPage(c *ui.Context, uid int64) {
	t := a.thread(uid)
	p := a.pal
	top, _ := a.insets(c)
	pad := a.pagePadding()
	if a.phone {
		// A chat keeps its bar — and so the peer's name — always on.
		a.underTop = true
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		if !a.phone {
			// The floating back button owns the top strip. The profile action
			// starts only below it and stays wrapped around the peer's name,
			// rather than making that whole strip look selected.
			ui.Row(c).Padding(top+2, pad, 6, pad).Gap(8).AlignItems(ui.Center).Children(func() {
				peer := ui.ButtonBase(c.Key("peer")).Padding(4, 6, 4, 4).Gap(8).Radius(8).AlignItems(ui.Center).FocusRing(false).
					Label(t.peer.Nickname)
				if peer.Hovered() {
					peer.Background(p.hover)
				}
				peer.Children(func() {
					a.avatar(c, t.peer.AvatarURL, 30, p.hover)
					ui.Text(c, t.peer.Nickname).FontSize(15).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				})
				if peer.Clicked() {
					a.open(route{page: pageUser, id: uid})
				}
				ui.Box(c).Grow(1)
				home := ui.ButtonBase(c.Key("home")).Height(28).PaddingX(10).Radius(6).Center().FocusRing(false).Label("主页")
				if home.Hovered() {
					home.Background(p.hover)
				}
				home.Children(func() {
					ui.Text(c, "主页").FontSize(12).TextColor(p.muted).SingleLine()
				})
				if home.Clicked() {
					a.open(route{page: pageUser, id: uid})
				}
			})
			ui.Box(c).Height(0.5).Background(p.hairline)
		}
		msgs := t.msgs
		listTop := top + 8
		if !a.phone {
			// The desktop header above already starts below the window strip.
			listTop = 4
		}
		switch {
		case !t.page.loaded && len(msgs) == 0:
			// Keep the list unmounted until the first page arrives so it lays
			// out directly at the bottom without FollowAnimation gliding from
			// the loading placeholder.
			ui.Column(c.Key("chat-loading")).Grow(1).MinHeight(0).Center().Gap(12).Padding(listTop, pad, 4, pad).Children(func() {
				if t.page.err != "" {
					ui.Text(c, t.page.err).FontSize(13).TextColor(p.muted)
					if a.settingButton(c, "retry", "重试", false).Clicked() {
						a.loadThread(uid, false)
					}
				} else {
					ui.Text(c, "正在加载…").FontSize(12.5).TextColor(p.muted)
				}
			})
		default:
			ui.List(c.Key(uid), &t.list, len(msgs)+1, func(i int) {
				if i == 0 {
					a.threadTop(c, t)
					return
				}
				a.messageRow(c, t, i-1)
			}).Grow(1).MinHeight(0).Justify(ui.End).
				Padding(listTop, pad, 4, pad)
			if t.page.loaded {
				if first, last := t.list.Visible(); last >= first && first == 0 && t.page.more && !t.page.loading {
					a.loadThread(uid, true)
				}
			}
		}
		a.msgComposer(c, t)
	})
	if !t.page.loaded && !t.page.loading && t.page.err == "" {
		a.loadThread(uid, false)
	}
}

// threadTop is the row over a thread's oldest messages: the load of the
// ones before, or their error, or nothing at the start.
func (a *app) threadTop(c *ui.Context, t *msgThread) {
	p := a.pal
	switch {
	case t.page.loading:
		ui.Text(c, "正在加载…").FontSize(12).TextColor(p.muted).AlignSelf(ui.Center).Padding(10, 0)
	case t.page.err != "":
		ui.Row(c).Justify(ui.Center).Padding(8, 0).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, t.page.err).FontSize(12).TextColor(p.muted)
			if a.settingButton(c, "retry", "重试", false).Clicked() {
				a.loadThread(t.uid, t.page.loaded)
			}
		})
	default:
		ui.Box(c).Height(6)
	}
}

// messageRow is one bubble: a time divider where minutes passed, the
// peer's avatar on their side, and the content.
func (a *app) messageRow(c *ui.Context, t *msgThread, i int) {
	p := a.pal
	m := &t.msgs[i]
	cell := ui.Column(c).Padding(0, 0, 4, 0)
	// A row takes the cell's measured width once laid out, and the viewport's
	// content width on its first frame so bubbles land at their final width
	// immediately instead of snapping after the first layout pass.
	winW, _ := c.Size()
	availW := winW - 2*a.pagePadding()
	if !a.phone {
		availW -= sidebarWidth + 1
	}
	rowW := cell.LayoutBounds().W
	if rowW <= 0 {
		rowW = max(availW, 240)
	}
	cell.Children(func() {
		if i == 0 || m.Time-t.msgs[i-1].Time > 5*60*1000 {
			ui.Text(c, chatTime(m.Time, c.Now())).FontSize(11).TextColor(p.faint).AlignSelf(ui.Center).Padding(8, 0, 10, 0)
		}
		row := ui.Row(c).AlignItems(ui.End).AlignSelf(ui.Stretch).Gap(8).Padding(2, 0)
		if m.FromMe {
			row.Justify(ui.End)
		}
		row.Children(func() {
			if !m.FromMe {
				av := ui.ButtonBase(c.Key("from")).Size(26, 26).Radius(13).Clip().FocusRing(false).
					Label(m.From.Nickname)
				av.Children(func() {
					a.avatar(c, m.From.AvatarURL, 26, p.hover)
				})
				if av.Clicked() {
					a.open(route{page: pageUser, id: m.From.UserID})
				}
			}
			a.msgBubble(c, m, rowW)
		})
	})
}

// msgBubble is the rounded body of a message: its words, and where the
// message is a song, album or playlist, the card of it that opens it.
func (a *app) msgBubble(c *ui.Context, m *netease.ChatMessage, rowW float32) {
	p := a.pal
	ct := &m.Content
	text := strings.TrimSpace(ct.Text)
	bg, fg := p.hover, p.text
	radii := [4]float32{16, 16, 16, 4}
	if m.FromMe {
		bg, fg = p.accent, p.onAccent
		radii = [4]float32{16, 16, 4, 16}
	}
	// Most of a row, less its avatar and the gap beside it. The width is
	// given to the bubble: intrinsic measuring of CJK text can come back
	// a character wide on some hosts, which left a column of one letter
	// a line.
	limit := min(0.68*max(0, rowW-34), 440)
	if limit <= 0 {
		limit = 240
	}
	cardW := min(0.76*max(0, rowW-34), 296)
	if cardW <= 0 {
		cardW = 240
	}
	// A standalone shared song, album or playlist renders directly as a single
	// card bubble without an outer wrapper box.
	if ct.HasCard() && text == "" {
		a.msgShareCard(c, ct, cardW, radii, false, fg)
		return
	}
	bw := limit
	if text != "" {
		if tw, _ := c.MeasureText(0, ui.Span{Text: text, Size: 14}); tw > 0 {
			bw = min(tw+24, limit)
		}
		if ct.HasCard() {
			bw = min(max(bw, cardW), max(limit, cardW))
		}
	}
	bub := ui.Column(c).Width(bw).MinWidth(0).Shrink(0).Clip().
		Padding(9, 12).Gap(8).Background(bg).Radius(radii[0], radii[1], radii[2], radii[3])
	bub.Children(func() {
		if text != "" {
			ui.Text(c, text).FontSize(14).LineHeight(1.45).TextColor(fg).Selectable()
		}
		if ct.HasCard() {
			a.msgShareCard(c, ct, 0, [4]float32{10, 10, 10, 10}, true, fg)
		}
	})
}

// msgShareCard renders a shared song, album, playlist or other release card:
// either directly as a standalone chat bubble or embedded under message text.
func (a *app) msgShareCard(c *ui.Context, ct *netease.MessageContent, width float32, radii [4]float32, embedded bool, bubbleFG ui.Color) {
	p := a.pal
	title := msgCardTitle(ct)
	sub := strings.TrimSpace(ct.Sub)
	kind := msgCardKind(ct)
	if kind == title {
		kind = ""
	}
	isSong := ct.SongID != 0
	current := isSong && a.pl.Current() != nil && a.pl.Current().ID == ct.SongID
	playing := current && a.pl.Playing()

	var card ui.Element
	if embedded {
		card = ui.ButtonBase(c.Key("card")).Padding(8, 10).Gap(10).Justify(ui.Start).AlignItems(ui.Center).
			AlignSelf(ui.Stretch).Radius(radii[0], radii[1], radii[2], radii[3]).FocusRing(false).Label(title)
		card.Background(bubbleFG.Alpha(0.10))
		if card.Pressed() || card.Hovered() {
			card.Background(bubbleFG.Alpha(0.18))
		}
	} else {
		card = ui.ButtonBase(c.Key("card")).Width(width).MinWidth(0).Shrink(0).Padding(10, 12).Gap(11).
			Justify(ui.Start).AlignItems(ui.Center).Radius(radii[0], radii[1], radii[2], radii[3]).
			Background(p.hover).Border(1, p.hairline).FocusRing(false).Label(title)
		if a.phone {
			phonePressScale(c, card, 0.98)
		}
		if card.Pressed() || card.Hovered() {
			card.Background(p.press)
		}
	}

	titleFG, subFG, kindFG := p.text, p.muted, p.faint
	coverSize, coverRadius := float32(52), float32(8)
	if embedded {
		titleFG, subFG, kindFG = bubbleFG, bubbleFG.Alpha(0.76), bubbleFG.Alpha(0.56)
		coverSize, coverRadius = 44, 7
	}
	showCover := ct.Pic != "" || ct.SongID != 0 || ct.AlbumID != 0 || ct.PlaylistID != 0 || ct.ArtistID != 0 || ct.ProgramID != 0

	card.Children(func() {
		if showCover {
			a.cover(c, ct.Pic, 160, coverSize, coverRadius).Shrink(0)
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(titleFG).SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(12).TextColor(subFG).SingleLine()
			}
			if kind != "" {
				ui.Text(c, kind).FontSize(10.5).TextColor(kindFG).SingleLine()
			}
		})
		if isSong {
			btnSize := float32(28)
			btnBG, iconFG := p.accent.Alpha(0.14), p.accent
			if current {
				btnBG, iconFG = p.accent, p.onAccent
			}
			if embedded {
				btnSize = 26
				btnBG, iconFG = bubbleFG.Alpha(0.16), bubbleFG
			}
			icon := iconPlay
			if playing {
				icon = iconPause
			}
			ui.Box(c).Size(btnSize, btnSize).Radius(btnSize / 2).Background(btnBG).Center().Shrink(0).Children(func() {
				ic := ui.Icon(c, icon).Size(12, 12).TextColor(iconFG)
				if !playing {
					ic.Margin(0, 0, 0, 1.5)
				}
			})
		} else {
			ui.Icon(c, iconForward).Size(13, 13).TextColor(kindFG).Shrink(0)
		}
	})
	if card.Clicked() {
		a.openMsgCard(ct)
	}
}

// msgCardKind is the short content type shown beside a shared card.
func msgCardKind(ct *netease.MessageContent) string {
	switch {
	case ct.SongID != 0:
		return "单曲"
	case ct.AlbumID != 0:
		return "专辑"
	case ct.PlaylistID != 0:
		return "歌单"
	case ct.ArtistID != 0:
		return "歌手"
	case ct.ProgramID != 0:
		return "节目"
	case ct.RadioID != 0:
		return "电台"
	case ct.MVID != 0:
		return "MV"
	}
	return ""
}

// msgCardTitle is the name the card leads with: the shared item's own name,
// its caption, or the kind of content it is.
func msgCardTitle(ct *netease.MessageContent) string {
	switch {
	case ct.Name != "":
		return ct.Name
	case ct.SongName != "":
		return ct.SongName
	case ct.Title != "":
		return ct.Title
	case msgCardKind(ct) != "":
		return msgCardKind(ct)
	}
	return "查看"
}

// openMsgCard opens what a message's card is of, in the app's pages.
func (a *app) openMsgCard(ct *netease.MessageContent) {
	switch {
	case ct.AlbumID != 0:
		a.open(route{page: pageAlbum, id: ct.AlbumID})
	case ct.PlaylistID != 0:
		a.open(route{page: pagePlaylist, id: ct.PlaylistID})
	case ct.ArtistID != 0:
		a.open(route{page: pageArtist, id: ct.ArtistID})
	case ct.RadioID != 0:
		a.open(route{page: pagePodcast, id: ct.RadioID})
	case ct.ProgramID != 0:
		a.toast = "请在播客页面查看该节目"
	case ct.SongID != 0:
		if a.pl.Current() != nil && a.pl.Current().ID == ct.SongID {
			a.pl.TogglePlay()
			return
		}
		a.playMsgSong(ct.SongID)
	case ct.MVID != 0:
		a.toast = "暂不支持打开视频"
	}
}

// playMsgSong plays the song a message shares: its details come back
// from NetEase first, as a message's JSON carries no playable source.
func (a *app) playMsgSong(id int64) {
	go func() {
		tracks, err := netease.SongDetails([]int64{id})
		a.post(func() {
			switch {
			case err != nil || len(tracks) == 0:
				a.toast = "无法播放这首歌"
			case !tracks[0].Playable():
				a.toast = "这首歌暂时无法播放"
			default:
				a.pl.PlayQueue(tracks, 0)
			}
		})
	}()
}

// msgComposer is the field and send button at the foot of a thread.
func (a *app) msgComposer(c *ui.Context, t *msgThread) {
	p := a.pal
	_, bottom := a.insets(c)
	pad := a.pagePadding()
	ui.Row(c).Padding(8, pad, bottom+10, pad).Gap(8).AlignItems(ui.Center).Children(func() {
		field := ui.Row(c).Grow(1).MinWidth(0).MinHeight(38).Radius(19).PaddingX(14).AlignItems(ui.Center).
			Cursor(ui.CursorText).OnClick(func() { a.msgBox.Focus(c) })
		if c.Focused(a.msgBox) {
			field.Background(p.bg).Border(1, p.accent.Alpha(0.5))
		} else {
			field.Background(p.hover)
		}
		field.Children(func() {
			in := ui.TextInputBase(c.Key("in"), &t.draft).Bind(&a.msgBox).Grow(1).MinWidth(0).FillHeight().
				FontSize(14).Placeholder("私信").Label("输入私信").TextColor(p.text)
			if a.phone {
				in.ReturnKey(ui.ReturnSend)
			}
			if in.Submitted() {
				a.sendMessage(t.uid)
			}
		})
		empty := strings.TrimSpace(t.draft) == ""
		sendBG, sendFG := p.accent, p.onAccent
		if empty {
			sendBG, sendFG = p.hover, p.faint
		}
		send := ui.ButtonBase(c.Key("send")).Size(38, 38).Radius(19).Center().Background(sendBG).
			Label("发送").FocusRing(false).OnClick(func() { a.sendMessage(t.uid) })
		if a.phone {
			phonePressScale(c, send, 0.92)
		}
		send.Children(func() { ui.Icon(c, iconSend).Size(16, 16).TextColor(sendFG).Margin(0, 0, 0, 2) })
	})
}

// msgPreview is the conversation row's line under the peer's name: the
// last message's words, or a bracket of what its card is.
func msgPreview(ct *netease.MessageContent, fromMe bool) string {
	text := strings.TrimSpace(ct.Text)
	if text == "" {
		name := ct.Name
		if name == "" {
			name = ct.SongName
		}
		switch {
		case ct.SongID != 0:
			text = "[单曲]"
		case ct.AlbumID != 0:
			text = "[专辑]"
		case ct.PlaylistID != 0:
			text = "[歌单]"
		case ct.ArtistID != 0:
			text = "[歌手]"
		case ct.ProgramID != 0:
			text = "[节目]"
		case ct.MVID != 0:
			text = "[视频]"
		case ct.Title != "":
			text = "[" + ct.Title + "]"
		default:
			text = "[消息]"
		}
		if name != "" {
			text += " " + name
		}
	}
	if fromMe {
		text = "我: " + text
	}
	return text
}

// msgTime is the conversation row's corner time, as the comment times.
func msgTime(ms int64, now time.Time) string {
	return commentTime(time.UnixMilli(ms), now)
}

// chatTime is the divider between messages: "15:04" today, with the day
// on older ones.
func chatTime(ms int64, now time.Time) string {
	t := time.UnixMilli(ms)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	switch diff := int(day.Sub(d).Hours() / 24); {
	case diff <= 0:
		return t.Format("15:04")
	case diff == 1:
		return "昨天 " + t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("1月2日 15:04")
	default:
		return t.Format("2006年1月2日 15:04")
	}
}

// drawerHeader is who listens, at the top of the drawer, opening their page.
func (a *app) drawerHeader(c *ui.Context, close func()) {
	p := a.pal
	b := ui.ButtonBase(c.Key("me")).Height(76).Radius(12).Gap(14).AlignItems(ui.Center).FocusRing(false).
		Label(a.profile.Nickname)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		a.avatar(c, a.profile.AvatarURL, 52, p.press)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, a.profile.Nickname).FontSize(18).FontWeight(700).SingleLine()
			ui.Text(c, "查看个人主页").FontSize(11.5).TextColor(p.faint).SingleLine()
		})
		ui.Icon(c, iconForward).Size(15, 15).TextColor(p.faint)
	})
	if b.Clicked() {
		close()
		a.open(route{page: pageUser, id: a.profile.UserID})
	}
}

// drawerItem is one row of the drawer's menu.
func (a *app) drawerItem(c *ui.Context, icon *ui.SVG, label string, badge int, run func()) {
	p := a.pal
	b := ui.ButtonBase(c.Key(label)).Height(48).PaddingX(10).Gap(14).Radius(12).AlignItems(ui.Center).FocusRing(false).
		Label(label).OnClick(run)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(p.text)
		ui.Text(c, label).FontSize(15).FontWeight(500).Grow(1)
		if badge > 0 {
			countBadge(c, badge)
		}
	})
}
