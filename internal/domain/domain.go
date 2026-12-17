package domain

type SystemInfo struct {
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	GoVersion  string `json:"goVersion"`
	AppVersion string `json:"appVersion"`
	Storage    string `json:"storage"`
	UserData   string `json:"userData"`
	Cache      string `json:"cache"`
}

type Stats struct {
	Tracks   int    `json:"tracks"`
	Artists  int    `json:"artists"`
	Albums   int    `json:"albums"`
	Missing  int    `json:"missing"`
	LastScan string `json:"lastScan"`
}

type Track struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	AlbumArtist string  `json:"albumArtist"`
	Album       string  `json:"album"`
	TrackNo     int     `json:"trackNo"`
	DiscNo      int     `json:"discNo"`
	Year        int     `json:"year"`
	Genre       string  `json:"genre"`
	Duration    float64 `json:"duration"`
	Path        string  `json:"path"`
	Format      string  `json:"format"`
	Bitrate     int     `json:"bitrate"`
	SampleRate  int     `json:"sampleRate"`
	Size        int64   `json:"size"`
	CoverURL    string  `json:"coverUrl"`
	MatchScore  float64 `json:"matchScore"`
	Status      string  `json:"status"`
	UpdatedAt   string  `json:"updatedAt"`
}

type TrackQuery struct {
	Search string `json:"search"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type Artist struct {
	Name       string `json:"name"`
	TrackCount int    `json:"trackCount"`
	AlbumCount int    `json:"albumCount"`
}

type Album struct {
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Year       int    `json:"year"`
	TrackCount int    `json:"trackCount"`
	CoverURL   string `json:"coverUrl"`
}

type ScanRoot struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	FileCount int    `json:"fileCount"`
	LastScan  string `json:"lastScan"`
	Status    string `json:"status"`
}

type TagSet struct {
	Embedded    string  `json:"embedded"`
	Sidecar     string  `json:"sidecar"`
	HasSidecar  bool    `json:"hasSidecar"`
	Duration    float64 `json:"duration"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	AlbumArtist string  `json:"albumArtist"`
	Album       string  `json:"album"`
	TrackNo     int     `json:"trackNo"`
	DiscNo      int     `json:"discNo"`
	Year        int     `json:"year"`
	Genre       string  `json:"genre"`
	Comment     string  `json:"comment"`
	Lyrics      string  `json:"lyrics"`
	HasCover    bool    `json:"hasCover"`
	Path        string  `json:"path"`
	Format      string  `json:"format"`
}

type TagField struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Current    string  `json:"current"`
	Proposed   string  `json:"proposed"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

type TagSearch struct {
	Items    []TagCandidate `json:"items"`
	Warnings []string       `json:"warnings"`
}
type LyricSearch struct {
	Items    []LyricCandidate `json:"items"`
	Warnings []string         `json:"warnings"`
}
type LyricCandidate struct {
	Score        float64 `json:"score"`
	ID           string  `json:"id"`
	Provider     string  `json:"provider"`
	Title        string  `json:"title"`
	Artist       string  `json:"artist"`
	Album        string  `json:"album"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	Synced       bool    `json:"synced"`
	Text         string  `json:"text"`
	Review       string  `json:"review"`
}
type TagCandidate struct {
	RecordingID string     `json:"recordingId"`
	ReleaseID   string     `json:"releaseId"`
	Duration    float64    `json:"duration"`
	Review      string     `json:"review"`
	PreviewURL  string     `json:"previewUrl"`
	ID          string     `json:"id"`
	Provider    string     `json:"provider"`
	Title       string     `json:"title"`
	Artist      string     `json:"artist"`
	Album       string     `json:"album"`
	AlbumArtist string     `json:"albumArtist"`
	Year        int        `json:"year"`
	TrackNo     int        `json:"trackNo"`
	DiscNo      int        `json:"discNo"`
	Score       float64    `json:"score"`
	CoverURL    string     `json:"coverUrl"`
	Lyrics      string     `json:"lyrics"`
	Fields      []TagField `json:"fields"`
}

type TagPatch struct {
	SidecarOnly    bool              `json:"sidecarOnly"`
	ReplaceSidecar bool              `json:"replaceSidecar"`
	TrackID        string            `json:"trackId"`
	Fields         map[string]string `json:"fields"`
	CoverURL       string            `json:"coverUrl"`
	RewriteCover   bool              `json:"rewriteCover"`
	Lyrics         string            `json:"lyrics"`
	Overwrite      bool              `json:"overwrite"`
	WriteSidecar   bool              `json:"writeSidecar"`
}

type MusicResult struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	CoverURL string `json:"coverUrl"`
	Duration int    `json:"duration"`
	Quality  string `json:"quality"`
}

type MusicPage struct {
	Songs   []MusicResult `json:"songs"`
	Total   int           `json:"total"`
	HasMore bool          `json:"hasMore"`
}

type DownloadJob struct {
	Name       string  `json:"name"`
	Directory  string  `json:"directory"`
	Quality    string  `json:"quality"`
	ID         string  `json:"id"`
	URL        string  `json:"url"`
	Kind       string  `json:"kind"`
	Status     string  `json:"status"`
	Output     string  `json:"output"`
	Error      string  `json:"error"`
	Progress   float64 `json:"progress"`
	TotalBytes int64   `json:"totalBytes"`
	DoneBytes  int64   `json:"doneBytes"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
}

type Job struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Status    string  `json:"status"`
	Message   string  `json:"message"`
	Progress  float64 `json:"progress"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// Highlight stores one range per track, in seconds on the original timeline.
type Highlight struct {
	TrackID string  `json:"trackId"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
}

type PlayerState struct {
	Highlight *Highlight `json:"highlight"`
	// Revision changes on a seek or a new stream, even for the same track.
	Revision    uint64  `json:"-"`
	TrackID     string  `json:"trackId"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	CoverURL    string  `json:"coverUrl"`
	Status      string  `json:"status"`
	Position    float64 `json:"position"`
	Duration    float64 `json:"duration"`
	Volume      float64 `json:"volume"`
	QueueIndex  int     `json:"queueIndex"`
	QueueLength int     `json:"queueLength"`
	Mode        string  `json:"mode"`
}

type ProviderSetting struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl"`
}

type MenuBarSettings struct {
	Enabled     bool   `json:"enabled"`
	KeepRunning bool   `json:"keepRunning"`
	Mode        string `json:"mode"`
	Width       int    `json:"width"`
	ScrollLong  bool   `json:"scrollLong"`
	Fade        bool   `json:"fade"`
	Animation   string `json:"animation"`
	Translation bool   `json:"translation"`
	HidePaused  bool   `json:"hidePaused"`
	TitleOnly   bool   `json:"titleOnly"`
}

type AppSettings struct {
	PlayHighlights bool              `json:"playHighlights"`
	MenuBar        MenuBarSettings   `json:"menuBar"`
	Providers      []ProviderSetting `json:"providers"`
	WritePolicy    string            `json:"writePolicy"`
	ID3Version     string            `json:"id3Version"`
	CoverMaxSize   int               `json:"coverMaxSize"`
	WriteLRC       bool              `json:"writeLrc"`
	Concurrency    int               `json:"concurrency"`
	DownloadDir    string            `json:"downloadDir"`
	AutoApplyScore float64           `json:"autoApplyScore"`
}

type LibraryEvent struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type ScanEvent struct {
	RootID  string  `json:"rootId"`
	Status  string  `json:"status"`
	Done    int     `json:"done"`
	Total   int     `json:"total"`
	Current string  `json:"current"`
	Error   string  `json:"error"`
	Percent float64 `json:"percent"`
}

type DownloadEvent struct {
	ID       string  `json:"id"`
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Error    string  `json:"error"`
}
