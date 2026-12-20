package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qq"

	"github.com/egoist/mygo/ui"
)

// qqPage and neteasePage are how many songs each source lists at most: a
// search lists both, the one after the other. QQ Music is asked for a few,
// as its search is a page of songs the player resolves one at a time.
const (
	qqPage      = 5
	neteasePage = 10
)

// qqSearchFor is how long what QQ Music found for a query is kept: the
// site counts the requests it answers, and a search searched again asks
// for the same thing. qqSearchedKeep is how many searches are kept at most.
const (
	qqSearchFor    = 10 * time.Minute
	qqSearchedKeep = 24
)

// qqCached is what a search of QQ Music found, and when.
type qqCached struct {
	tracks []netease.Track
	at     time.Time
}

// qqHits is what QQ Music found for a search: the songs it lists, which
// the player plays as NetEase's own.
type qqHits struct {
	query   string
	tracks  []netease.Track
	err     string
	loading bool
}

// loadQQ searches QQ Music for q, whose songs are the ones a search lists.
// A search answered after another was asked for is dropped.
func (a *app) loadQQ(q string) {
	if c, ok := a.qqSearched[q]; ok && len(c.tracks) > 0 && time.Since(c.at) < qqSearchFor {
		a.qq = qqHits{query: q, tracks: c.tracks}
		return
	}
	a.qq = qqHits{query: q, loading: true}
	gen := a.accountGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		songs, err := qq.Search(ctx, q, qqPage)
		a.post(func() {
			if gen != a.accountGen || a.qq.query != q {
				return
			}
			a.qq.loading = false
			if err != nil {
				a.qq.err = "QQ 音乐暂时搜不到，稍后再试"
				return
			}
			tracks := qqTracksOf(songs)
			a.qq.tracks = tracks
			if len(tracks) == 0 {
				return
			}
			if a.qqSearched == nil {
				a.qqSearched = map[string]qqCached{}
			}
			if len(a.qqSearched) >= qqSearchedKeep {
				// Started over rather than growing with every search of a
				// long session: each keeps a handful of songs.
				clear(a.qqSearched)
			}
			a.qqSearched[q] = qqCached{tracks: tracks, at: time.Now()}
		})
	}()
}

// qqID is the ID a QQ Music song plays under: negative, so that it never
// takes a NetEase song's, and the same for the same song, so that the
// cache keeps what it plays.
func qqID(mid string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(mid))
	return -int64(h.Sum64()%1e15) - 1
}

// searchTracks lists what a search found: NetEase's songs, then QQ Music's,
// which the search adds as its own answer arrives.
func (a *app) searchTracks(r route, d *searchData) []netease.Track {
	own := d.res.Songs
	if len(own) > neteasePage {
		own = own[:neteasePage]
	}
	if a.qq.query != r.query || len(a.qq.tracks) == 0 {
		return own
	}
	merged := make([]netease.Track, 0, len(own)+len(a.qq.tracks))
	merged = append(merged, own...)
	merged = append(merged, a.qq.tracks...)
	return merged
}

// searchSub is what the search's heading says it found.
func (a *app) searchSub(r route, d *searchData, kind string) string {
	if a.qq.query != r.query {
		return kind
	}
	if a.qq.loading {
		return "搜索 · 正在搜索 QQ 音乐"
	}
	own := min(neteasePage, len(d.res.Songs))
	if a.qq.err != "" {
		return fmt.Sprintf("搜索 · 找到 %d 首（网易云 %d + QQ 音乐暂不可用）", own, own)
	}
	return fmt.Sprintf("搜索 · 找到 %d 首（网易云 %d + QQ 音乐 %d）", own+len(a.qq.tracks), own, len(a.qq.tracks))
}

// qqNote says how the search of QQ Music went, under its songs: that it
// is still to come, why it found none, or nothing once it shows them.
func (a *app) qqNote(c *ui.Context, r route, d *searchData) {
	if a.qq.query != r.query {
		a.pageFoot(c, &d.page, func() { a.moreResults(r, d) })
		a.searchEmpty(c, d)
		return
	}
	text := ""
	switch {
	case a.qq.loading:
		text = "QQ 音乐正在搜索…"
	case a.qq.err != "":
		text = a.qq.err
	case len(a.qq.tracks) == 0 && len(d.res.Songs) == 0:
		text = "没有找到相关结果"
	}
	if text == "" {
		return
	}
	ui.Row(c).Padding(18, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(12.5).TextColor(a.pal.muted)
	})
}
