package app

import (
	"context"
	"errors"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qq"
)

// extStream resolves the stream of a song of another source, as QQ
// Music's, as it plays: the addresses those sites give are signed and
// expire, so the one a page kept hours ago is asked for anew rather than
// trusted.
func (a *app) extStream(ctx context.Context, t netease.Track) (*netease.Stream, error) {
	s, err := qqResolve(ctx, qq.Song{MID: t.ExtMID, Title: t.Name, Singer: t.ArtistNames()})
	if err == nil && s.URL != "" {
		return &netease.Stream{URL: s.URL, Type: s.Type, Size: s.Size, Level: "exhigh"}, nil
	}
	if err == nil || errors.Is(err, qq.ErrNoSource) {
		// The site serves it to an account that owns it, and none is set.
		return nil, errors.New("这首歌暂时没有可用音源")
	}
	return nil, err
}

// extLyrics finds the lyrics of a song of another source, which come with
// the stream it plays from.
func (a *app) extLyrics(t netease.Track) []lyrics.Line {
	s, err := qqResolve(context.Background(), qq.Song{MID: t.ExtMID, Title: t.Name, Singer: t.ArtistNames()})
	if err != nil || s.LRC == "" {
		return nil
	}
	return lyrics.FromText(s.LRC)
}
