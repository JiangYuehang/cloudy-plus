package player

import (
	"strings"
	"sync"
	"unicode"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// neteaseLyric is what NetEase has of a song the search looked for: its
// lyrics, the translation of them, and its word timings.
type neteaseLyric struct {
	lrc, trans, yrc string
}

// translations keeps what NetEase has of a song, by the name and artist
// searched for: one answer serves every play, a miss too.
var translations sync.Map // "name\x00artist" -> neteaseLyric

// extLyrics returns the lyrics of a song of another source than NetEase:
// NetEase's own, with its translation, where NetEase has the same song
// and the translation of it, and the ones the song came with otherwise.
// Its lyrics and translation come of a piece, so their times agree.
func extLyrics(t netease.Track) []lyrics.Line {
	own := t.ExtLRC
	if own == "" {
		return nil
	}
	// A song sung in Chinese needs no translation of its words, and its
	// own lyrics are the ones to show.
	if mostlyChinese(own) {
		return lyrics.FromText(own)
	}
	if n, ok := neteaseOf(t); ok {
		if lines := lyrics.Build(n.lrc, n.trans, n.yrc); len(lines) > 0 {
			return lines
		}
	}
	return lyrics.FromText(own)
}

// neteaseOf finds what NetEase has of t: reported not found where it has
// the song not, or has another song of the same name.
func neteaseOf(t netease.Track) (neteaseLyric, bool) {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	key := t.Name + "\x00" + artist
	if v, ok := translations.Load(key); ok {
		n := v.(neteaseLyric)
		return n, n.lrc != ""
	}
	var found neteaseLyric
	if songs, err := netease.Search(strings.TrimSpace(t.Name+" "+artist), 8); err == nil {
		for _, s := range songs {
			if !sameSong(s, t) {
				continue
			}
			if lrc, trans, yrc, err := netease.Lyrics(s.ID); err == nil {
				found = neteaseLyric{lrc: lrc, trans: trans, yrc: yrc}
			}
			break
		}
	}
	translations.Store(key, found)
	return found, found.lrc != ""
}

// sameSong reports whether NetEase's s is t: the same name, and a singer
// the two share.
func sameSong(s, t netease.Track) bool {
	if plain(s.Name) != plain(t.Name) {
		return false
	}
	for _, a := range t.Artists {
		for _, b := range s.Artists {
			if plain(a.Name) == plain(b.Name) {
				return true
			}
			// A song may credit its singers together, "A/B", where the
			// other lists them apart.
			if len([]rune(plain(a.Name))) > 1 && strings.Contains(plain(b.Name), plain(a.Name)) {
				return true
			}
		}
	}
	return false
}

// plain is s as its name is compared: without spaces or case, nor the
// marks a version is named with.
func plain(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("（", "(", "）", ")", "　", " ").Replace(s)
	s = strings.Join(strings.Fields(s), "")
	for _, tail := range []string{"(live)", "(remastered)", "(remaster)", "(deluxe)", "(remix)"} {
		s = strings.TrimSuffix(s, tail)
	}
	return s
}

// mostlyChinese reports whether text is mostly written in Chinese, and so
// needs no translation of its words.
func mostlyChinese(text string) bool {
	han, all := 0, 0
	for _, r := range text {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsDigit(r) {
			continue
		}
		all++
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	return all > 0 && han*2 > all
}
