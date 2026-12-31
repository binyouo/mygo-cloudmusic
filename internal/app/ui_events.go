package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// artistEvents lists what an artist posted, a page at a time.
func (a *app) artistEvents(c *ui.Context, d *artistData) {
	if d.profile.AccountID == 0 {
		a.empty(c, "这位歌手还没有自己的账号，没有动态")
		return
	}
	ui.Column(c).Children(func() {
		for i := range d.events {
			a.event(c.Key(d.events[i].ID), &d.events[i])
		}
		id := d.profile.ID
		a.pageFoot(c, &d.eventsPage, func() { a.loadEvents(id) })
		if d.eventsPage.loaded && len(d.events) == 0 {
			a.empty(c, "暂无动态")
		}
	})
}

// event is a post: who posted it, when, what it says, its pictures and
// what it shares, which opens its page.
func (a *app) event(c *ui.Context, e *netease.Event) {
	p := a.pal
	ui.Column(c).Gap(12).Padding(20, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).Children(func() {
		who := ui.ButtonBase(c.Key("who")).Gap(12).AlignItems(ui.Center).FocusRing(false).
			Label(e.User.Nickname).Disabled(e.User.UserID == 0)
		who.Children(func() {
			a.cover(c, e.User.AvatarURL, 120, 40, 20)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, e.User.Nickname).FontSize(14).FontWeight(600).SingleLine()
				ui.Text(c, time.UnixMilli(e.Time).Format("2006-01-02 15:04")).FontSize(12).TextColor(p.muted)
			})
		})
		if who.Clicked() {
			a.open(route{page: pageUser, id: e.User.UserID})
		}
		ct := &e.Content
		if msg := strings.TrimSpace(ct.Msg); msg != "" {
			ui.Text(c, msg).FontSize(14).LineHeight(1.6)
		}
		if ct.Forwarded != "" {
			ui.Text(c, ct.Forwarded).FontSize(13).LineHeight(1.5).TextColor(p.muted).Padding(10, 12).Radius(8).Background(p.hover)
		}
		if len(e.Pictures) > 0 {
			grid := ui.Grid(c.Key("pics")).Columns(3).Gap(8).MaxWidth(480)
			if a.phone {
				origins := ui.Local(grid, "pic-origins", func() []ui.Rect { return nil })
				if len(*origins) != len(e.Pictures) {
					*origins = make([]ui.Rect, len(e.Pictures))
				}
				urls := make([]string, len(e.Pictures))
				for i, pic := range e.Pictures {
					urls[i] = pic.SquareURL
				}
				grid.Children(func() {
					for i, pic := range e.Pictures {
						idx := i
						thumb := ui.ButtonBase(c.Key(idx)).AspectRatio(1).Radius(8).FocusRing(false).
							Label(fmt.Sprintf("动态图片 %d", idx+1))
						phonePressScale(c, thumb, 0.96)
						mKey := phonePhotoMatch{eventID: e.ID, idx: idx}
						if a.phoneClaimMatch(mKey) {
							thumb.Transition(ui.ElementTransition{
								Match:        mKey,
								Fly:          true,
								ScaleContent: true,
								Animation:    &phoneFullExpandAnim,
							})
						}
						if b := thumb.Bounds(); b.W > 0 {
							(*origins)[idx] = b
							if a.phonePhotoGallery != nil && a.phonePhotoGallery.eventID == e.ID && idx < len(a.phonePhotoGallery.origins) {
								a.phonePhotoGallery.origins[idx] = b
							}
						}
						thumb.Children(func() { a.coverFill(c, pic.SquareURL, 400, 8) })
						if thumb.Clicked() {
							if b := thumb.Bounds(); b.W > 0 {
								(*origins)[idx] = b
							}
							a.openPhonePhotoGallery(e.ID, urls, idx, slices.Clone(*origins))
						}
					}
				})
			} else {
				grid.Children(func() {
					for i, pic := range e.Pictures {
						thumb := ui.ButtonBase(c.Key(i)).AspectRatio(1).Radius(8).FocusRing(false).
							Label(fmt.Sprintf("动态图片 %d", i+1))
						hovered := thumb.Hovered()
						thumb.Children(func() {
							a.coverFill(c, pic.SquareURL, 400, 8)
							if hovered {
								ui.Box(c.Key("shade")).Fill().Radius(8).PassThrough().Background(ui.RGBA(0, 0, 0, 0.14))
							}
						})
						if thumb.Clicked() {
							a.photos = photoViewer{open: true, pics: e.Pictures, index: i}
						}
					}
				})
			}
		}
		switch {
		case ct.Song != nil:
			// A song has no page: its album's shows it.
			s := ct.Song
			a.shared(c, s.Name, "单曲 · "+s.ArtistNames(), s.Album.PicURL, route{page: pageAlbum, id: s.Album.ID})
		case ct.Album != nil:
			a.shared(c, ct.Album.Name, "专辑 · "+ct.Album.ArtistNames(), ct.Album.PicURL, route{page: pageAlbum, id: ct.Album.ID})
		case ct.Playlist != nil:
			a.shared(c, ct.Playlist.Name, "歌单 · "+ct.Playlist.Creator.Nickname, ct.Playlist.Cover(), route{page: pagePlaylist, id: ct.Playlist.ID})
		case ct.Artist != nil:
			a.shared(c, ct.Artist.Name, "歌手", ct.Artist.Avatar, route{page: pageArtist, id: ct.Artist.ID})
		case ct.Video:
			ui.Text(c, "分享了视频，暂不支持在应用内观看").FontSize(12.5).TextColor(p.muted)
		}
		a.eventActions(c, e)
		if !a.phone && a.eventCommentOpen == e.ID {
			a.eventCommentPanel(c, e)
		}
	})
}

// eventActions is the row under a post. Only the like is writable here;
// comments and shares still report their counts ahead of the comment UI.
func (a *app) eventActions(c *ui.Context, e *netease.Event) {
	p := a.pal
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		label := fmt.Sprintf("%s 赞", count(e.Info.LikedCount))
		icon, color := iconThumb, p.muted
		if e.Liked {
			icon, color = iconThumbFill, p.accent
		}
		like := ui.ButtonBase(c.Key("like")).Height(30).PaddingX(6).Gap(5).Radius(8).AlignItems(ui.Center).FocusRing(false).
			Label(label).Disabled(e.ThreadID == "")
		if !a.phone && like.Hovered() {
			like.Background(p.hover)
		}
		if a.phone && like.Pressed() {
			like.Background(p.press)
		}
		like.Children(func() {
			ui.Icon(c, icon).Size(15, 15).TextColor(color)
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(color).SingleLine()
		})
		if like.Clicked() {
			a.toggleEventLike(e)
		}
		commentLabel := fmt.Sprintf("%s 评论", count(e.Info.CommentCount))
		comments := ui.ButtonBase(c.Key("comments")).Height(30).PaddingX(6).Gap(5).Radius(8).AlignItems(ui.Center).FocusRing(false).
			Label(commentLabel).Disabled(e.ThreadID == "")
		if !a.phone && comments.Hovered() {
			comments.Background(p.hover)
		}
		if a.phone && comments.Pressed() {
			comments.Background(p.press)
		}
		comments.Children(func() {
			ui.Icon(c, iconComment).Size(15, 15).TextColor(p.muted)
			ui.Text(c, commentLabel).FontSize(12).FontWeight(500).TextColor(p.muted).SingleLine()
		})
		if comments.Clicked() {
			a.openEventComments(e)
		}
		ui.Text(c, fmt.Sprintf("%s 转发", count(e.Info.ShareCount))).FontSize(12).TextColor(p.muted).SingleLine()
	})
}

// eventCommentPanel is the desktop's inline discussion under its post.
func (a *app) eventCommentPanel(c *ui.Context, e *netease.Event) {
	cs := a.eventComments(e)
	ui.Column(c.Key("event-comments")).Margin(8, 0, 0, 0).Radius(12).Background(a.pal.hover.Alpha(0.45)).Padding(4, 4, 8, 4).Children(func() {
		a.commentEditor(c.Key("editor"), cs, "动态评论", "写下你的评论…", "发表评论", func() { a.publishComment(cs) })
		a.commentList(c, cs)
	})
}

// phoneEventComments is the phone's bottom-sheet discussion of the open event.
func (a *app) phoneEventComments(c *ui.Context) {
	id := a.eventCommentOpen
	if !a.phone || id == 0 {
		return
	}
	cs := a.eventCommentStates[id]
	if cs == nil {
		a.closeEventComments()
		return
	}
	a.phoneBottomSheetKeyed(c, "event-comments", "评论", 0, false, a.closeEventComments, nil, nil, func() {
		ui.Scroll(c.Key("thread")).Grow(1).MinHeight(0).TrackScroll(&cs.scroll).Children(func() {
			ui.Column(c).Gap(2).Children(func() { a.commentList(c, cs) })
		})
		a.commentEditor(c.Key("editor"), cs, "动态评论", "写下你的评论…", "发表评论", func() { a.publishComment(cs) })
	})
}

// shared is what an event shares, as a card that opens its page, if it
// has one.
func (a *app) shared(c *ui.Context, name, sub, pic string, r route) {
	p := a.pal
	card := ui.ButtonBase(c.Key("shared")).Gap(12).Padding(8).Radius(10).AlignItems(ui.Center).Background(p.hover).
		FocusRing(false).Label(name).Disabled(r.id == 0).MaxWidth(480)
	if card.Hovered() {
		card.Background(p.press)
	}
	card.Children(func() {
		a.cover(c, pic, 120, 44, 6)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(13.5).FontWeight(600).SingleLine()
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine()
		})
	})
	if card.Clicked() {
		a.open(r)
	}
}
