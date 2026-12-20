package app

import (
	"context"
	"strings"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qq"
)

// qqArtistState is what the app holds of a singer QQ Music lists: their
// page, the songs it plays first, and their albums.
type qqArtistState struct {
	loading bool
	artist  *qq.Artist
	songs   []qq.Song
	albums  []qq.Album
	err     string
}

// qqAlbumState is one of their albums, with its songs.
type qqAlbumState struct {
	loading bool
	album   *qq.Album
	err     string
}

// These ask QQ Music for a singer and their songs, and resolve a song's
// stream; tests replace them.
var (
	qqFindArtist  = qq.FindArtist
	qqArtistSongs = qq.ArtistSongs
	qqResolve     = qq.Resolve
)

// openQQArtist opens a singer's page as QQ Music has it.
func (a *app) openQQArtist(mid string) {
	if mid == "" {
		return
	}
	a.openPage(route{page: pageQQArtist, mid: mid})
}

// openQQAlbum opens one of their albums.
func (a *app) openQQAlbum(mid string) {
	if mid == "" {
		return
	}
	a.openPage(route{page: pageQQAlbum, mid: mid})
}

func (a *app) qqArtistOf(mid string) *qqArtistState {
	if a.qqArtists == nil {
		a.qqArtists = map[string]*qqArtistState{}
	}
	st := a.qqArtists[mid]
	if st == nil {
		st = &qqArtistState{}
		a.qqArtists[mid] = st
	}
	return st
}

func (a *app) qqAlbumOf(mid string) *qqAlbumState {
	if a.qqAlbums == nil {
		a.qqAlbums = map[string]*qqAlbumState{}
	}
	st := a.qqAlbums[mid]
	if st == nil {
		st = &qqAlbumState{}
		a.qqAlbums[mid] = st
	}
	return st
}

// loadQQArtist fetches a singer's page: who they are, what QQ Music plays
// first of theirs, and their albums, in that order.
func (a *app) loadQQArtist(mid string) {
	if mid == "" {
		return
	}
	st := a.qqArtistOf(mid)
	if st.loading || st.artist != nil {
		return
	}
	st.loading, st.err = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ar, err := qqFindArtist(ctx, mid)
		if err != nil {
			a.post(func() {
				st.loading = false
				st.err = "歌手信息加载失败，检查网络后重试"
				a.redraw()
			})
			return
		}
		songs, _ := qqArtistSongs(ctx, mid, 0, 50)
		albums, _ := qq.ArtistAlbums(ctx, mid, 0, 30)
		a.post(func() {
			st.loading = false
			st.artist, st.songs, st.albums = ar, songs, albums
			a.redraw()
		})
	}()
}

// loadQQAlbum fetches an album with its songs.
func (a *app) loadQQAlbum(mid string) {
	if mid == "" {
		return
	}
	st := a.qqAlbumOf(mid)
	if st.loading || st.album != nil {
		return
	}
	st.loading, st.err = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		al, err := qq.AlbumByMid(ctx, mid)
		a.post(func() {
			st.loading = false
			if err != nil {
				st.err = "专辑加载失败，检查网络后重试"
			} else {
				st.album = al
			}
			a.redraw()
		})
	}()
}

// qqTrackOf is a QQ Music song as the player takes it: the song's MID,
// whose stream is resolved when it plays, and the stream where the search
// resolved one already.
func qqTrackOf(s qq.Song) netease.Track {
	album := s.Album
	if album == "" {
		album = "QQ音乐"
	}
	return netease.Track{
		ID:       qqID(s.MID),
		Name:     s.Title,
		Artists:  []netease.Artist{{Name: s.Singer}},
		Album:    netease.Album{Name: album, PicURL: s.Cover},
		Duration: s.Duration.Milliseconds(),
		ExtURL:   s.URL,
		ExtType:  s.Type,
		ExtSize:  s.Size,
		ExtLRC:   s.LRC,
		ExtMID:   s.MID,
	}
}

// qqTracksOf is a page of QQ Music songs as track rows.
func qqTracksOf(ss []qq.Song) []netease.Track {
	out := make([]netease.Track, 0, len(ss))
	for _, s := range ss {
		out = append(out, qqTrackOf(s))
	}
	return out
}

// playQQSong resolves one QQ Music song before it plays, so that it does
// not wait for the fallback's two failed attempts, and plays the list it is
// in from there.
func (a *app) playQQSong(tracks []netease.Track, at int) {
	if at < 0 || at >= len(tracks) {
		return
	}
	tr := tracks[at]
	if tr.ExtMID == "" {
		a.pl.PlayQueue(tracks, at)
		return
	}
	a.toast = "正在解析「" + tr.Name + "」…"
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		full, err := qqResolve(ctx, qq.Song{MID: tr.ExtMID, Title: tr.Name, Singer: tr.ArtistNames()})
		a.post(func() {
			a.toast = ""
			if err != nil || full.URL == "" {
				a.toast = "「" + tr.Name + "」暂时没有可用音源"
				a.redraw()
				return
			}
			next := append([]netease.Track(nil), tracks...)
			next[at] = qqTrackOf(full)
			a.pl.PlayQueue(next, at)
			a.redraw()
		})
	}()
}

// qqCatalog is a singer's songs as QQ Music has them, listed in place of
// NetEase's: NetEase holds no rights to the singer's songs, and what it
// lists of theirs plays not.
type qqCatalog struct {
	loading bool
	songs   []netease.Track
	err     string
}

// qqCatalogCount is how many of a singer's songs their page lists: the
// ones QQ Music plays most, first.
const qqCatalogCount = 50

// qqCatalogSingers are the singers whose page lists QQ Music's songs in
// place of NetEase's, as NetEase has no rights to 周杰伦's, and lists under
// his name what plays not, and is not his.
var qqCatalogSingers = []string{"周杰伦"}

// qqCatalogSinger reports whether ar is a singer whose page lists what QQ
// Music has of them.
func qqCatalogSinger(ar *netease.ArtistProfile) bool {
	for _, name := range qqCatalogSingers {
		if sameSinger(ar, name) {
			return true
		}
	}
	return false
}

// sameSinger reports whether ar answers to name: their name, the one
// NetEase translates it to, or one of their other names.
func sameSinger(ar *netease.ArtistProfile, name string) bool {
	if ar == nil {
		return false
	}
	want := singerKey(name)
	if want == "" {
		return false
	}
	for _, s := range append([]string{ar.Name, ar.Trans}, ar.Alias...) {
		if singerKey(s) == want {
			return true
		}
	}
	return false
}

// singerKey is a singer's name as names are compared: without the spaces or
// the case.
func singerKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer("\u3000", "", " ", "").Replace(s)
}

// loadQQCatalog loads what QQ Music has of a singer, their most played
// songs, which their page lists in place of NetEase's. It asks once.
func (a *app) loadQQCatalog(id int64, name string) {
	d := a.artist(id)
	if c := d.qq; c != nil && (c.loading || c.err != "" || len(c.songs) > 0) {
		return
	}
	c := &qqCatalog{loading: true}
	d.qq = c
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ar, err := qqFindArtist(ctx, name)
		if err != nil || ar.MID == "" {
			a.post(func() {
				c.loading = false
				c.err = "QQ 音乐暂时连不上，稍后重试"
				a.redraw()
			})
			return
		}
		songs, err := qqArtistSongs(ctx, ar.MID, 0, qqCatalogCount)
		a.post(func() {
			c.loading = false
			if err != nil || len(songs) == 0 {
				c.err = "QQ 音乐暂时没有这位歌手的曲目"
				a.redraw()
				return
			}
			c.songs = qqTracksOf(songs)
			a.redraw()
		})
	}()
}

// qqCatalogOf returns the QQ Music songs a singer's page lists in place of
// NetEase's, if they have come in.
func (a *app) qqCatalogOf(d *artistData) []netease.Track {
	if d.qq == nil || len(d.qq.songs) == 0 {
		return nil
	}
	return d.qq.songs
}
