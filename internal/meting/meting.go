// Package meting resolves a NetEase song to a stream that NetEase's own
// API will not serve, as a VIP song or one it holds no rights to, through
// the public Meting-style endpoints a music site uses.
//
// They are other people's services, outside this app's control: each may
// answer nothing one day. Two are asked, in turn, and both must fail for
// the song to have no stream.
package meting

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// client answers a request in seconds, as these services do or not at all.
var client = &http.Client{
	Timeout: 12 * time.Second,
	// A redirect is the answer the first service gives: the stream's
	// address, which is fetched in its own time.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Stream is where a song plays from, and what it is.
type Stream struct {
	URL  string
	Type string // mp3 or flac
	Size int64
}

// known are the services that resolve a song, in the order they are asked.
var known = []func(context.Context, int64) (Stream, error){fromGDStudio, fromQijieya}

// Song resolves the stream of a NetEase song, by its ID.
func Song(ctx context.Context, id int64) (Stream, error) {
	if id <= 0 {
		return Stream{}, fmt.Errorf("meting: no song")
	}
	var last error
	for _, ask := range known {
		s, err := ask(ctx, id)
		if err == nil && s.URL != "" {
			if s.Type == "" {
				s.Type = typeOf(s.URL)
			}
			if s.Type == "" {
				last = fmt.Errorf("meting: unknown format")
				continue
			}
			if s.Size == 0 {
				s.Size = sizeOf(ctx, s.URL)
			}
			return s, nil
		}
		if err != nil {
			last = err
		}
	}
	if last == nil {
		last = fmt.Errorf("meting: no source answered")
	}
	return Stream{}, last
}

// fromGDStudio asks GD Studio's API, which names the stream, its size and
// its bitrate in one answer.
func fromGDStudio(ctx context.Context, id int64) (Stream, error) {
	u := fmt.Sprintf("https://music-api.gdstudio.xyz/api.php?types=url&source=netease&id=%d&br=320", id)
	b, err := get(ctx, u)
	if err != nil {
		return Stream{}, err
	}
	var res struct {
		URL  string `json:"url"`
		Size any    `json:"size"`
		Br   any    `json:"br"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return Stream{}, err
	}
	if strings.TrimSpace(res.URL) == "" {
		return Stream{}, fmt.Errorf("meting: gdstudio has no url")
	}
	s := Stream{URL: res.URL, Size: toInt(res.Size)}
	if s.Size == 0 {
		s.Size = sizeOf(ctx, s.URL)
	}
	return s, nil
}

// fromQijieya asks a Meting endpoint, which redirects to the stream.
func fromQijieya(ctx context.Context, id int64) (Stream, error) {
	u := fmt.Sprintf("https://api.qijieya.cn/meting/?type=url&id=%d&server=netease", id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Stream{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return Stream{}, err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	at := res.Header.Get("Location")
	if res.StatusCode/100 != 3 || at == "" {
		return Stream{}, fmt.Errorf("meting: qijieya answered %s", res.Status)
	}
	return Stream{URL: at}, nil
}

// sizeOf asks a stream how many bytes it is, 0 if it will not say.
func sizeOf(ctx context.Context, u string) int64 {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	n, _ := strconv.ParseInt(res.Header.Get("Content-Length"), 10, 64)
	return n
}

func get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("meting: %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// typeOf reads the format of a stream's URL, "" where it names none the
// player decodes.
func typeOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		raw = u.Path
	}
	raw = strings.ToLower(raw)
	switch {
	case strings.HasSuffix(raw, ".flac"):
		return "flac"
	case strings.HasSuffix(raw, ".mp3"):
		return "mp3"
	}
	return ""
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
