package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// albumDetail loads an album from NetEase; tests replace it.
var (
	albumDetail    = netease.AlbumDetail
	albumDynamic   = netease.AlbumDynamic
	subscribeAlbum = netease.SubscribeAlbum
)

// albumData is what the app has of an album.
type albumData struct {
	album           *netease.AlbumProfile
	loading         bool
	err             string
	activity        *netease.AlbumActivity
	activityLoading bool
	activityErr     string
	subscribing     bool
	tab             int
	comments        commentState
}

func (a *app) loadAlbum(id int64) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{comments: commentState{thread: fmt.Sprintf("R_AL_3_%d", id)}}
		a.albums[id] = d
	}
	if d.activity == nil && !d.activityLoading {
		a.loadAlbumActivity(id, d)
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	detail := albumDetail
	go func() {
		al, err := detail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
		})
	}()
}

// Counts failing to load leave the album and its songs available.
func (a *app) loadAlbumActivity(id int64, d *albumData) {
	if d.activityLoading {
		return
	}
	d.activityLoading, d.activityErr = true, ""
	dynamic := albumDynamic
	go func() {
		activity, err := dynamic(id)
		a.post(func() {
			d.activityLoading = false
			if err != nil {
				d.activityErr = "收藏数加载失败"
				return
			}
			d.activity = activity
		})
	}()
}

func (a *app) albumPage(c *ui.Context) {
	id := a.route.id
	d := a.albums[id]
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadAlbum(id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	if !a.phone && d.tab == 1 {
		a.scrollPage(c, func() {
			a.albumHeader(c, d)
			a.albumComments(c, d)
		})
		return
	}
	a.trackRows(c, d.album.Songs, false, func(c *ui.Context) { a.albumHeader(c, d) })
}

func (a *app) albumHeader(c *ui.Context, d *albumData) {
	al := d.album
	if a.phone {
		a.albumPhoneHeader(c, d)
		return
	}
	p := a.pal
	commentLabel := "评论"
	if d.comments.loaded {
		commentLabel += " " + count(d.comments.total)
	} else if d.activity != nil {
		commentLabel += " " + count(d.activity.CommentCount)
	}
	a.detailHeader(c).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, al.PicURL, 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, "专辑").FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, al.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(c).FontSize(13).TextColor(p.muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					a.link(c.Key(i), ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(c, meta)
			})
			if d.activityErr != "" {
				if ui.ButtonBase(c.Key("activity-retry")).Label("重试收藏数").Children(func() {
					ui.Text(c, d.activityErr+"，重试").FontSize(12).TextColor(p.muted)
				}).Clicked() {
					a.loadAlbumActivity(al.ID, d)
				}
			}
			if d := strings.TrimSpace(al.Description); d != "" {
				ui.Text(c, strings.ReplaceAll(d, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(c).Wrap().Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueueFrom(al.Songs, 0, player.QueueSource{Kind: "album", ID: al.ID})
				}
				icon, label, action := iconPlus, "收藏", "收藏专辑"
				if d.activity != nil {
					if d.activity.IsSub {
						icon, label, action = iconCheck, "已收藏", "取消收藏专辑"
					}
					label += " " + count(d.activity.SubCount)
				}
				if pillButton(c.Key("subscribe"), icon, label, p.hover.Over(p.bg), p.text).
					Label(action).Disabled(d.subscribing || a.profile != nil && (d.activity == nil || d.activityLoading)).Clicked() {
					a.toggleAlbumSubscription(d)
				}
				if a.phone {
					pillButton(c.Key("comments"), iconComment, commentLabel, p.hover.Over(p.bg), p.text).
						Label("查看专辑评论").Height(44).OnClick(func() {
						a.phoneAlbumID = al.ID
						a.loadAlbumComments(d)
					})
				}
			})
		})
	})
	if a.phone {
		return
	}
	ui.Row(c).Margin(0, 0, 18, 0).Children(func() {
		if segmented(c.Key("album-tabs"), &d.tab, "歌曲", commentLabel) && d.tab == 1 {
			a.loadAlbumComments(d)
		}
	})
}

func (a *app) loadAlbumComments(d *albumData) {
	cs := &d.comments
	if cs.loaded {
		return
	}
	if cs.thread == "" {
		cs.thread = fmt.Sprintf("R_AL_3_%d", d.album.ID)
	}
	a.loadComments(cs)
}

func (a *app) phoneAlbumComments(c *ui.Context) {
	id := a.phoneAlbumID
	if id == 0 {
		return
	}
	d := a.albums[id]
	if a.route != (route{page: pageAlbum, id: id}) || a.nowPlaying || d == nil || d.album == nil {
		a.phoneAlbumID = 0
		return
	}
	a.phoneBottomSheet(c.Key(id), "专辑评论", 0, false, func() { a.phoneAlbumID = 0 }, nil, nil, func() {
		ui.Scroll(c.Key("thread")).Grow(1).MinHeight(0).TrackScroll(&d.comments.scroll).Children(func() {
			ui.Column(c).Gap(2).Children(func() { a.albumCommentList(c, &d.comments) })
		})
		a.albumCommentEditor(c.Key("editor"), d)
	})
}

// Collecting is optimistic, but a second click waits for the request to finish.
func (a *app) toggleAlbumSubscription(d *albumData) {
	if d.subscribing {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	if d.album == nil || d.activity == nil || d.activityLoading {
		return
	}
	before := *d.activity
	d.activity.IsSub, d.subscribing = !before.IsSub, true
	if d.activity.IsSub {
		d.activity.SubCount++
	} else {
		d.activity.SubCount = max(0, d.activity.SubCount-1)
	}
	id, sub, uid := d.album.ID, d.activity.IsSub, a.profile.UserID
	subscribe := subscribeAlbum
	go func() {
		err := subscribe(id, sub)
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.albums[id] != d {
				return
			}
			a.albumSubscribed(d, before, err)
		})
	}()
}

func (a *app) albumSubscribed(d *albumData, before netease.AlbumActivity, err error) {
	d.subscribing = false
	if err == nil && a.phone {
		a.updateSubscribedAlbum(*d.album, d.activity.IsSub)
	}
	switch {
	case err != nil:
		*d.activity = before
		a.toast = "操作失败，请稍后再试"
	case d.activity.IsSub:
		a.toast = "已收藏专辑"
	default:
		a.toast = "已取消收藏专辑"
	}
}

// albumComments keeps its thread separate from the song Now Playing shows.
func (a *app) albumComments(c *ui.Context, d *albumData) {
	ui.Column(c.Key("album-comments")).Gap(2).Children(func() {
		a.albumCommentEditor(c.Key("editor"), d)
		a.albumCommentList(c, &d.comments)
	})
}

func (a *app) albumCommentList(c *ui.Context, cs *commentState) {
	a.commentList(c, cs)
}

// commentList renders a thread's hot and latest rows, pagination, errors
// and empty state for the shared composer underneath or above it.
func (a *app) commentList(c *ui.Context, cs *commentState) {
	p := a.pal
	if len(cs.hot) > 0 {
		commentHeading(c, "精彩评论", p.text)
		for i := range cs.hot {
			a.commentRow(c.Key(commentKey{true, cs.hot[i].ID}), &cs.hot[i], c.Now(), cs)
		}
	}
	if len(cs.latest) > 0 {
		commentHeading(c, "最新评论 "+count(cs.total), p.text)
		for i := range cs.latest {
			a.commentRow(c.Key(commentKey{false, cs.latest[i].ID}), &cs.latest[i], c.Now(), cs)
		}
	}
	if cs.loading {
		commentSkeleton(c.Key("loading"), a.pageShimmer(c), 3)
		return
	}
	switch {
	case cs.err != "":
		ui.Row(c).Gap(12).Padding(24, 12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, cs.err).FontSize(13).TextColor(p.muted)
			if a.settingButton(c, "retry", "重试", false).Clicked() {
				a.loadComments(cs)
			}
		})
	case cs.loaded && cs.more:
		if a.settingButton(c, "more", "加载更多评论", false).AlignSelf(ui.Center).Margin(20, 0).Clicked() {
			a.loadComments(cs)
		}
	case cs.loaded && len(cs.latest) == 0 && len(cs.hot) == 0:
		a.empty(c, "还没有评论")
	case cs.loaded:
		a.empty(c, "没有更多评论了")
	}
}

// albumCommentEditor keeps a draft with its album, including when sending fails.
func (a *app) albumCommentEditor(c *ui.Context, d *albumData) {
	a.commentEditor(c, &d.comments, "专辑评论", "说说你对这张专辑的感受…", "发表评论", func() { a.publishAlbumComment(d) })
}

// commentEditor is the composer shared by album and event discussions:
// reply target, draft, phone input row and desktop send button included.
func (a *app) commentEditor(c *ui.Context, cs *commentState, label, placeholder, sendLabel string, publish func()) {
	p := a.pal
	editor := ui.Column(c).Gap(10).Padding(12)
	if a.phone {
		editor.Gap(5).Padding(6, 2, 2, 2).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(p.hairline)
	}
	editor.Children(func() {
		if a.profile == nil {
			login := pillButton(c.Key("login"), iconComment, "登录后发表评论", p.hover, p.text)
			if a.phone {
				login.Height(44)
			}
			if login.Clicked() {
				a.openLogin()
			}
			return
		}
		if cs.replyID != 0 {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				target := ui.Text(c, "回复 @"+cs.replyTo).FontSize(12.5).TextColor(p.muted)
				cancel := ui.ButtonBase(c.Key("cancel-reply")).Disabled(cs.sending).Label("取消回复")
				if a.phone {
					target.SingleLine().Shrink(1).MinWidth(0)
					cancel.MinWidth(44).MinHeight(44).Center()
				}
				if cancel.Children(func() {
					ui.Text(c, "取消").FontSize(12).TextColor(p.muted)
				}).Clicked() {
					cs.replyID, cs.replyTo = 0, ""
				}
			})
		}
		if a.phone {
			ui.Row(c.Key("compose")).Gap(8).AlignItems(ui.Center).Children(func() {
				commentInput(c, cs, placeholder, label).Label(label + "正文").MinHeight(46).Height(46).Grow(1).MinWidth(0)
				a.commentSend(c, cs, "发送", publish).MinHeight(44)
			})
			if cs.sendErr != "" {
				ui.Text(c, cs.sendErr).FontSize(12).TextColor(p.muted)
			}
			return
		}
		commentInput(c, cs, placeholder, label).Height(88)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if cs.sendErr != "" {
				ui.Text(c, cs.sendErr).FontSize(12).TextColor(p.muted).Grow(1)
			} else {
				ui.Spacer(c)
			}
			a.commentSend(c, cs, sendLabel, publish)
		})
	})
}

func commentInput(c *ui.Context, cs *commentState, placeholder, label string) ui.Element {
	return ui.TextArea(c.Key("draft"), &cs.draft).Bind(&cs.editor).ReadOnly(cs.sending).
		Placeholder(placeholder).Label(label)
}

func (a *app) commentSend(c *ui.Context, cs *commentState, label string, publish func()) ui.Element {
	if cs.sending {
		label = "正在发送…"
	}
	return a.settingButton(c, "send", label, cs.sending || cs.loading || strings.TrimSpace(cs.draft) == "").
		OnClick(publish)
}

func (a *app) publishAlbumComment(d *albumData) {
	a.publishComment(&d.comments)
}

// publishComment sends a discussion's draft, or its reply where one is
// chosen. The state keeps both until commentSent knows whether it landed.
func (a *app) publishComment(cs *commentState) {
	if cs.sending || cs.loading || strings.TrimSpace(cs.draft) == "" {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	thread, text, reply := cs.thread, strings.TrimSpace(cs.draft), cs.replyID
	cs.sending, cs.sendErr = true, ""
	send := sendComment
	go func() {
		cm, err := send(thread, text, reply)
		a.post(func() { a.commentSent(cs, cm, err) })
	}()
}

// commentSent settles a sent comment: failure keeps the draft and reply
// target for a retry, success prepends it or reloads when NetEase echoes no row.
func (a *app) commentSent(cs *commentState, cm *netease.Comment, err error) {
	cs.sending = false
	if err != nil {
		cs.sendErr = "发送失败，请稍后重试"
		return
	}
	cs.draft, cs.replyID, cs.replyTo, cs.sendErr = "", 0, "", ""
	a.noteEventCommentSent(cs)
	if cm != nil && cm.ID != 0 {
		cs.latest = append([]netease.Comment{*cm}, cs.latest...)
		cs.total++
		cs.offset++
		cs.loaded = true
	} else {
		cs.hot, cs.latest, cs.offset, cs.loaded = nil, nil, 0, false
		a.loadComments(cs)
	}
	a.toast = "评论已提交"
}

// albumCommentSent is the established name of commentSent in the album tests.
func (a *app) albumCommentSent(cs *commentState, cm *netease.Comment, err error) {
	a.commentSent(cs, cm, err)
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, albums []netease.AlbumProfile) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.albumCard(c.Key(albums[i].ID), &albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(c *ui.Context, al *netease.AlbumProfile) {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(al.Name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() { a.coverFill(c, al.PicURL, 400, 10) })
		ui.Text(c, al.Name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
	})
	if card.Clicked() {
		a.open(route{page: pageAlbum, id: al.ID})
	}
}
