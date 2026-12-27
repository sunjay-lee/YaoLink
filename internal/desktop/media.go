package desktop

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Switches are enforced both before a command is queued and before delivery.
type options struct {
	LaterDelete                                                                                                 bool `json:"ManageLater"`
	Series, LaterWrite                                                                                          bool
	Updates                                                                                                     bool
	Standby                                                                                                     bool
	Search, Recommend, Files, Clipboard                                                                         bool
	History, Resume, Popular, Ranking                                                                           bool
	Advanced, Favorites, Later, Lists, Covers, Fullscreen, Restore, Rate, Danmu, System, Seek, Volume, PrevNext bool
}

func defaults() options {
	return options{Series: true, Standby: true, Popular: true, Ranking: true, Advanced: true, Lists: true, Covers: true, Fullscreen: true, Restore: true, Rate: true, Danmu: true, System: true, Seek: true, Volume: true, PrevNext: true}
}
func configPath() string {
	d, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(d, "YaoLink", "features.json")
}
func (h *hub) loadOptions() {
	b, e := os.ReadFile(configPath())
	if os.IsNotExist(e) {
		if dir, err := os.UserConfigDir(); err == nil {
			b, e = os.ReadFile(filepath.Join(dir, "YaoRemote", "features.json"))
		}
	}
	f := defaults()
	if e == nil && json.Unmarshal(b, &f) == nil {
		h.Options = f
	}
}
func (h *hub) saveOptions(f options) error {
	if !f.allowed("watchQueue") {
		f.LaterWrite = false
		f.LaterDelete = false
	}
	path := configPath()
	if path == "" {
		return errors.New("找不到配置目录")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	if err := os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	h.apply(f)
	return nil
}
func (f options) allowed(action string) bool {
	switch action {
	case "updates":
		return f.Advanced && f.Updates
	case "search":
		return f.Advanced && f.Search
	case "recommend":
		return f.Advanced && f.Recommend
	case "history":
		return f.Advanced && f.History
	case "position", "resumeItem", "restartItem":
		return f.Advanced && f.History && f.Resume
	case "popular":
		return f.Advanced && f.Popular
	case "ranking":
		return f.Advanced && f.Ranking
	case "folders", "favorites":
		return f.Advanced && f.Favorites
	case "later", "watchQueue", "playWatch", "watchView", "previewBatch", "batchStep":
		return f.Advanced && f.Later
	case "addLater":
		return f.allowed("watchQueue") && f.LaterWrite
	case "series":
		return f.Advanced && f.Lists && f.Series
	case "findSeries":
		return f.Lists && f.Advanced
	case "dropLater":
		return f.allowed("watchQueue") && f.LaterDelete
	case "playlist", "pick":
		return f.Lists
	case "danmu":
		return f.Danmu
	case "fullscreen":
		return f.Fullscreen
	case "restore":
		return f.Restore && f.Fullscreen
	case "rate":
		return f.Rate
	case "volume", "mute", "up", "down":
		return f.Volume
	case "prev", "next":
		return f.PrevNext
	case "skip", "seek":
		return f.Seek
	default:
		return true
	}
}

type videoItem struct {
	watchOID string // from a verified account response, never from a phone
	Progress int    `json:"progress,omitempty"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	Image    string `json:"image"`
	Author   string `json:"author"`
	Seconds  int    `json:"seconds"`
	Origin   string `json:"origin"`
	owner    string
}

type follow struct {
	NativeWatch           bool
	NativeFrom            string
	Position              *int
	Target, Owner, Origin string
	Full, Started         bool
	Until                 time.Time
}
type shelf struct {
	Catalog map[string]seriesCatalog
	Plans   map[string]*batchPlan
	Watch   *watchList

	ModeVersion uint64
	Revision    uint64
	InFlight    *nativeMove
	Known       map[string]videoItem
	End         string
	Follow      *follow
	LastSeen    time.Time
	Notice      string
}

var cursorKey = regexp.MustCompile(`^[a-f0-9]{32}$`)
var rankIDs = map[string]bool{"0": true, "1": true, "3": true, "4": true, "5": true, "36": true, "188": true, "160": true, "181": true, "129": true}

func (f options) position(v videoItem) *int {
	if v.Origin != "history" || !f.allowed("position") || v.Progress <= 0 || v.Progress >= v.Seconds || v.Progress > 1000000 {
		return nil
	}
	return &v.Progress
}

var coverURL = regexp.MustCompile(`^https://([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)/bfs/[-a-zA-Z0-9_./@]+$`)
var mediaKey = regexp.MustCompile(`^BV[A-Za-z0-9]{10}:[1-9][0-9]{0,4}$`)
var folderKey = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

func (h *hub) shelf(id string) *shelf {
	s := h.Shelves[id]
	if s == nil {
		s = &shelf{Known: map[string]videoItem{}, LastSeen: time.Now()}
		h.Shelves[id] = s
	}
	return s
}
func (h *hub) apply(f options) {
	h.Options = f
	for k, d := range h.Devices {
		d.Files = d.Files && f.Files
		d.Clipboard = d.Clipboard && f.Clipboard
		h.Devices[k] = d
	}
	h.pruneTransfers()
	for _, s := range h.Shelves {
		s.Plans = nil
		if !f.allowed("series") {
			s.Catalog = nil
		}
		if s.Follow != nil && !f.allowed("position") {
			s.Follow.Position = nil
		}
		for k, i := range s.Known {
			if !f.allowed(i.Origin) {
				delete(s.Known, k)
			}
		}
		if !f.allowed("watchQueue") {
			s.stopAccount()
		}
		if p := s.Follow; p != nil && (!f.allowed(p.Origin) || !f.Advanced && p.Origin != "series") {
			s.Follow = nil
		}
	}
}
func (h *hub) revoke(t string) {
	h.clearTransfers(h.Devices[t].ID)
	delete(h.Devices, t)
	for _, s := range h.Shelves {
		delete(s.Catalog, t)
		delete(s.Plans, t)
		for k, i := range s.Known {
			if i.owner == t {
				delete(s.Known, k)
			}
		}
		if s.Watch != nil && s.Watch.Owner == t {
			s.stopAccount()
		}
		if s.Follow != nil && s.Follow.Owner == t {
			s.Follow = nil
		}
		if s.InFlight != nil && s.InFlight.Owner == t {
			s.InFlight = nil
		}
	}
}
func (h *hub) permitted(p pending) bool {
	if m := p.Cmd.Move; m != nil && (m.Button && !h.Options.PrevNext || !h.Options.allowed("watchQueue") || m.Owner != p.Owner || time.Now().After(m.Until)) {
		return false
	}
	_, ok := h.Devices[p.Owner]
	return ok && (!p.Standby || (h.Options.Standby && h.Options.Advanced)) && !(p.Cmd.Action == "fullscreen" && p.Cmd.Source != "" && !h.Options.Restore) && h.Options.allowed(p.Cmd.Action) && h.Options.allowed(p.Feature) && h.Options.allowed(p.Origin)
}

// Keep a short-lived catalog of destinations returned by the selected tab.
// Phones submit only a video key, never a URL, title or image location.
func (h *hub) remember(s *shelf, p pending, b json.RawMessage) {
	var d struct {
		Source, Name        string
		Rows, Parts, Season []videoItem
	}
	if json.Unmarshal(b, &d) != nil {
		return
	}
	if (p.Cmd.Action == "playlist" || p.Cmd.Action == "findSeries") && h.Options.allowed("series") && mediaKey.MatchString(d.Source) {
		if s.Catalog == nil {
			s.Catalog = map[string]seriesCatalog{}
		}
		s.Catalog[p.Owner] = seriesCatalog{d.Source, d.Name, seriesKeys(d.Parts), seriesKeys(d.Season)}
	}
	items := append(append(d.Rows, d.Parts...), d.Season...)
	if len(s.Known)+len(items) > 7000 {
		s.Known = map[string]videoItem{}
	}
	for _, i := range items {
		if !mediaKey.MatchString(i.Key) || len(i.Title) > 1200 || len(i.Image) > 800 {
			continue
		}
		i.Origin = p.Cmd.Action
		if i.Origin == "findSeries" {
			i.Origin = "playlist"
		}
		i.owner = p.Owner
		s.Known[p.Owner+"/"+i.Origin+"/"+i.Key] = i
	}
}
func (h *hub) localCommand(w http.ResponseWriter, c *command, t string, s *shelf, st state) (done bool, feature, origin string) {
	fail := func(msg string) (bool, string, string) { bad(w, 409, msg); return true, "", "" }
	f := h.Options
	if (c.Action == "openItem" || c.Action == "playWatch" || c.Action == "resumeItem" || c.Action == "restartItem") && s.busy() {
		return fail("正在切换视频，请稍候")
	}
	// Accept direct picks from older web clients without a second playlist.
	if f.allowed("watchQueue") {
		if c.Action == "later" {
			c.Action = "watchQueue"
			c.Value = 1
		}
		// Also accept the former phone UI's openItem shape.
		if c.Action == "openItem" && c.Origin == "later" {
			c.Action = "playWatch"
		}
	}
	switch c.Action {
	case "findSeries", "previewBatch", "batchStep", "cancelBatch":
		return h.groupCommand(w, c, t, s, st)
	case "watchQueue", "playWatch", "addLater", "watchView":
		return h.watchCommand(w, c, t, s, st)
	case "openItem", "resumeItem", "restartItem":
		if !f.Advanced {
			return fail("电脑端已关闭多功能版")
		}
		item, ok := s.Known[t+"/"+c.Origin+"/"+c.Item]
		if !ok || item.Key != c.Item || item.Origin != c.Origin || !f.allowed(item.Origin) {
			return fail("请重新打开当前列表后选择视频")
		}
		if c.Action == "resumeItem" || c.Action == "restartItem" {
			if item.Origin != "history" || !f.allowed(c.Action) {
				return fail("请先在电脑端允许历史续播")
			}
			if c.Action == "restartItem" {
				c.Position = new(int)
			} else {
				c.Position = f.position(item)
				if c.Position == nil {
					return fail("暂无可用进度，请刷新历史记录")
				}
			}
			c.Action = "openItem"
		}
		c.Action = "jump"
		c.Value = 0
		c.Source = st.Media
		return false, item.Origin, item.Origin
	}
	return false, "", ""
}
func (h *hub) dispatchAuto(a *agent, tab string, c command, owner, feature, origin string) bool {
	c.ID = tab
	p := pending{Automatic: true, Cmd: c, Key: token(), Reply: make(chan answer, 1), Until: time.Now().Add(3 * time.Second), Owner: owner, Feature: feature, Origin: origin}
	if !h.permitted(p) {
		return false
	}
	select {
	case a.Queue <- p:
		return true
	default:
		return false
	}
}
func (h *hub) result(client string, p pending, xerr string, b json.RawMessage) answer {
	s := h.shelf(client + "/" + p.Cmd.ID)
	if m := p.Cmd.Move; m != nil {
		if s.InFlight != m {
			return answer{Error: "播放列表已变化，请刷新"}
		}
		defer func() { s.InFlight = nil }()
	}
	if !h.permitted(p) {
		return answer{Error: "功能已关闭或设备已移除"}
	}
	if xerr != "" {
		// A synchronous error is already returned to its caller. Never echo it to every paired phone.
		if p.Automatic {
			s.Notice = xerr
		}
		return answer{Error: xerr}
	}
	switch p.Cmd.Action {
	case "watchQueue", "addLater", "dropLater", "reviewWatch":
		r := s.accountResult(p, b, h.Options)
		if p.Cmd.Action == "reviewWatch" && r.Error == "" {
			return s.prepareBatch(p, b, h.Options)
		}
		return r
	case "playlist", "findSeries", "favorites", "later", "history", "popular", "ranking", "search", "recommend", "updates":
		h.remember(s, p, b)
		if !h.Options.Covers {
			var d map[string]any
			if json.Unmarshal(b, &d) != nil {
				return answer{Error: "无效的列表"}
			}
			for _, name := range []string{"rows", "parts", "season"} {
				rows, _ := d[name].([]any)
				for _, row := range rows {
					if card, ok := row.(map[string]any); ok {
						delete(card, "image")
					}
				}
			}
			b, _ = json.Marshal(d)
		}
	case "prev", "next":
		if p.Cmd.NativeWatch && p.Cmd.Move != nil {
			if p.Cmd.Source == "" {
				return answer{Error: "播放来源已变更"}
			}
			s.Follow = &follow{NativeWatch: true, NativeFrom: p.Cmd.Source, Owner: p.Owner, Origin: "watchQueue", Until: time.Now().Add(12 * time.Second)}
			s.Notice = ""
		}
	case "jump":
		var d struct {
			Full   bool
			Opened string
		}
		if json.Unmarshal(b, &d) != nil || d.Opened != p.Cmd.Item {
			return answer{Error: "未收到切换结果"}
		}
		if !h.Options.allowed("position") {
			p.Cmd.Position = nil
		}
		s.Follow = &follow{
			NativeWatch: p.Cmd.NativeWatch,
			Position:    p.Cmd.Position, Target: p.Cmd.Item, Owner: p.Owner,
			Full:   (d.Full || p.Cmd.Value == 1) && h.Options.allowed("restore"),
			Origin: p.Origin, Until: time.Now().Add(22 * time.Second),
		}
		s.Notice = ""
	}
	return answer{Error: xerr, Data: b}
}

// Only finish explicit user jumps. Never race the native player at the end.
func (h *hub) pump(a *agent, st state) {
	if !st.LibraryCap {
		return
	}
	s := h.shelf(st.ID)
	s.LastSeen = time.Now()
	_, tab, _ := strings.Cut(st.ID, "/")
	if p := s.Follow; p != nil {
		if time.Now().After(p.Until) {
			s.Follow = nil
			s.Notice = "未确认新视频，请检查电脑播放器"
		} else if p.NativeFrom != "" {
			// Do not synthesize a jump, play or fullscreen command for a native
			// step. In particular, an unchanged URL is not an acknowledgement.
			if st.Ready && mediaKey.MatchString(st.Media) && (st.Media != p.NativeFrom || !st.NativeWatch) {
				s.Follow = nil
			}
		} else if st.Ready && st.NativeWatch == p.NativeWatch && (st.Media == p.Target ||
			p.NativeWatch && bv(st.Media) == bv(p.Target)) {
			p.Target = st.Media
			ended := st.EndID != "" && st.EndID != s.End && st.EndMedia == p.Target
			if !ended && p.Position != nil && h.Options.allowed("position") {
				if h.dispatchAuto(a, tab, command{Action: "position", Source: p.Target, Value: float64(*p.Position)}, p.Owner, "position", p.Origin) {
					p.Position = nil
				}
				return
			}
			if !ended && st.Paused && !p.Started {
				p.Started = h.dispatchAuto(a, tab, command{Action: "play", Source: p.Target}, p.Owner, p.Origin, p.Origin)
				return
			}
			if !ended && p.Full && !st.Full && h.Options.allowed("restore") {
				h.dispatchAuto(a, tab, command{Action: "fullscreen", Value: 1, Source: p.Target}, p.Owner, "restore", p.Origin)
			}
			s.Follow = nil
		}
	}
	if st.EndID != "" && st.Ready {
		s.End = st.EndID
	}
}
func (h *hub) mobileState(w http.ResponseWriter, t string) {
	tabs, online := h.tabs()
	busy := map[string]bool{}
	for id, s := range h.Shelves {
		if time.Since(s.LastSeen) > 5*time.Minute {
			delete(h.Shelves, id)
			continue
		}
		if s.busy() {
			busy[id] = true
		}
	}
	for i, v := range tabs {
		if !h.Options.allowed("watchQueue") {
			tabs[i].NativeWatch = false
			tabs[i].WatchIndex, tabs[i].WatchTotal = 0, 0
		}
		if s := h.Shelves[v.ID]; s != nil {
			if h.Options.allowed("watchQueue") && s.Watch != nil {
				tabs[i].WatchKnown = true
				tabs[i].WatchCount = len(s.Watch.Rows)
				tabs[i].QueueRevision = s.Revision
				if v.NativeWatch && h.Options.Covers {
					if j := s.Watch.index(v.Media); j >= 0 && s.Watch.Rows[j].Image != "" {
						tabs[i].Cover = s.Watch.Rows[j].Image
					}
				}
			}
			tabs[i].Notice = s.Notice
		}
		if !h.Options.Covers || !coverURL.MatchString(tabs[i].Cover) {
			tabs[i].Cover = ""
		}
		if !h.Options.Lists {
			tabs[i].PartTitle = ""
		}
	}
	live, idle := []state{}, []state{}
	for _, v := range tabs {
		if !v.Standby {
			live = append(live, v)
		} else if h.Options.Advanced && h.Options.Standby {
			idle = append(idle, v)
		}
	}
	var shutdown any
	if d := h.Devices[t]; d.App && (d.Power || d.Session) {
		shutdown = h.appPowerInfo(d)
	}
	out(w, map[string]any{"shutdown": shutdown, "standby": idle, "self": h.Devices[t], "tabs": live, "online": online, "features": h.Options, "moving": busy})
}
func pageNumber(v float64) bool { return v >= 1 && v <= 10000 && float64(int(v)) == v }
