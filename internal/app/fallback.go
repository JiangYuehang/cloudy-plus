package app

import (
	"context"

	"netease-music-mygo/internal/meting"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qq"
)

// fallbackStream finds a stream of a song NetEase will not serve, as a
// VIP one or one it holds no rights to: the sites this app knows, in the
// order that answers for the most of them.
func (a *app) fallbackStream(ctx context.Context, t netease.Track) (*netease.Stream, error) {
	// The song by the ID NetEase gave it, which the Meting endpoints the
	// music sites use resolve for a VIP account of their own.
	if s, err := meting.Song(ctx, t.ID); err == nil && s.URL != "" {
		return &netease.Stream{URL: s.URL, Type: s.Type, Size: s.Size, Level: "exhigh"}, nil
	}
	// The same song by its name and singer, from QQ Music, where NetEase
	// holds no rights to it at all.
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	if s, err := qq.Find(ctx, t.Name, artist); err == nil && s.URL != "" {
		return &netease.Stream{URL: s.URL, Type: s.Type, Size: s.Size, Level: "exhigh"}, nil
	}
	return nil, netease.ErrUnavailable
}
