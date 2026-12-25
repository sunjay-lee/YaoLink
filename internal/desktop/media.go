package desktop

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Switches are enforced both before a command is queued and before delivery.
type options struct {
	Series, LaterWrite, LaterDelete                                                                                          bool
	Updates                                                                                                                  bool
	Standby                                                                                                                  bool
	Search, Recommend, Files, Clipboard                                                                                      bool
	History, Resume, Popular, Ranking                                                                                        bool
	Advanced, Favorites, Later, Queue, Auto, Lists, Covers, Fullscreen, Restore, Rate, Danmu, System, Seek, Volume, PrevNext bool
}

func defaults() options {
	return options{Series: true, Standby: true, Popular: true, Ranking: true, Advanced: true, Queue: true, Auto: true, Lists: true, Covers: true, Fullscreen: true, Restore: true, Rate: true, Danmu: true, System: true, Seek: true, Volume: true, PrevNext: true}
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
	if !f.allowed("series") {
		f.LaterDelete = false
	}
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
	case "later":
		return f.Advanced && f.Later
	case "watchQueue", "playWatch", "watchView":
		return f.Advanced && f.Queue && f.Later
	case "addLater":
		return f.Advanced && f.Queue && f.Later && f.LaterWrite
	case "queue", "useTemp":
		return f.Advanced && f.Queue
	case "auto":
		return f.Advanced && f.Queue && f.Auto
	case "series", "groupAdd", "previewBatch", "batchStep":
		return f.Lists && f.Series && f.allowed("queue")
	case "seriesStart":
		return f.allowed("series") && f.allowed("auto")
	case "findSeries":
		return f.Lists && f.Advanced
	case "dropLater":
		return f.allowed("watchQueue") && f.LaterDelete
	case "removeMany":
		return f.allowed("queue")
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
	Played    uint64 `json:"played,omitempty"` // Local playback order only, never supplied by a client.
	Group     string `json:"group,omitempty"`
	GroupName string `json:"groupName,omitempty"`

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
	Move                  *queueMove
	Direct                bool
	Position              *int
	Target, Owner, Origin string
	Full, Started         bool
	Until                 time.Time
}
type shelf struct {
	Catalog    map[string]seriesCatalog
	Plans      map[string]*batchPlan
	PauseQueue bool
	Watch      *watchList

	ModeVersion uint64
	Home        videoItem
	Gap         int
	Now         videoItem
	Revision    uint64
	InFlight    *queueMove
	Known       map[string]videoItem
	Items       []videoItem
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
		} else if s.Watch != nil && !f.allowed(s.Watch.Insert.Origin) {
			s.Watch.Insert = videoItem{}
		}
		s.pruneHistory(func(i videoItem) bool { return f.allowed("queue") && f.allowed(i.Origin) })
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
		if s.Watch != nil {
			if s.Watch.Owner == t {
				s.stopAccount()
			} else if s.Watch.Insert.owner == t {
				s.Watch.Insert = videoItem{}
			}
		}
		s.pruneHistory(func(i videoItem) bool { return i.owner != t })
		if s.Follow != nil && s.Follow.Owner == t {
			s.Follow = nil
		}
	}
}
func (h *hub) permitted(p pending) bool {
	if m := p.Cmd.Move; m != nil {
		if m.Button && !h.Options.PrevNext || !h.Options.allowed("queue") || !h.Options.allowed(m.To.Origin) || time.Now().After(m.Until) {
			return false
		}
		if _, ok := h.Devices[m.To.owner]; !ok {
			return false
		}
	}
	if p.Cmd.Actor != "" && (!h.Options.allowed("series") || !h.Options.allowed(p.Cmd.Action)) {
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
		i.Group, i.GroupName, i.Played = "", "", 0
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
	if c.Action != "queue" && c.Action != "watchView" && c.Action != "cancelBatch" && s.busy() {
		return fail("正在切换视频，请稍候")
	}
	// "Mine" and "Queue" both use the same full, ordered account snapshot.
	// Reading one page must not select a new playback source.
	if f.allowed("watchQueue") {
		if c.Action == "later" && pageNumber(c.Value) {
			c.laterPage = int(c.Value)
			c.Action = "watchQueue"
			c.Value = 1
		}
		// Also accept the former phone UI's openItem shape.
		if c.Action == "openItem" && c.Origin == "later" {
			c.Action = "playWatch"
		}
	}
	switch c.Action {
	case "seriesStart", "findSeries", "groupAdd", "removeMany", "previewBatch", "batchStep", "cancelBatch":
		return h.groupCommand(w, c, t, s, st)
	case "watchQueue", "playWatch", "addLater", "useTemp", "watchView":
		return h.watchCommand(w, c, t, s, st)
	case "openItem", "resumeItem", "restartItem", "enqueue", "insert":
		if !f.Advanced {
			return fail("电脑端已关闭多功能版")
		}
		item, ok := s.Known[t+"/"+c.Origin+"/"+c.Item]
		if c.Origin == "watchQueue" && c.Action == "enqueue" && s.Watch != nil {
			if idx := s.Watch.index(c.Item); idx >= 0 {
				item = s.Watch.Rows[idx]
				item.owner = t
				ok = true
			}
		}
		if !ok || item.Key != c.Item || item.Origin != c.Origin || !f.allowed(item.Origin) {
			return fail("请重新打开当前列表后选择视频")
		}
		if item.Origin == "watchQueue" {
			item.Origin = "later"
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
		if c.Action == "openItem" {
			// The source of a direct card is explicit. Matching a retained row
			// in another list must not silently start that list.
			c.Action = "jump"
			c.Value = 0
			c.Source = st.Media
			return false, item.Origin, item.Origin
		}
		if !f.allowed("queue") {
			return fail("电脑端已关闭队列")
		}
		if c.Action == "insert" {
			if item.Key == st.Media {
				return fail("当前视频正在播放")
			}
			if s.accountPlaying() {
				s.Watch.Insert = item
				s.Revision++
				out(w, map[string]any{"inserted": true})
				return true, "", ""
			}
		}
		for i, v := range s.Items {
			if v.Key == item.Key {
				if c.Action == "enqueue" {
					out(w, map[string]any{"duplicate": true, "count": len(s.Items)})
					return true, "", ""
				}
				item = v
				if i < s.Gap {
					s.Gap--
				}
				s.Items = slices.Delete(s.Items, i, i+1)
				break
			}
		}
		if len(s.Items) >= maxQueue {
			return fail("队列已满，最多 2000 项")
		}
		// A duplicate, a failed add or simply browsing must not restart a paused list.
		if c.Action == "insert" || (len(s.Items) == 0 && !s.accountPlaying()) {
			s.PauseQueue = false
		}
		if c.Action == "insert" {
			s.Items = slices.Insert(s.Items, s.nextIndex(), item)
		} else {
			s.Items = append(s.Items, item)
		}
		s.Notice = ""
	case "queue", "clear", "removeItem", "moveUp", "moveDown", "playQueued":
		if !f.allowed("queue") {
			return fail("电脑端已关闭队列")
		}
		if c.Action == "clear" {
			s.Items = nil
			s.resetCursor()
			s.Notice = ""
		} else if c.Action != "queue" {
			idx := s.index(c.Item)
			if idx < 0 {
				return fail("队列已更新，请刷新")
			}
			switch c.Action {
			case "moveDown":
				if idx+1 < len(s.Items) {
					s.Items[idx], s.Items[idx+1] = s.Items[idx+1], s.Items[idx]
				}
			case "moveUp":
				if idx > 0 {
					s.Items[idx], s.Items[idx-1] = s.Items[idx-1], s.Items[idx]
				}
			case "removeItem":
				s.removeRows(func(row videoItem) bool { return row.Key == c.Item })
			case "playQueued":
				id := c.ID
				*c = s.prepareJump(st, t, s.Items[idx], false, f)
				c.Move.Watch = false
				c.ID = id
				return false, "queue", s.Items[idx].Origin
			}
		}
	default:
		return false, "", ""
	}
	if c.Action != "queue" {
		s.Revision++
	}
	rows := s.Items
	if !f.Covers {
		rows = append([]videoItem(nil), rows...)
		for n := range rows {
			rows[n].Image = ""
		}
	}
	var current, next string
	if !s.accountPlaying() && !s.PauseQueue {
		current = s.Now.Key
		item, _ := s.nextItem(st.Media)
		next = item.Key
	}
	out(w, map[string]any{"rows": rows, "count": len(rows), "auto": f.allowed("auto"), "active": current != "", "current": current, "next": next, "revision": s.Revision})
	return true, "", ""
}
func (h *hub) dispatchAuto(a *agent, tab string, c command, owner, feature, origin string) bool {
	c.ID = tab
	p := pending{Cmd: c, Key: token(), Reply: make(chan answer, 1), Until: time.Now().Add(3 * time.Second), Owner: owner, Feature: feature, Origin: origin}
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
			return answer{Error: "队列已变化，请刷新"}
		}
		defer func() { s.InFlight = nil }()
	}
	if !h.permitted(p) {
		return answer{Error: "功能已关闭或设备已移除"}
	}
	if xerr != "" {
		if p.Feature != "" {
			s.Notice = xerr
		}
		return answer{Error: xerr}
	}
	switch p.Cmd.Action {
	case "pick":
		// Tapping the already selected episode does not leave either queue.
		if p.Cmd.Source != "" && p.Cmd.Source == p.Cmd.Item {
			break
		}
		s.PauseQueue = true
		if s.Watch != nil {
			s.Watch.Started = false
		}
		s.resetCursor()
	case "watchQueue", "addLater", "dropLater", "reviewWatch":
		r := s.accountResult(p, b, h.Options)
		if r.Error == "" && p.Cmd.laterPage > 0 {
			// Return only this page to Mine. The desktop keeps neighbouring pages
			// for transport commands and only authorizes visible rows for quick-add.
			rows := s.Watch.Rows
			page := p.Cmd.laterPage
			const size = 20
			visible := slices.Clone(rows[min((page-1)*size, len(rows)):min(page*size, len(rows))])
			for i := range visible {
				visible[i].Origin = "later"
				if !h.Options.Covers {
					visible[i].Image = ""
				}
			}
			pageData, _ := json.Marshal(map[string]any{"page": page, "rows": visible, "total": len(rows), "more": page*size < len(rows)})
			p.Cmd.Action = "later"
			h.remember(s, p, pageData)
			return answer{Data: pageData}
		}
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
		s.Follow = &follow{Move: p.Cmd.Move, Direct: p.Cmd.Move == nil, Position: p.Cmd.Position, Target: p.Cmd.Item, Owner: p.Owner, Full: (d.Full || p.Cmd.Value == 1) && h.Options.allowed("restore"), Origin: p.Origin, Until: time.Now().Add(22 * time.Second)}
		s.Notice = ""
	}
	return answer{Error: xerr, Data: b}
}

// Consume each ended event once and continue playback without a phone timer.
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
		} else if st.Media == p.Target && st.Ready {
			// Only commit a move when both the target key and player are ready.
			if m := p.Move; m != nil {
				if _, exists := h.Devices[m.To.owner]; !exists || !h.Options.allowed(m.To.Origin) || !h.Options.allowed("queue") || (m.Watch && s.Watch == nil) || (m.Plan != nil && !h.Options.allowed("seriesStart")) {
					s.Follow = nil
					return
				}
				// An unrelated controller may have been revoked while the target loaded.
				if m.Plan != nil {
					m.Plan = slices.DeleteFunc(m.Plan, func(item videoItem) bool {
						_, trusted := h.Devices[item.owner]
						return !trusted || !h.Options.allowed(item.Origin)
					})
				}
				if _, ok := h.Devices[m.From.owner]; !ok || !h.Options.allowed(m.From.Origin) {
					m.From = videoItem{}
				}
				s.finishMove(m)
				s.markPlaying(st)
				p.Move = nil
			} else if p.Direct {
				p.Direct = false
				s.resetCursor()
				s.PauseQueue = true
				if s.Watch != nil {
					s.Watch.Started = false
					s.Watch.Insert = videoItem{}
					s.Watch.Interlude = ""
					s.Watch.Anchor = ""
				}
			}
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
	if !s.busy() && s.Now.Key != "" && st.Ready && st.Media != "" && st.Media != s.Now.Key {
		s.resetCursor()
		s.PauseQueue = !s.accountPlaying()
	}
	if w := s.Watch; w != nil && w.Started && !s.busy() && st.Ready && st.Media != "" &&
		st.Media != w.Interlude && bv(st.Media) != bv(w.Detached) && w.index(st.Media) < 0 {
		w.Started = false
		s.PauseQueue = true
		w.Interlude, w.Anchor = "", ""
		s.Revision++
	}
	s.markPlaying(st)
	if st.EndID != "" && st.EndID != s.End {
		// The extension repeats the same EndID briefly. Wait for the ready snapshot.
		if f := s.Follow; f != nil && f.Target == st.Media && st.EndMedia == st.Media && !st.Ready {
			return
		}
		s.End = st.EndID
		if s.busy() || st.EndMedia != st.Media {
			return
		}
		if s.PauseQueue || !h.Options.allowed("auto") || s.Follow != nil || st.EndMedia != st.Media {
			return
		}
		next, ok := s.nextItem(st.Media)
		if !ok || s.busy() {
			return
		}
		cmd := s.prepareJump(st, next.owner, next, false, h.Options)
		cmd.Move.Automatic = true
		if !h.dispatchAuto(a, tab, cmd, next.owner, "auto", next.Origin) {
			s.InFlight = nil
			s.Notice = "接播未完成，请在队列中点播"
		}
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
		if s := h.Shelves[v.ID]; s != nil {
			if h.Options.allowed("queue") {
				tabs[i].Count = len(s.Items)
				tabs[i].QueueActive = s.Now.Key != ""
				tabs[i].QueuePaused = s.PauseQueue
				_, tabs[i].QueuePrev = s.previousItem()
				tabs[i].QueuePending = len(s.Items) - s.nextIndex()
				tabs[i].QueueRevision = s.Revision
				tabs[i].QueueMode = "temp"
				tabs[i].TempCount = len(s.Items)
				if s.Watch != nil && h.Options.allowed("watchQueue") {
					tabs[i].WatchKnown = true
					tabs[i].WatchCount = len(s.Watch.Rows)
					if s.Watch.Started {
						tabs[i].QueueMode = "account"
						tabs[i].Count = len(s.Watch.Rows)
						tabs[i].QueueActive = true
						_, tabs[i].QueuePrev = s.Watch.step(tabs[i].Media, true)
					}
				}
			}
			tabs[i].Notice = s.Notice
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
	if d := h.Devices[t]; d.App && d.Power {
		shutdown = h.powerInfo(d.ID)
	}
	out(w, map[string]any{"shutdown": shutdown, "standby": idle, "self": h.Devices[t], "tabs": live, "online": online, "features": h.Options, "moving": busy})
}
func pageNumber(v float64) bool { return v >= 1 && v <= 10000 && float64(int(v)) == v }
