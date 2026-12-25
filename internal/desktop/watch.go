package desktop

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The ordered account snapshot has its own cursor, independent of the temporary list.
// The client cannot supply the snapshot.
type watchList struct {
	Synced            int64
	Rows              []videoItem
	Owner             string
	Started           bool
	Insert            videoItem
	Interlude, Anchor string
	Current           string
	Detached          string
	Gap               int
}

func bv(key string) string { a, _, _ := strings.Cut(key, ":"); return a }
func (q *watchList) index(key string) int {
	return slices.IndexFunc(q.Rows, func(i videoItem) bool { return bv(i.Key) == bv(key) })
}

// Preserve a cursor between surviving neighbours when a refresh or a
// confirmed removal removes the playing row. Never reinsert it on the account.
func (q *watchList) replace(rows []videoItem) {
	old := q.Rows
	anchor := q.Current
	if q.Interlude != "" {
		anchor = q.Anchor
	}
	i := q.index(anchor)
	if i < 0 && anchor != "" && anchor == q.Detached {
		i = q.Gap
	}
	q.Rows = rows
	q.Detached = ""
	if !q.Started || anchor == "" || i < 0 || q.index(anchor) >= 0 || len(rows) == 0 {
		return
	}
	q.Detached = anchor
	q.Gap = 0
	idx := make(map[string]int, len(rows))
	for j, item := range rows {
		idx[bv(item.Key)] = j
	}
	for k := i; k < len(old); k++ {
		if j, ok := idx[bv(old[k].Key)]; ok {
			q.Gap = j
			return
		}
	}
	for k := i - 1; k >= 0; k-- {
		if j, ok := idx[bv(old[k].Key)]; ok {
			q.Gap = j + 1
			return
		}
	}
	// The two snapshots have no common neighbour. Do not guess the next row.
	q.Detached = ""
}
func (q *watchList) step(media string, prev bool) (videoItem, bool) {
	if !prev && q.Insert.Key != "" && q.Insert.Key != media {
		return q.Insert, true
	}
	i := q.index(media)
	extra := q.Interlude != "" && media == q.Interlude
	if extra {
		i = q.index(q.Anchor)
	}
	if q.Detached != "" && (bv(media) == bv(q.Detached) || extra && q.Anchor == q.Detached) {
		i = q.Gap
		if prev {
			i--
		}
	} else if prev {
		if !extra {
			i--
		}
	} else {
		i++
	}
	if i < 0 || i >= len(q.Rows) {
		return videoItem{}, false
	}
	return q.Rows[i], true
}
func (q *watchList) accept(m *queueMove) {
	// A direct selection supersedes a previously scheduled one-off insertion.
	if !m.Automatic && !m.Button {
		q.Insert = videoItem{}
	}
	if q.Insert.Key != "" && q.Insert.Key == m.To.Key {
		if q.Interlude == "" || m.From.Key != q.Interlude {
			q.Anchor = m.From.Key
		}
		q.Interlude = m.To.Key
		// Do not immediately replay the inserted video if it was next anyway.
		if i := q.index(q.Anchor); i >= 0 && i+1 < len(q.Rows) && q.Rows[i+1].Key == q.Interlude {
			q.Interlude, q.Anchor = "", ""
		}
		q.Insert = videoItem{}
	} else {
		q.Interlude, q.Anchor = "", ""
	}
	q.Started = true
	q.Current = m.To.Key
	if q.Interlude == "" {
		q.Detached = ""
	}
}
func (s *shelf) stopAccount() {
	if s.Watch != nil {
		if s.Watch.Started {
			s.PauseQueue = true
		}
		s.Watch = nil
		s.Revision++
		if s.InFlight != nil && s.InFlight.Watch {
			s.InFlight = nil
		}
	}

	s.ModeVersion++
}
func (s *shelf) watchData(f options) json.RawMessage {
	q := s.Watch
	rows := q.Rows
	if !f.Covers {
		rows = slices.Clone(rows)
		for i := range rows {
			rows[i].Image = ""
		}
	}
	b, _ := json.Marshal(map[string]any{"rows": rows, "synced": q.Synced, "revision": s.Revision, "active": q.Started, "auto": f.allowed("auto"), "insert": q.Insert.Title})
	return b
}

func (s *shelf) accountResult(p pending, b json.RawMessage, f options) answer {
	var payload struct {
		Rows     []videoItem
		Verified bool
	}
	adding := p.Cmd.Action == "addLater" || p.Cmd.Action == "dropLater"
	if json.Unmarshal(b, &payload) != nil || payload.Rows == nil || len(payload.Rows) > 1000 {
		return answer{Error: "没有收到完整的稍后再看列表，请刷新核对"}
	}
	rows := make([]videoItem, 0, len(payload.Rows))
	seen := map[string]bool{}
	for _, r := range payload.Rows {
		if !mediaKey.MatchString(r.Key) || len(r.Title) > 1200 || len(r.Image) > 800 || seen[bv(r.Key)] {
			continue
		}
		r.Group, r.GroupName, r.Played = "", "", 0
		r.Origin, r.owner = "watchQueue", p.Owner
		seen[bv(r.Key)] = true
		rows = append(rows, r)
	}
	if adding && (!payload.Verified || seen[bv(p.Cmd.Item)] != (p.Cmd.Action == "addLater")) {
		return answer{Error: "无法确认操作结果，请先刷新稍后再看"}
	}
	if !adding && (s.ModeVersion != p.Cmd.ModeVersion || s.busy()) {
		return answer{Error: "播放来源已变更，请重新打开队列"}
	}
	if s.Watch == nil {
		s.Watch = &watchList{}
		s.ModeVersion++
	}
	if s.Watch.Started && len(rows) == 0 {
		s.Watch.Started = false
		s.PauseQueue = true
	}
	s.Watch.replace(rows)
	s.Watch.Synced = time.Now().Unix()
	// A refresh alone must not transfer an active session to a second controller.
	if !s.Watch.Started || s.Watch.Owner == "" {
		s.Watch.Owner = p.Owner
	}
	for i := range rows {
		rows[i].owner = s.Watch.Owner
	}
	s.Revision++
	s.Notice = ""
	if adding {
		return answer{Data: json.RawMessage(`{"verified":true}`)}
	}
	return answer{Data: s.watchData(f)}
}

// Return the browser command only for explicit account reads, writes or a
// validated video jump. Switching back never sends a write to Bilibili.
func (h *hub) watchCommand(w http.ResponseWriter, c *command, t string, s *shelf, st state) (bool, string, string) {
	fail := func(msg string) (bool, string, string) { bad(w, 409, msg); return true, "", "" }
	f := h.Options
	if !f.allowed(c.Action) {
		return fail("该功能已关闭")
	}
	switch c.Action {
	case "useTemp":
		if s.busy() {
			return fail("正在切换视频，请稍候")
		}
		s.stopAccount()
		c.Action = "queue"
		return h.localCommand(w, c, t, s, st)
	case "watchView":
		if s.Watch == nil {
			return fail("已切回临时队列")
		}
		out(w, s.watchData(f))
		return true, "", ""
	case "watchQueue":
		if s.busy() {
			return fail("正在切换视频，请稍候")
		}
		c.ModeVersion = s.ModeVersion
		return false, "watchQueue", ""
	case "playWatch":
		if s.Watch == nil || s.busy() {
			return fail("队列已变化或正在切换视频")
		}
		n := s.Watch.index(c.Item)
		if n < 0 || s.Watch.Rows[n].Key != c.Item {
			return fail("请刷新稍后再看")
		}
		id := c.ID
		*c = s.prepareJump(st, t, s.Watch.Rows[n], false, f)
		c.Move.Watch = true
		c.ID = id
		return false, "watchQueue", "watchQueue"
	case "addLater":
		valid := false
		if c.Origin == "queue" {
			valid = slices.ContainsFunc(s.Items, func(i videoItem) bool { return i.Key == c.Item && f.allowed(i.Origin) })
		} else {
			item, ok := s.Known[t+"/"+c.Origin+"/"+c.Item]
			valid = ok && item.Origin == c.Origin && item.Key == c.Item && f.allowed(item.Origin)
		}
		if !valid || !mediaKey.MatchString(c.Item) {
			return fail("请从已授权的列表选择视频")
		}
		c.Source = ""
		return false, "addLater", c.Origin
	}
	return fail("未知的队列请求")
}

func (s *shelf) accountPlaying() bool { return s.Watch != nil && s.Watch.Started }
