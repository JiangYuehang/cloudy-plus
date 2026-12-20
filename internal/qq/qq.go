// Package qq reads QQ Music's own web endpoints: the ones y.qq.com calls,
// which ask for no signature. A song's metadata and lyrics come from
// there, and its stream is asked for as it plays, as the address the site
// gives is signed and expires.
package qq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// webHost serves the search, and the pages of songs, singers and
	// albums that the site's own scripts call.
	webHost = "https://c.y.qq.com"
	// fcgiHost serves the named modules the site asks with musicu.
	fcgiHost = "https://u.y.qq.com"
	// photoHost serves the covers and the singers' pictures.
	photoHost = "https://y.gtimg.cn/music/photo_new"
	// userAgent is the browser those endpoints answer to.
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// client fetches their answers. Its timeout bounds one request, not a
// search, which asks about a page of songs at once.
var client = &http.Client{Timeout: 20 * time.Second}

// ErrNoSource is a song that no source has a stream of: the site serves
// it to an account that owns it, or not at all.
var ErrNoSource = errors.New("qq: no source for this song")

// resolved keeps what a song resolved to, by MID, and when: its address is
// signed, so it is asked for again once it has had time to expire.
var resolved sync.Map // MID -> resolvedSong

// resolvedFor is how long a resolved song is trusted before it is asked
// for again.
const resolvedFor = 30 * time.Minute

type resolvedSong struct {
	song Song
	at   time.Time
}

// Song is a song QQ Music has, with what it is about, and where it plays
// once that is known.
type Song struct {
	MID      string
	Title    string
	Singer   string
	Album    string
	Cover    string
	Duration time.Duration
	URL      string // where it plays, "" while no source serves it
	Type     string // flac or mp3, the formats the player decodes
	Size     int64  // bytes, 0 while unknown
	LRC      string
}

// Stream is where a song plays from.
type Stream struct {
	URL  string
	Type string
	Size int64
}

// source finds where a song plays, given what is known of it.
type source func(ctx context.Context, s Song) (Stream, error)

// sources resolve a song, in the order they are asked. QQ Music serves
// what the listener's own account owns; the mirrors of it serve the rest,
// while any is left answering.
var sources = []source{fromQQ}

// get fetches one of QQ Music's endpoints, as the site does.
func get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qq: %s", res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	// An answer that is words rather than JSON says why, usually that the
	// site wants the listener to wait a while.
	if t := strings.TrimSpace(string(b)); t != "" && t[0] != '[' && t[0] != '{' {
		return nil, fmt.Errorf("qq: %s", t)
	}
	return b, nil
}

// musicu calls one of the named modules the site calls, whose data names
// the module, its method and its parameters.
func musicu(ctx context.Context, data any) ([]byte, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	q := url.Values{"format": {"json"}, "data": {string(b)}}
	return get(ctx, fcgiHost+"/cgi-bin/musicu.fcg?"+q.Encode())
}

// flex reads a string the endpoints write as one, or as a number.
type flex string

func (f *flex) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = ""
		return nil
	}
	if s[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = flex(v)
		return nil
	}
	*f = flex(s)
	return nil
}

// searchSong is a song as a search lists it.
type searchSong struct {
	MID      string `json:"songmid"`
	Name     string `json:"songname"`
	AlbumMID string `json:"albummid"`
	Album    string `json:"albumname"`
	Interval int    `json:"interval"`
	Singer   []struct {
		Name string `json:"name"`
	} `json:"singer"`
}

func (s searchSong) song() Song {
	names := make([]string, 0, len(s.Singer))
	for _, a := range s.Singer {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	return Song{
		MID:      s.MID,
		Title:    strings.TrimSpace(s.Name),
		Singer:   strings.Join(names, "/"),
		Album:    strings.TrimSpace(s.Album),
		Cover:    albumURL(s.AlbumMID),
		Duration: time.Duration(s.Interval) * time.Second,
	}
}

// Search finds up to limit songs of kw, in the order QQ Music ranks them.
// Only what they are about comes back: where one plays is asked for when
// it is played.
func Search(ctx context.Context, kw string, limit int) ([]Song, error) {
	kw = strings.TrimSpace(kw)
	if kw == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}
	q := url.Values{"p": {"1"}, "n": {strconv.Itoa(limit)}, "w": {kw}, "format": {"json"}, "new_json": {"0"}}
	b, err := get(ctx, webHost+"/soso/fcgi-bin/client_search_cp?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var res struct {
		Code int `json:"code"`
		Data struct {
			Song struct {
				List []searchSong `json:"list"`
			} `json:"song"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("qq: search code %d", res.Code)
	}
	out := make([]Song, 0, len(res.Data.Song.List))
	for _, it := range res.Data.Song.List {
		if it.MID == "" {
			continue
		}
		out = append(out, it.song())
	}
	return out, nil
}

// Lyrics returns a song's lyrics, or "" where the site has none.
func Lyrics(ctx context.Context, mid string) string {
	b, err := get(ctx, webHost+"/lyric/fcgi-bin/fcg_query_lyric_new.fcg?"+
		url.Values{"songmid": {mid}, "format": {"json"}, "nobase64": {"1"}}.Encode())
	if err != nil {
		return ""
	}
	var res struct {
		Lyric string `json:"lyric"`
	}
	if json.Unmarshal(b, &res) != nil {
		return ""
	}
	return res.Lyric
}

// Resolve finds where a song plays, and its lyrics, asking the sources in
// turn. It returns ErrNoSource where none serves it.
func Resolve(ctx context.Context, s Song) (Song, error) {
	if s.MID == "" {
		return s, fmt.Errorf("qq: no song")
	}
	if v, ok := resolved.Load(s.MID); ok {
		if r := v.(resolvedSong); time.Since(r.at) < resolvedFor {
			found := r.song
			if s.Title != "" {
				found.Title = s.Title
			}
			return found, nil
		}
		resolved.Delete(s.MID)
	}
	s.LRC = Lyrics(ctx, s.MID)
	last := ErrNoSource
	for _, from := range sources {
		st, err := from(ctx, s)
		if err == nil && st.URL != "" {
			s.URL, s.Type, s.Size = st.URL, st.Type, st.Size
			resolved.Store(s.MID, resolvedSong{song: s, at: time.Now()})
			return s, nil
		}
		if err != nil {
			last = err
		}
	}
	return s, last
}

// fromQQ asks QQ Music's own endpoint for the song's address. It serves
// what the listener's account owns: a song the site sells answers with no
// address at all.
func fromQQ(ctx context.Context, s Song) (Stream, error) {
	data := map[string]any{
		"req_0": map[string]any{
			"module": "vkey.GetVkeyServer",
			"method": "CgiGetVkey",
			"param": map[string]any{
				"guid":      "1000412345678",
				"songmid":   []string{s.MID},
				"songtype":  []int{0},
				"uin":       "0",
				"loginflag": 1,
				"platform":  "20",
			},
		},
		"comm": map[string]any{"uin": "0", "format": "json", "ct": 24, "cv": 0},
	}
	b, err := musicu(ctx, data)
	if err != nil {
		return Stream{}, err
	}
	var res struct {
		Req struct {
			Code int `json:"code"`
			Data struct {
				MIDURL []struct {
					Purl     string `json:"purl"`
					Filename string `json:"filename"`
				} `json:"midurlinfo"`
				SIP []string `json:"sip"`
			} `json:"data"`
		} `json:"req_0"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return Stream{}, err
	}
	if res.Req.Code != 0 {
		return Stream{}, fmt.Errorf("qq: vkey code %d", res.Req.Code)
	}
	d := res.Req.Data
	if len(d.MIDURL) == 0 || d.MIDURL[0].Purl == "" || len(d.SIP) == 0 {
		return Stream{}, ErrNoSource
	}
	typ := typeOf(d.MIDURL[0].Filename)
	if typ == "" {
		// The site served it as AAC in an MP4, which the player decodes
		// not: no address is better than one that fails to play.
		return Stream{}, ErrNoSource
	}
	return Stream{URL: d.SIP[0] + d.MIDURL[0].Purl, Type: typ}, nil
}

// typeOf reads the format of a stream's file name, "" if the player
// cannot decode it.
func typeOf(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(name, ".flac"):
		return "flac"
	case strings.HasSuffix(name, ".mp3"):
		return "mp3"
	}
	return ""
}

// Find resolves the song QQ Music has of name by artist, which plays where
// NetEase serves the one a page found not.
func Find(ctx context.Context, name, artist string) (Song, error) {
	name, artist = strings.TrimSpace(name), strings.TrimSpace(artist)
	if name == "" {
		return Song{}, fmt.Errorf("qq: no song")
	}
	items, err := Search(ctx, strings.TrimSpace(name+" "+artist), 10)
	if err != nil {
		return Song{}, err
	}
	last := ErrNoSource
	for _, it := range items {
		if !sameName(it.Title, name) {
			continue
		}
		if artist != "" && !strings.Contains(plainName(it.Singer), plainName(artist)) {
			continue
		}
		full, err := Resolve(ctx, it)
		if err == nil && full.URL != "" {
			return full, nil
		}
		if err != nil {
			last = err
		}
	}
	return Song{}, last
}

// sameName reports whether QQ's title names the song asked for.
func sameName(a, b string) bool {
	pa, pb := plainName(a), plainName(b)
	return pa == pb || strings.Contains(pa, pb) || strings.Contains(pb, pa)
}

// plainName is a name as it is compared: without spaces or case.
func plainName(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("（", "(", "）", ")", "　", " ").Replace(s)
	return strings.Join(strings.Fields(s), "")
}
