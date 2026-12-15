package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"mutag/internal/domain"
	"mutag/internal/files"
)

const (
	musicSite  = "https://flac.music.hi.cn"
	songPrefix = "https://www.kuwo.cn/play_detail/"
	pageSize   = 20
)

type quality struct {
	Format  string      `json:"format"`
	Bitrate json.Number `json:"bitrate"`
}

func (q quality) label() string {
	if q.Format == "mp3" && q.Bitrate != "" {
		return "MP3 " + q.Bitrate.String() + "K"
	}
	return strings.ToUpper(q.Format)
}

type siteSong struct {
	ID       json.Number `json:"id"`
	Name     string      `json:"name"`
	Artist   string      `json:"artist"`
	Album    string      `json:"album_name"`
	Cover    string      `json:"pic_url"`
	Duration json.Number `json:"duration"`
	Formats  []quality   `json:"minfo"`
	Time     json.Number `json:"time"`
	Sign     string      `json:"sign"`
}

func (song siteSong) best() quality {
	var best quality
	for _, q := range song.Formats {
		q.Format = strings.ToLower(q.Format)
		if q.Format != "mp3" && q.Format != "flac" {
			continue
		}
		rate, _ := q.Bitrate.Int64()
		prev, _ := best.Bitrate.Int64()
		if best.Format == "" || (q.Format == "flac" && best.Format == "mp3") || (q.Format == best.Format && rate > prev) {
			best = q
		}
	}
	return best
}

type siteData struct {
	List    []siteSong  `json:"list"`
	Total   json.Number `json:"total"`
	HasMore *bool       `json:"has_more"`
	URL     string      `json:"url"`
}

func (s *DownloadService) site(ctx context.Context, action string, form url.Values) (siteData, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	form.Set("platform", "kuwo")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, musicSite+"/ajax.php?act="+action, strings.NewReader(form.Encode()))
	if err != nil {
		return siteData{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("Origin", musicSite)
	resp, err := s.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return siteData{}, errors.New("连接 flac.music.hi.cn 超时，请稍后重试")
		}
		return siteData{}, fmt.Errorf("无法连接音乐站点: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return siteData{}, fmt.Errorf("音乐站点请求失败 (%s)", resp.Status)
	}
	var reply struct {
		Code    *int            `json:"code"`
		Message string          `json:"msg"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&reply); err != nil || reply.Code == nil {
		return siteData{}, errors.New("音乐站点返回了无效响应")
	}
	if *reply.Code != 0 {
		return siteData{}, fmt.Errorf("音乐站点请求失败 (%d) %s", *reply.Code, reply.Message)
	}
	var data siteData
	if err := json.Unmarshal(reply.Data, &data); err != nil {
		return siteData{}, fmt.Errorf("无法读取歌曲数据: %w", err)
	}
	return data, nil
}

func (s *DownloadService) Search(ctx context.Context, keyword string, page int) (domain.MusicPage, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || page < 1 {
		return domain.MusicPage{}, errors.New("请输入搜索关键词和有效页码")
	}
	data, err := s.site(ctx, "search", url.Values{"keyword": {keyword}, "page": {strconv.Itoa(page)}, "size": {strconv.Itoa(pageSize)}})
	if err != nil {
		return domain.MusicPage{}, err
	}
	total, _ := strconv.Atoi(data.Total.String())
	more := len(data.List) == pageSize && (total <= 0 || page*pageSize < total)
	if data.HasMore != nil {
		more = *data.HasMore && len(data.List) > 0
	}
	result := domain.MusicPage{Total: total, HasMore: more, Songs: make([]domain.MusicResult, 0, len(data.List))}
	for _, track := range data.List {
		duration, _ := strconv.Atoi(track.Duration.String())
		result.Songs = append(result.Songs, domain.MusicResult{
			ID: track.ID.String(), Title: strings.TrimSpace(track.Name), Artist: strings.TrimSpace(track.Artist),
			Album: track.Album, CoverURL: track.Cover, Duration: duration, Quality: track.best().label(),
		})
	}
	return result, nil
}

func (s *DownloadService) AddSong(ctx context.Context, song domain.MusicResult) (domain.DownloadJob, error) {
	id, err := strconv.ParseUint(song.ID, 10, 64)
	name := strings.TrimSpace(song.Title)
	if err != nil || id == 0 || name == "" {
		return domain.DownloadJob{}, errors.New("歌曲信息不完整，请重新搜索")
	}
	if artist := strings.TrimSpace(song.Artist); artist != "" {
		name += " - " + artist
	}
	return s.enqueue(ctx, domain.DownloadJob{URL: songPrefix + song.ID, Kind: "music", Name: name, Quality: song.Quality})
}

// Re-read the selected song for a fresh, short-lived link on every start.
// Only the stable song URL and chosen name belong in download history.
func (s *DownloadService) resolveSong(ctx context.Context, job *domain.DownloadJob) (string, string, error) {
	id := strings.TrimPrefix(job.URL, songPrefix)
	data, err := s.site(ctx, "song", url.Values{"id": {id}, "page": {"1"}, "size": {strconv.Itoa(pageSize)}})
	if err != nil {
		return "", "", err
	}
	if len(data.List) == 0 || data.List[0].ID.String() != id {
		return "", "", errors.New("找不到所选歌曲，请重新搜索")
	}
	song := data.List[0]
	q := song.best()
	if q.Format == "" {
		return "", "", errors.New("该歌曲没有可下载的音质")
	}
	data, err = s.site(ctx, "getUrl", url.Values{
		"songid": {id}, "format": {q.Format}, "bitrate": {q.Bitrate.String()}, "time": {song.Time.String()}, "sign": {song.Sign},
	})
	if err != nil {
		return "", "", err
	}
	u, err := url.Parse(data.URL)
	if err != nil || !musicHost(u) {
		return "", "", errors.New("音乐站点未返回有效的音频地址")
	}
	job.Quality = q.label()
	name := strings.ToValidUTF8(files.SanitizeFilename(job.Name), "") + "." + q.Format
	return u.String(), name, nil
}

func musicHost(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && (u.Hostname() == "kuwo.cn" || strings.HasSuffix(u.Hostname(), ".kuwo.cn"))
}

// Do not rename an expired link's HTML error page as a song.
func verifyAudio(path, ext string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [4]byte
	if _, err := io.ReadFull(f, header[:]); err == nil {
		if ext == ".flac" && string(header[:]) == "fLaC" {
			return nil
		}
		if ext == ".mp3" && (string(header[:3]) == "ID3" || (header[0] == 0xff && header[1]&0xe0 == 0xe0)) {
			return nil
		}
	}
	return errors.New("返回的文件与所选音质不符，请重试")
}
