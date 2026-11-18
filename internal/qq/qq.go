// Package qq searches QQ Music and resolves a song's stream and lyrics
// through the open API the music site the listener asked for uses.
//
// The player decodes FLAC and MP3 only, so a song resolves to its
// lossless stream where QQ Music serves one: its other streams are AAC
// in an MP4, which the player cannot play.
package qq

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const apiBase = "https://tang.api.s01s.cn/music_open_api.php"

// client fetches the API's answers. Its timeout bounds one request, not
// the search, which resolves a page of songs at once.
var client = &http.Client{Timeout: 15 * time.Second}

// resolved keeps the songs resolved already, by MID: the API answers so
// many requests a search before it asks to wait, and a song resolved once
// needs no other.
var resolved sync.Map // MID -> Song

// Song is a song QQ Music has, with the stream and lyrics resolved.
type Song struct {
	MID      string
	Title    string
	Singer   string
	Album    string
	Cover    string
	Duration time.Duration
	URL      string // the stream, "" where it could not be resolved
	Type     string // flac or mp3
	Size     int64  // bytes
	LRC      string
}

// flex reads a string the API writes as one, or as a number.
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

type searchItem struct {
	Title  flex `json:"song_title"`
	MID    flex `json:"song_mid"`
	Singer flex `json:"singer_name"`
}

type detailItem struct {
	Title    flex `json:"song_title"`
	MID      flex `json:"song_mid"`
	Album    flex `json:"album_title"`
	Singer   flex `json:"singer_name"`
	Cover    flex `json:"album_pic"`
	Duration flex `json:"duration"`
	LRC      flex `json:"song_lyric"`

	URLSQ   flex `json:"song_play_url_sq"`
	URLPQ   flex `json:"song_play_url_pq"`
	URLStd  flex `json:"song_play_url_standard"`
	SizeSQ  flex `json:"song_size_sq_str"`
	SizePQ  flex `json:"song_size_pq_str"`
	SizeStd flex `json:"song_size_standard_str"`
}

// get fetches u and returns its body.
func get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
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
	// The API answers a search too many with words, not JSON.
	if t := strings.TrimSpace(string(b)); t != "" && t[0] != '[' && t[0] != '{' {
		return nil, fmt.Errorf("qq: %s", t)
	}
	return b, nil
}

// list reads the songs an answer lists, whether as an array, or under
// data, as an array or one object.
func list(b []byte) ([]json.RawMessage, error) {
	var raw json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	var wrap struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	if len(wrap.Data) == 0 {
		return []json.RawMessage{raw}, nil
	}
	if err := json.Unmarshal(wrap.Data, &arr); err == nil {
		return arr, nil
	}
	return []json.RawMessage{wrap.Data}, nil
}

// Search finds up to limit songs of kw, each with its stream and lyrics
// resolved, the ones that resolve first kept in order. Songs that do not
// resolve are left out.
func Search(ctx context.Context, kw string, limit int) ([]Song, error) {
	if strings.TrimSpace(kw) == "" {
		return nil, nil
	}
	unique, err := searchList(ctx, kw, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Song, len(unique))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, it := range unique {
		wg.Add(1)
		go func(i int, it searchItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s, err := Resolve(ctx, kw, string(it.MID))
			if err != nil || s.URL == "" {
				return
			}
			if s.Title == "" {
				s.Title = string(it.Title)
			}
			if s.Singer == "" {
				s.Singer = string(it.Singer)
			}
			if s.MID == "" {
				s.MID = string(it.MID)
			}
			out[i] = s
		}(i, it)
	}
	wg.Wait()
	songs := make([]Song, 0, len(out))
	for _, s := range out {
		if s.URL != "" {
			songs = append(songs, s)
		}
	}
	return songs, nil
}

// Resolve finds the song of mid, among the ones kw searches, with the
// stream and lyrics of the best quality QQ Music serves it in.
func Resolve(ctx context.Context, kw, mid string) (Song, error) {
	if v, ok := resolved.Load(mid); ok {
		return v.(Song), nil
	}
	u := fmt.Sprintf("%s?msg=%s&type=json&mid=%s", apiBase, url.QueryEscape(kw), url.QueryEscape(mid))
	b, err := get(ctx, u)
	if err != nil {
		return Song{}, err
	}
	raws, err := list(b)
	if err != nil || len(raws) == 0 {
		return Song{}, fmt.Errorf("qq: no song for %s", mid)
	}
	var d detailItem
	if err := json.Unmarshal(raws[0], &d); err != nil {
		return Song{}, err
	}
	s := Song{
		MID:    string(d.MID),
		Title:  string(d.Title),
		Singer: string(d.Singer),
		Album:  string(d.Album),
		Cover:  string(d.Cover),
		LRC:    string(d.LRC),
	}
	if s.MID == "" {
		s.MID = mid
	}
	if s.Duration, err = parseDuration(string(d.Duration)); err != nil {
		s.Duration = 0
	}
	// The lossless streams are the ones the player decodes.
	if u := string(d.URLSQ); u != "" {
		s.URL, s.Size = u, parseSize(string(d.SizeSQ))
	} else if u := string(d.URLPQ); u != "" {
		s.URL, s.Size = u, parseSize(string(d.SizePQ))
	}
	if s.URL == "" {
		// Only an AAC stream is served: the player cannot play it.
		return Song{}, fmt.Errorf("qq: no playable stream for %s", mid)
	}
	s.Type = typeOf(s.URL)
	if s.Type == "" {
		return Song{}, fmt.Errorf("qq: unknown format for %s", mid)
	}
	resolved.Store(mid, s)
	return s, nil
}

// typeOf reads the format of a stream's URL, "" if the player cannot
// decode it.
func typeOf(u string) string {
	at := strings.IndexByte(u, '?')
	if at >= 0 {
		u = u[:at]
	}
	u = strings.ToLower(u)
	switch {
	case strings.HasSuffix(u, ".flac"):
		return "flac"
	case strings.HasSuffix(u, ".mp3"):
		return "mp3"
	}
	return ""
}

// parseSize reads the byte count the API writes as a string.
func parseSize(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// parseDuration reads "00:04:59", or "04:59", as a duration.
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("qq: no duration")
	}
	parts := strings.Split(s, ":")
	var total int64
	for _, p := range parts {
		n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			return 0, err
		}
		total = total*60 + n
	}
	return time.Duration(total) * time.Second, nil
}

// searchList asks the API for the songs of kw, each once, in the order it
// lists them.
func searchList(ctx context.Context, kw string, limit int) ([]searchItem, error) {
	u := fmt.Sprintf("%s?msg=%s&type=json", apiBase, url.QueryEscape(kw))
	b, err := get(ctx, u)
	if err != nil {
		return nil, err
	}
	raws, err := list(b)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(raws))
	unique := make([]searchItem, 0, len(raws))
	for _, r := range raws {
		var it searchItem
		if json.Unmarshal(r, &it) != nil || it.MID == "" || seen[string(it.MID)] {
			continue
		}
		seen[string(it.MID)] = true
		unique = append(unique, it)
		if limit > 0 && len(unique) >= limit {
			break
		}
	}
	return unique, nil
}

// Find resolves the song QQ Music has of name by artist, which plays where
// NetEase serves the one a page found not.
func Find(ctx context.Context, name, artist string) (Song, error) {
	name, artist = strings.TrimSpace(name), strings.TrimSpace(artist)
	if name == "" {
		return Song{}, fmt.Errorf("qq: no song")
	}
	items, err := searchList(ctx, strings.TrimSpace(name+" "+artist), 10)
	if err != nil {
		return Song{}, err
	}
	for _, it := range items {
		if !sameName(string(it.Title), name) {
			continue
		}
		if artist != "" && !strings.Contains(plainName(string(it.Singer)), plainName(artist)) {
			continue
		}
		if s, err := Resolve(ctx, strings.TrimSpace(name+" "+artist), string(it.MID)); err == nil && s.URL != "" {
			return s, nil
		}
	}
	return Song{}, fmt.Errorf("qq: no playable match for %s", name)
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
