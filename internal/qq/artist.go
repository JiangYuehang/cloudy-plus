package qq

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Artist is a singer as QQ Music lists them.
type Artist struct {
	MID    string
	Name   string
	NameEn string
	Brief  string
	Avatar string
	Albums int
	Songs  int
}

// Album is one of a singer's albums; Songs is filled by AlbumByMid only.
type Album struct {
	MID     string
	ID      int64
	Name    string
	Date    string
	Kind    string // 录音室专辑, Single, ...
	Cover   string
	Desc    string
	Company string
	Genre   string
	Lang    string
	Songs   []Song
}

// FindArtist looks a singer up by name: it searches songs, and takes the
// singer credited on most of them, which is the one the name means.
func FindArtist(ctx context.Context, name string) (*Artist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("qq: no singer name")
	}
	q := url.Values{"p": {"1"}, "n": {"20"}, "w": {name}, "format": {"json"}}
	b, err := get(ctx, webHost+"/soso/fcgi-bin/client_search_cp?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var res struct {
		Data struct {
			Song struct {
				List []struct {
					Singer []struct {
						MID  string `json:"mid"`
						Name string `json:"name"`
					} `json:"singer"`
				} `json:"list"`
			} `json:"song"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	count := map[string]int{}
	names := map[string]string{}
	for _, s := range res.Data.Song.List {
		for _, ar := range s.Singer {
			if ar.MID == "" {
				continue
			}
			count[ar.MID]++
			if names[ar.MID] == "" {
				names[ar.MID] = ar.Name
			}
		}
	}
	best, top := "", 0
	for mid, n := range count {
		if n > top || n == top && mid < best {
			best, top = mid, n
		}
	}
	if best == "" {
		return nil, fmt.Errorf("qq: no singer for %s", name)
	}
	a, err := ArtistByMid(ctx, best)
	if err != nil {
		// The name is still worth showing when the profile does not load.
		return &Artist{MID: best, Name: names[best], Avatar: avatarURL(best)}, nil
	}
	if a.Name == "" {
		a.Name = names[best]
	}
	return a, nil
}

// ArtistByMid returns a singer's profile: their names, what they wrote
// about themselves, and their picture.
func ArtistByMid(ctx context.Context, mid string) (*Artist, error) {
	q := url.Values{"singermid": {mid}, "format": {"json"}}
	b, err := get(ctx, webHost+"/v8/fcg-bin/fcg_v8_singer_detail_cp.fcg?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var res struct {
		Info struct {
			ID     flex   `json:"Fsinger_id"`
			MID    string `json:"Fsinger_mid"`
			Name   string `json:"Fsinger_name"`
			NameEn string `json:"Fother_name"`
		} `json:"getSingerInfo"`
		Brief string `json:"singerBrief"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	a := &Artist{
		MID:    mid,
		Name:   res.Info.Name,
		NameEn: strings.TrimSpace(res.Info.NameEn),
		Brief:  strings.TrimSpace(res.Brief),
		Avatar: avatarURL(mid),
	}
	if a.NameEn == a.Name {
		a.NameEn = ""
	}
	return a, nil
}

// ArtistAlbums returns a page of a singer's albums, newest first.
func ArtistAlbums(ctx context.Context, mid string, page, limit int) ([]Album, error) {
	if limit <= 0 {
		limit = 20
	}
	data := map[string]any{
		"comm": map[string]any{"ct": 24, "cv": 0},
		"singer": map[string]any{
			"module": "music.musichallAlbum.AlbumListServer",
			"method": "GetAlbumList",
			"param":  map[string]any{"sort": 5, "singermid": mid, "begin": page * limit, "num": limit},
		},
	}
	b, err := musicu(ctx, data)
	if err != nil {
		return nil, err
	}
	var res struct {
		Singer struct {
			Code int `json:"code"`
			Data struct {
				AlbumList []struct {
					AlbumMID    string `json:"albumMid"`
					AlbumName   string `json:"albumName"`
					PublishDate string `json:"publishDate"`
					AlbumType   string `json:"albumType"`
					AlbumID     int64  `json:"albumID"`
					TotalNum    int    `json:"totalNum"`
				} `json:"albumList"`
			} `json:"data"`
		} `json:"singer"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	if res.Singer.Code != 0 {
		return nil, fmt.Errorf("qq: album list code %d", res.Singer.Code)
	}
	out := make([]Album, 0, len(res.Singer.Data.AlbumList))
	for _, a := range res.Singer.Data.AlbumList {
		out = append(out, Album{
			MID:   a.AlbumMID,
			ID:    a.AlbumID,
			Name:  a.AlbumName,
			Date:  a.PublishDate,
			Kind:  albumKind(a.AlbumType),
			Cover: albumURL(a.AlbumMID),
			Songs: make([]Song, 0, a.TotalNum),
		})
	}
	return out, nil
}

// ArtistSongs returns a page of a singer's songs, the most listened first.
func ArtistSongs(ctx context.Context, mid string, page, limit int) ([]Song, error) {
	if limit <= 0 {
		limit = 30
	}
	data := map[string]any{
		"comm": map[string]any{"ct": 24, "cv": 0},
		"singer": map[string]any{
			"module": "music.web_singer_info_svr",
			"method": "get_singer_detail_info",
			"param":  map[string]any{"sort": 5, "singermid": mid, "sin": page * limit, "num": limit},
		},
	}
	b, err := musicu(ctx, data)
	if err != nil {
		return nil, err
	}
	var res struct {
		Singer struct {
			Code int `json:"code"`
			Data struct {
				SongList []struct {
					MID      string `json:"mid"`
					Name     string `json:"name"`
					Interval int    `json:"interval"`
					Singer   []struct {
						Name string `json:"name"`
					} `json:"singer"`
					Album struct {
						MID  string `json:"mid"`
						Name string `json:"name"`
					} `json:"album"`
				} `json:"songlist"`
			} `json:"data"`
		} `json:"singer"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	if res.Singer.Code != 0 {
		return nil, fmt.Errorf("qq: singer songs code %d", res.Singer.Code)
	}
	out := make([]Song, 0, len(res.Singer.Data.SongList))
	for _, s := range res.Singer.Data.SongList {
		names := make([]string, 0, len(s.Singer))
		for _, ar := range s.Singer {
			if ar.Name != "" {
				names = append(names, ar.Name)
			}
		}
		out = append(out, Song{
			MID:      s.MID,
			Title:    s.Name,
			Singer:   strings.Join(names, "/"),
			Album:    s.Album.Name,
			Cover:    albumURL(s.Album.MID),
			Duration: time.Duration(s.Interval) * time.Second,
		})
	}
	return out, nil
}

// AlbumByMid returns an album with its songs, in the order the album has
// them.
func AlbumByMid(ctx context.Context, mid string) (*Album, error) {
	q := url.Values{"albummid": {mid}, "format": {"json"}}
	b, err := get(ctx, webHost+"/v8/fcg-bin/fcg_v8_album_info_cp.fcg?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var res struct {
		Data struct {
			Date    string `json:"aDate"`
			Company string `json:"company"`
			Desc    string `json:"desc"`
			Genre   string `json:"genre"`
			Lang    string `json:"lan"`
			SongNum int    `json:"total_song_num"`
			Singer  string `json:"singername"`
			List    []struct {
				SongMID   string `json:"songmid"`
				SongName  string `json:"songname"`
				AlbumName string `json:"albumname"`
				AlbumMID  string `json:"albummid"`
				Interval  int    `json:"interval"`
				CdIdx     int    `json:"cdIdx"`
				Singer    []struct {
					Name string `json:"name"`
				} `json:"singer"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	d := res.Data
	if len(d.List) == 0 && d.SongNum == 0 {
		return nil, fmt.Errorf("qq: album %s not found", mid)
	}
	a := &Album{
		MID:     mid,
		Date:    d.Date,
		Cover:   albumURL(mid),
		Desc:    strings.TrimSpace(d.Desc),
		Company: strings.TrimSpace(d.Company),
		Genre:   strings.TrimSpace(d.Genre),
		Lang:    strings.TrimSpace(d.Lang),
	}
	if len(d.List) > 0 {
		a.Name = d.List[0].AlbumName
	}
	a.Songs = make([]Song, 0, len(d.List))
	for _, s := range d.List {
		names := make([]string, 0, len(s.Singer))
		for _, ar := range s.Singer {
			if ar.Name != "" {
				names = append(names, ar.Name)
			}
		}
		singer := strings.Join(names, "/")
		if singer == "" {
			singer = d.Singer
		}
		a.Songs = append(a.Songs, Song{
			MID:      s.SongMID,
			Title:    s.SongName,
			Singer:   singer,
			Album:    a.Name,
			Cover:    a.Cover,
			Duration: time.Duration(s.Interval) * time.Second,
		})
	}
	return a, nil
}

// albumKind says an album's kind in Chinese, as the rest of the app does.
func albumKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "single":
		return "单曲"
	case "ep":
		return "EP"
	case "":
		return ""
	}
	return kind
}

// avatarURL is where a singer's picture is.
func avatarURL(mid string) string {
	if mid == "" {
		return ""
	}
	return photoHost + "/T001R500x500M000" + mid + ".jpg"
}

// albumURL is where an album's cover is.
func albumURL(mid string) string {
	if mid == "" {
		return ""
	}
	return photoHost + "/T002R500x500M000" + mid + ".jpg"
}
