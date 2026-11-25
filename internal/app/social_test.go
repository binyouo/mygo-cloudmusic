package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Profile counts open their own relation lists, and a person in one opens
// their user page.
func TestUserRelationPages(t *testing.T) {
	oldFollows, oldFolloweds := userFollows, userFolloweds
	defer func() { userFollows, userFolloweds = oldFollows, oldFolloweds }()
	userFollows = func(uid int64, limit, offset int) ([]netease.UserRelation, bool, error) {
		return nil, false, nil
	}
	userFolloweds = func(uid int64, limit int, before int64) ([]netease.UserRelation, int64, bool, error) {
		return nil, 0, false, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	a.users[42] = &userData{user: &netease.User{UserID: 42, Nickname: "音乐人", Follows: 3, Followeds: 4}}
	a.open(route{page: pageUser, id: 42})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("3 关注"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageRelations, id: 42, relation: relationFollowing}) {
		t.Fatalf("following route %+v", a.route)
	}

	key := relationKey{uid: 42, kind: relationFollowing}
	st := a.relationState(key)
	st.page.loaded = true
	st.items = []netease.UserRelation{{User: netease.User{UserID: 8, Nickname: "朋友", Signature: "签名"}}}
	tt.Frame()
	if err := tt.Click("朋友"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageUser, id: 8}) {
		t.Fatalf("person route %+v", a.route)
	}
}

// A follow button changes its row at once, ignores repeats while pending,
// and a failed request puts the row back.
func TestUserRelationFollowRollback(t *testing.T) {
	oldFollows, oldFollow := userFollows, followUser
	defer func() { userFollows, followUser = oldFollows, oldFollow }()
	userFollows = func(uid int64, limit, offset int) ([]netease.UserRelation, bool, error) {
		return nil, false, nil
	}
	calls := make(chan bool, 2)
	followUser = func(uid int64, follow bool) error {
		calls <- follow
		return nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听友"}
	key := relationKey{uid: 1, kind: relationFollowing}
	st := a.relationState(key)
	st.page.loaded = true
	st.items = []netease.UserRelation{{User: netease.User{UserID: 8, Nickname: "朋友"}}}
	a.open(route{page: pageRelations, id: 1, relation: relationFollowing})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("关注"); err != nil {
		t.Fatal(err)
	}
	if !st.items[0].Followed || !st.pending[8] {
		t.Fatalf("not optimistic: %+v pending %v", st.items[0], st.pending)
	}
	if got := wait(t, calls, "the follow request"); !got {
		t.Fatal("requested unfollow instead of follow")
	}
	tt.Frame()
	if err := tt.Click("取消关注"); err == nil {
		t.Fatal("pending row still offered a follow button")
	}
	a.finishUserFollow(key, 8, false, errors.New("offline"))
	if st.items[0].Followed || st.pending[8] {
		t.Fatalf("failed follow did not roll back: %+v pending %v", st.items[0], st.pending)
	}
}
