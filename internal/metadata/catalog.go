package metadata

import (
	"context"
	"fmt"
	"mutag/internal/domain"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type credits []struct{ Name, JoinPhrase string }

func (c credits) String() string {
	var b strings.Builder
	for i, a := range c {
		b.WriteString(a.Name)
		b.WriteString(a.JoinPhrase)
		if a.JoinPhrase == "" && i+1 < len(c) {
			b.WriteString(" / ")
		}
	}
	return b.String()
}

type release struct {
	ID, Title, Date string
	Credit          credits `json:"artist-credit"`
	Media           []struct {
		Position int
		Tracks   []struct {
			Position  int
			Title     string
			Credit    credits `json:"artist-credit"`
			Recording struct{ ID string }
		}
	}
}

func (s *Service) musicBrainz(ctx context.Context, base string, t domain.Track) ([]domain.TagCandidate, error) {
	list, best, err := s.recordings(ctx, base, t)
	if err == nil && best >= 0 {
		err = s.loadRelease(ctx, base, &list[best])
	}
	return list, err
}
func (s *Service) recordings(ctx context.Context, base string, t domain.Track) ([]domain.TagCandidate, int, error) {
	query := `recording:"` + escapeQuery(t.Title) + `"`
	if t.Artist != "" {
		query += ` AND artist:"` + escapeQuery(t.Artist) + `"`
	}
	var data struct {
		Recordings []struct {
			ID, Title string
			Length    float64
			Credit    credits `json:"artist-credit"`
			Releases  []release
		}
	}
	if _, err := s.get(ctx, base+"/recording?fmt=json&limit=5&query="+url.QueryEscape(query), true, true, &data); err != nil {
		return nil, -1, err
	}
	cover := s.config("coverart")
	var list []domain.TagCandidate
	best := -1
	for _, r := range data.Recordings {
		if len(r.Releases) == 0 {
			r.Releases = []release{{}}
		}
		for _, rel := range r.Releases {
			c := domain.TagCandidate{ID: "musicbrainz:" + r.ID + ":" + rel.ID, Provider: "musicbrainz", RecordingID: r.ID, ReleaseID: rel.ID, Title: r.Title, Artist: r.Credit.String(), AlbumArtist: rel.Credit.String(), Album: rel.Title, Duration: r.Length / 1000}
			if len(rel.Date) >= 4 {
				c.Year, _ = strconv.Atoi(rel.Date[:4])
			}
			if cover != "" && rel.ID != "" {
				prefix := cover + "/release/" + url.PathEscape(rel.ID) + "/front-"
				c.PreviewURL = prefix + "250"
				c.CoverURL = prefix + "1200"
			}
			rank(t, &c)
			if rel.ID != "" && c.Review == "" && (best < 0 || list[best].Score < c.Score) {
				best = len(list)
			}
			list = append(list, c)
		}
	}
	return list, best, nil
}

// Resolve only the strongest match during search. A different pressing is loaded
// on demand when selected, using the same per-release cache across tracks.
func (s *Service) Resolve(ctx context.Context, t domain.Track, id string) (domain.TagCandidate, error) {
	base := s.config("musicbrainz")
	if base == "" {
		return domain.TagCandidate{}, fmt.Errorf("MusicBrainz 已关闭")
	}
	rows, _, err := s.recordings(ctx, base, t)
	for _, c := range rows {
		if c.ID != id || c.ReleaseID == "" {
			continue
		}
		if err := s.loadRelease(ctx, base, &c); err != nil {
			return c, err
		}
		rank(t, &c)
		c.Fields = fieldsFor(t, c)
		return c, nil
	}
	if err != nil {
		return domain.TagCandidate{}, err
	}
	return domain.TagCandidate{}, fmt.Errorf("找不到所选发行版，请重新查询")
}

func (s *Service) loadRelease(ctx context.Context, base string, c *domain.TagCandidate) error {
	var detail release
	if _, err := s.get(ctx, base+"/release/"+url.PathEscape(c.ReleaseID)+"?inc=recordings+artist-credits&fmt=json", true, true, &detail); err != nil {
		return fmt.Errorf("发行版详情获取失败，%w", err)
	}
	if detail.ID != c.ReleaseID {
		return fmt.Errorf("发行版编号不符")
	}
	if len(detail.Credit) > 0 {
		c.AlbumArtist = detail.Credit.String()
	}
	c.TrackNo, c.DiscNo = 0, 0
	for _, medium := range detail.Media {
		for _, tr := range medium.Tracks {
			if tr.Recording.ID != c.RecordingID {
				continue
			}
			if c.TrackNo != 0 {
				c.TrackNo = 0
				c.DiscNo = 0
				return nil
			}
			c.TrackNo = tr.Position
			c.DiscNo = medium.Position
			if len(tr.Credit) > 0 {
				c.Artist = tr.Credit.String()
			}
		}
	}
	return nil
}

type netSong struct {
	ID       int64
	Name     string
	Duration float64
	Artists  []struct{ Name string }
	Album    struct {
		ID, PublishTime int64
		Name, PicURL    string
		Artist          struct{ Name string }
	}
}

func (s *Service) netEase(ctx context.Context, base string, t domain.Track) ([]domain.TagCandidate, error) {
	var data struct {
		Code   int
		Result struct{ Songs []netSong }
	}
	endpoint := base + "/search/get/web?type=1&limit=12&offset=0&s=" + url.QueryEscape(strings.TrimSpace(t.Title+" "+t.Artist))
	if _, err := s.get(ctx, endpoint, false, true, &data); err != nil {
		return nil, err
	}
	if data.Code != 200 {
		return nil, fmt.Errorf("搜索不可用 (%d)", data.Code)
	}
	var ids []string
	var list []domain.TagCandidate
	for _, song := range data.Result.Songs {
		if song.ID <= 0 {
			continue
		}
		id := strconv.FormatInt(song.ID, 10)
		ids = append(ids, id)
		var artists []string
		for _, a := range song.Artists {
			artists = append(artists, a.Name)
		}
		c := domain.TagCandidate{Provider: "netease", ID: "netease:" + id, RecordingID: id, ReleaseID: strconv.FormatInt(song.Album.ID, 10), Title: song.Name, Artist: strings.Join(artists, " / "), Album: song.Album.Name, AlbumArtist: song.Album.Artist.Name, Duration: song.Duration / 1000}
		if song.Album.PublishTime > 0 {
			c.Year = time.UnixMilli(song.Album.PublishTime).UTC().Add(8 * time.Hour).Year()
		}
		list = append(list, c)
	}
	if len(ids) > 0 {
		var detail struct {
			Songs []netSong
			Code  int
		}
		_, err := s.get(ctx, base+"/song/detail/?ids="+url.QueryEscape("["+strings.Join(ids, ",")+"]"), false, true, &detail)
		if err != nil || detail.Code != 200 {
			return list, fmt.Errorf("封面详情暂不可用")
		}
		for _, song := range detail.Songs {
			for i := range list {
				if list[i].RecordingID == strconv.FormatInt(song.ID, 10) && strings.HasPrefix(song.Album.PicURL, "https://") {
					list[i].CoverURL = song.Album.PicURL
					list[i].PreviewURL = song.Album.PicURL + "?param=250y250"
				}
			}
		}
	}
	return list, nil
}
