package netease

import "testing"

// A message's content string holds words, a card of what it shares, or a
// push's link: the reader picks them out however the sender spelled them.
func TestDecodeMessage(t *testing.T) {
	c := decodeMessage(`{"msg":"新歌上线了","type":1}`)
	if c.Text != "新歌上线了" || c.HasCard() {
		t.Fatalf("text: %+v", c)
	}
	// An artist's push: words, a caption and cover, and where it points.
	c = decodeMessage(`{"msg":"您关注的歌手发布了新专辑《梦》","type":19,"title":"新专辑","subTitle":"薛之谦","coverPic":"p","promotionUrl":"orpheus://album?aid=99"}`)
	if c.AlbumID != 99 || c.Pic != "p" || c.Title != "新专辑" || c.Sub != "薛之谦" || !c.HasCard() {
		t.Fatalf("push: %+v", c)
	}
	c = decodeMessage(`{"msg":"听这首","title":"分享单曲","song":{"id":7,"name":"演员","artists":[{"name":"薛之谦"}],"album":{"id":2,"picUrl":"ap"}}}`)
	if c.SongID != 7 || c.Name != "演员" || c.Title != "分享单曲" || c.Pic != "ap" || c.Sub != "薛之谦" {
		t.Fatalf("song: %+v", c)
	}
	c = decodeMessage(`{"msg":"","title":"分享专辑","album":{"id":9,"name":"boy","artist":{"name":"2hollis"},"picUrl":"al"}}`)
	if c.AlbumID != 9 || c.Name != "boy" || c.Title != "分享专辑" || c.Pic != "al" || c.Sub != "2hollis" {
		t.Fatalf("album: %+v", c)
	}
	c = decodeMessage(`{"msg":"","type":11,"mv":{"id":3,"name":"v","imgurl":"m"}}`)
	if c.MVID != 3 || c.Name != "v" || c.Pic != "m" || c.Text != "" {
		t.Fatalf("mv: %+v", c)
	}
	// A share wraps its card's JSON inside its own "msg" string: the card
	// is what shows, not the JSON that carried it.
	c = decodeMessage(`{"msg":"{\"id\":7,\"name\":\"演员\"}","title":"分享单曲","type":18}`)
	if c.Text != "" || c.Title != "分享单曲" || c.Name != "演员" {
		t.Fatalf("nested: %+v", c)
	}
	if c := decodeMessage("就是一句话"); c.Text != "就是一句话" {
		t.Fatalf("plain %q", c.Text)
	}
}

// applyLink reads the page an orpheus or web link names, whichever form
// the push spells its id by.
func TestApplyLink(t *testing.T) {
	var c MessageContent
	c.Link = "orpheus://song?id=12"
	c.applyLink()
	if c.SongID != 12 {
		t.Fatalf("orpheus song: %+v", c)
	}
	c = MessageContent{Link: "https://music.163.com/playlist?id=34"}
	c.applyLink()
	if c.PlaylistID != 34 {
		t.Fatalf("web playlist: %+v", c)
	}
	c = MessageContent{Link: "orpheus://playlist?pid=56"}
	c.applyLink()
	if c.PlaylistID != 56 {
		t.Fatalf("orpheus pid: %+v", c)
	}
}
