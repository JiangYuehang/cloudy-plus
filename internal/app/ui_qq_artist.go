package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/qq"
)

// qqArtistPage shows a singer as QQ Music has them: their picture, what
// they wrote about themselves, their albums, and what QQ Music plays first
// of theirs.
func (a *app) qqArtistPage(c *ui.Context) {
	mid := a.route.mid
	st := a.qqArtistOf(mid)
	if st.artist == nil {
		if !st.loading {
			msg := st.err
			if msg == "" {
				msg = "没有这位歌手的信息"
			}
			a.centered(c, msg, func() { a.loadQQArtist(mid) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {})
		return
	}
	tracks := qqTracksOf(st.songs)
	a.trackRows(c, tracks, true, func(c *ui.Context) {
		a.qqArtistHeader(c, st)
		if len(st.albums) > 0 {
			a.section(c, "专辑")
			a.qqAlbumCards(c, st.albums)
		}
		if len(tracks) > 0 {
			a.section(c, "热门歌曲")
		}
	})
}

// qqAlbumPage shows one of their albums with its songs.
func (a *app) qqAlbumPage(c *ui.Context) {
	mid := a.route.mid
	st := a.qqAlbumOf(mid)
	if st.album == nil {
		if !st.loading {
			msg := st.err
			if msg == "" {
				msg = "没有这张专辑的信息"
			}
			a.centered(c, msg, func() { a.loadQQAlbum(mid) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {})
		return
	}
	tracks := qqTracksOf(st.album.Songs)
	a.trackRows(c, tracks, true, func(c *ui.Context) {
		a.qqAlbumHeader(c, st)
		a.section(c, "曲目")
	})
}

// qqArtistHeader is the top of a singer's page: their photo, their names,
// where the data comes from, and their own words.
func (a *app) qqArtistHeader(c *ui.Context, st *qqArtistState) {
	p := a.pal
	ar := st.artist
	if ar == nil {
		return
	}
	ui.Row(c).Gap(28).AlignItems(ui.Center).Margin(6, 0, 10, 0).Children(func() {
		photo := ui.Box(c.Key("photo")).Size(artistPhotoSize, artistPhotoSize).Radius(999).Shrink(0)
		photo.Children(func() { a.coverFill(c, ar.Avatar, 600, artistPhotoSize/2) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(9).Children(func() {
			ui.Text(c, ar.Name).FontSize(30).FontWeight(700).LetterSpacing(-0.5).SingleLine()
			if ar.NameEn != "" {
				ui.Text(c, ar.NameEn).FontSize(13).TextColor(p.muted).SingleLine().Margin(-4, 0, 0, 0)
			}
			ui.Text(c, "资料与曲目来自 QQ 音乐").
				FontSize(11.5).TextColor(p.muted).Margin(2, 0, 0, 0)
			if ar.Brief != "" {
				ui.Text(c, ar.Brief).FontSize(13).TextColor(p.muted).LineHeight(1.6).MaxLines(4).Margin(4, 0, 0, 0)
			}
		})
	})
}

// qqAlbumCards is a singer's albums as cards of covers.
func (a *app) qqAlbumCards(c *ui.Context, albums []qq.Album) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.qqAlbumCard(c.Key(albums[i].MID), &albums[i])
		}
	})
}

// qqAlbumCard is an album's cover over its name and the day it came out.
func (a *app) qqAlbumCard(c *ui.Context, al *qq.Album) {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(al.Name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		if hovered {
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(c, al.Cover, 400, 14) })
		ui.Text(c, al.Name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		meta := al.Date
		if al.Kind != "" && al.Kind != "录音室专辑" {
			meta = al.Kind + " · " + meta
		}
		ui.Text(c, meta).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
	})
	if card.Clicked() {
		a.openQQAlbum(al.MID)
	}
}

// qqAlbumHeader is the top of an album's page: its cover, name, the day it
// came out, who put it out, and what the album says of itself.
func (a *app) qqAlbumHeader(c *ui.Context, st *qqAlbumState) {
	p := a.pal
	al := st.album
	if al == nil {
		return
	}
	ui.Row(c).Gap(26).AlignItems(ui.End).Margin(6, 0, 14, 0).Children(func() {
		art := ui.Box(c.Key("cover")).Size(200, 200).Radius(16).Shrink(0)
		art.Children(func() { a.coverFill(c, al.Cover, 500, 16) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(9).Children(func() {
			ui.Text(c, al.Name).FontSize(26).FontWeight(700).LetterSpacing(-0.4).MaxLines(2)
			var meta []string
			if al.Date != "" {
				meta = append(meta, al.Date)
			}
			if al.Company != "" {
				meta = append(meta, al.Company)
			}
			if al.Genre != "" {
				meta = append(meta, al.Genre)
			}
			if len(meta) > 0 {
				ui.Text(c, strings.Join(meta, " · ")).FontSize(12.5).TextColor(p.muted).Margin(-2, 0, 0, 0)
			}
			if al.Desc != "" {
				ui.Text(c, al.Desc).FontSize(12.5).TextColor(p.muted).LineHeight(1.55).MaxLines(5).Margin(4, 0, 0, 0)
			}
		})
	})
}
