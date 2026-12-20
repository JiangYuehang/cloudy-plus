package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// A song NetEase will not serve is still the player's to try: the press
// runs what plays it rather than stopping at a word about VIP, so that
// the sites the app falls back to may serve it.
func TestGreySongIsTried(t *testing.T) {
	a := newTestApp()
	called := false
	tr := netease.Track{ID: 19, Name: "VIP song", Fee: 1}
	a.playGrey([]netease.Track{tr}, 0, func() { called = true })
	if !called {
		t.Fatal("press on a grey song did not ask the player to try it")
	}
	if !tryable(&tr) {
		t.Fatal("a VIP song is not tryable")
	}
}
