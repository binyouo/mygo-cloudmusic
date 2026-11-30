package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// phoneDrawerRows is how many threads the drawer lists before a row
// opens them all.
const phoneDrawerRows = 20

// unreadMessages counts the unread private messages of the threads loaded,
// without the release pushes the inbox leaves out.
func (a *app) unreadMessages() int {
	n := 0
	for i := range a.msgConvs {
		n += a.conversationUnread(&a.msgConvs[i])
	}
	return n
}

// phoneDrawerPanel is the drawer a tab's root page stands aside for: the
// listener at its head, their private-message threads under it, and
// settings at its foot. shown is how far the page has moved aside.
func (a *app) phoneDrawerPanel(c *ui.Context, shown, dw float32) {
	p := a.pal
	if a.profile != nil && !a.msgPage.loaded && !a.msgPage.loading && a.msgPage.err == "" {
		a.loadConversations(false)
	}
	top, _, bottom, left := phoneSafeArea(c)
	panel := ui.Column(c.Key("phone-drawer")).Absolute().Top(0).Bottom(0).Left(0).Width(dw).ZIndex(-1).
		Background(p.sidebar).Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Exit: &ui.Motion{Opacity: 0}})
	if !c.Preferences().ReduceMotion {
		// The drawer comes out from a little under the page, slower than
		// the page goes aside, as a parallax.
		panel.Translate(-(dw-shown)*0.3, 0)
	}
	panel.Children(func() {
		ui.Scroll(c.Key("drawer-scroll")).Grow(1).MinHeight(0).Padding(top+12, 12, 12, left+12).Children(func() {
			a.phoneDrawerProfile(c)
			if a.profile == nil {
				return
			}
			ui.Row(c).Margin(18, 8, 6, 8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "私信").FontSize(13).FontWeight(600).TextColor(p.muted).Grow(1)
				if n := a.unreadMessages(); n > 0 {
					ui.Textf(c, "%d 条未读", n).FontSize(12).TextColor(p.accent)
				}
			})
			a.phoneDrawerThreads(c)
		})
		ui.Box(c).Height(0.5).Background(p.hairline)
		ui.Column(c).Padding(6, 12, bottom+6, left+12).Children(func() {
			a.phoneDrawerRow(c, iconMail, "消息", func() { a.open(route{page: pageMessages}) })
			a.phoneDrawerRow(c, iconSettings, "设置", a.openSettings)
		})
	})
}

// phoneDrawerProfile is the drawer's head: the listener's avatar and name,
// which open their page, or a way to sign in.
func (a *app) phoneDrawerProfile(c *ui.Context) {
	p := a.pal
	name, hint := "立即登录", "登录后查看歌单与私信"
	if a.profile != nil {
		name, hint = a.profile.Nickname, "查看主页"
	}
	b := ui.ButtonBase(c.Key("drawer-profile")).Padding(10, 8).Radius(14).Gap(12).AlignItems(ui.Center).FocusRing(false).Label(name)
	if b.Pressed() {
		b.Background(p.press)
	}
	phonePressScale(c, b, 0.98)
	b.Children(func() {
		if a.profile != nil {
			a.avatar(c, a.profile.AvatarURL, 52, p.hover)
		} else {
			ui.Box(c).Size(52, 52).Radius(26).Center().Background(p.hover).Children(func() {
				ui.Icon(c, iconUser).Size(24, 24).TextColor(p.muted)
			})
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(18).FontWeight(700).SingleLine()
			ui.Text(c, hint).FontSize(12).TextColor(p.muted).SingleLine()
		})
		ui.Icon(c, iconForward).Size(13, 13).TextColor(p.faint)
	})
	if b.Clicked() {
		if a.profile == nil {
			a.openLogin()
			return
		}
		a.open(route{page: pageUser, id: a.profile.UserID})
	}
}

// phoneDrawerThreads lists the drawer's private-message threads, as they
// load, the first of them, and a row to see them all on their page.
func (a *app) phoneDrawerThreads(c *ui.Context) {
	p := a.pal
	convs := visibleConversations(a.msgConvs)
	switch {
	case len(convs) == 0 && a.msgPage.err != "":
		ui.Column(c).Padding(16, 0).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.msgPage.err).FontSize(13).TextColor(p.muted)
			if a.settingButton(c, "retry-messages", "重试", false).Clicked() {
				a.loadConversations(false)
			}
		})
	case len(convs) == 0 && !a.msgPage.loaded:
		s := a.pageShimmer(c)
		for i := range 5 {
			ui.Row(c.Key(i)).Height(64).PaddingX(12).Gap(12).AlignItems(ui.Center).Children(func() {
				s.bone(c, 20).Size(40, 40)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
					s.text(c, 14, 1.3).WidthPercent(boneWidth(i) * 0.5)
					s.text(c, 13, 1.3).WidthPercent(boneWidth(i + 4))
				})
			})
		}
	case len(convs) == 0:
		ui.Text(c, "还没有私信").FontSize(13).TextColor(p.muted).Padding(16, 12)
	default:
		for i := range min(len(convs), phoneDrawerRows) {
			a.conversationRow(c.Key(convs[i].Peer.UserID), &convs[i])
		}
		if len(convs) > phoneDrawerRows || a.msgPage.more {
			a.phoneDrawerRow(c, iconMail, "全部私信", func() { a.open(route{page: pageMessages}) })
		}
	}
}

// phoneDrawerRow is one of the drawer's plain rows: an icon, its title and
// a chevron.
func (a *app) phoneDrawerRow(c *ui.Context, icon *ui.SVG, title string, run func()) {
	p := a.pal
	b := ui.ButtonBase(c.Key(title)).Height(48).PaddingX(12).Radius(12).Gap(12).AlignItems(ui.Center).FocusRing(false).
		Label(title).OnClick(run)
	if b.Pressed() {
		b.Background(p.press)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(p.text)
		ui.Text(c, title).FontSize(16).Grow(1).SingleLine()
		ui.Icon(c, iconForward).Size(13, 13).TextColor(p.faint)
	})
}
