package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The home page's sections keep the order chosen, unknown ids dropped and
// those added since where they come by default; one shows at least, and
// they go back as they were (#228).
func TestHomeSectionsSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	s := &a.settings
	if got := s.homeOrder(); !slices.Equal(got, []string{"daily", "radar"}) || !s.homeDefault() {
		t.Fatalf("default order %v", got)
	}
	s.HomeOrder = []string{"radar", "gone", "daily", "radar"}
	if got := s.homeOrder(); !slices.Equal(got, []string{"radar", "daily"}) {
		t.Errorf("order %v: want those unknown dropped, those not named where they come", got)
	}
	a.setHomeShown("daily", false)
	a.setHomeShown("radar", false)
	if !s.homeOn("radar") || s.homeShown() != 1 {
		t.Errorf("the last section hid: %d shown", s.homeShown())
	}
	// Settings saying all hide, as by hand, show all.
	s.HomeHidden = []string{"daily", "radar"}
	if s.homeShown() != 2 {
		t.Errorf("all hidden by hand: %d shown", s.homeShown())
	}
	a.homeReorder([]string{"radar", "daily"})
	if s.homeDefault() {
		t.Error("reordered, still as at first")
	}
	a.resetHome()
	if !s.homeDefault() {
		t.Errorf("back as at first: order %v, hidden %v", s.homeOrder(), s.HomeHidden)
	}
}

// The home page's sections this build has are 今日为你推荐 and 私人雷达: 官方
// 榜单 and 推荐歌单 are left out, as the listener's build has them out.
func TestHomePageOrdersSections(t *testing.T) {
	ids := make([]string, 0, len(homeSections))
	for _, sec := range homeSections {
		if sec.id == "charts" || sec.id == "playlists" {
			t.Errorf("home section %q: left out of this build", sec.id)
		}
		ids = append(ids, sec.id)
	}
	if !slices.Equal(ids, []string{"daily", "radar"}) {
		t.Errorf("home sections %v", ids)
	}
}

// With NM_FRAMES set, saves the settings' list of the home page's sections,
// changed, in both themes.
func TestHomeSectionsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		accentHome(a)
		a.settings.HomeOrder = []string{"charts", "daily", "radar", "playlists"}
		a.settings.HomeHidden = []string{"radar"}
		a.homeDrawer = true
		a.openSettingsAt(settingsHome)
		tt := ui.NewTester(a.view, 1280, 900)
		tt.SetDark(dark)
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, "home-sections-"+theme+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
