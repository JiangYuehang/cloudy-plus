package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qq"

	"github.com/egoist/mygo/ui"
)

// qqPage and neteasePage are how many songs each source lists at most:
// a search lists both, the one after the other.
const (
	qqPage      = 8
	neteasePage = 8
)

// qqHits is what QQ Music found for a search: the songs it could resolve
// a stream and lyrics for, which the player plays as NetEase's own.
type qqHits struct {
	query   string
	tracks  []netease.Track
	err     string
	loading bool
}

// loadQQ searches QQ Music for q, whose songs are the ones a search
// lists. A search answered after another was asked for is dropped.
func (a *app) loadQQ(q string) {
	a.qq = qqHits{query: q, loading: true}
	gen := a.accountGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		songs, err := qq.Search(ctx, q, qqPage)
		a.post(func() {
			if gen != a.accountGen || a.qq.query != q {
				return
			}
			a.qq.loading = false
			if err != nil {
				msg := "QQ 音乐暂时搜不到，稍后再试"
				if strings.Contains(err.Error(), "频繁") {
					msg = "QQ 音乐请求太频繁，歇一分钟再搜"
				}
				a.qq.err = msg
				return
			}
			tracks := make([]netease.Track, 0, len(songs))
			for _, s := range songs {
				tracks = append(tracks, netease.Track{
					ID:       qqID(s.MID),
					Name:     s.Title,
					Artists:  []netease.Artist{{Name: s.Singer}},
					Album:    netease.Album{Name: "QQ音乐", PicURL: s.Cover},
					Duration: s.Duration.Milliseconds(),
					ExtURL:   s.URL,
					ExtType:  s.Type,
					ExtSize:  s.Size,
					ExtLRC:   s.LRC,
				})
			}
			a.qq.tracks = tracks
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

// searchSongs lists what a search found: NetEase's songs, then QQ Music's,
// which the search adds as its own answer arrives.
func (a *app) searchSongs(r route, d *searchData) []netease.Track {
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
	return fmt.Sprintf("搜索 · 找到 %d 首（网易云 %d + QQ 音乐 %d）",
		len(a.searchSongs(r, d)), min(neteasePage, len(d.res.Songs)), len(a.qq.tracks))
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
