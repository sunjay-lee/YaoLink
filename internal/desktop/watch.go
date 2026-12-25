package desktop

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The account snapshot authorizes direct picks. Playback order and the
// current row belong to the Bilibili player, including shuffle and looping.
type watchList struct {
	Synced int64
	Rows   []videoItem
	Owner  string
	Actor  string
}

// A short guard prevents double taps while Bilibili loads a new document.
type nativeMove struct {
	Owner  string
	Button bool
	Until  time.Time
}

func (s *shelf) busy() bool {
	if s.InFlight != nil && time.Now().After(s.InFlight.Until) {
		s.InFlight = nil
	}
	return s.InFlight != nil || (s.Follow != nil && time.Now().Before(s.Follow.Until))
}
func (s *shelf) step(st state, owner string, c *command, f options) (bool, string) {
	if s.busy() {
		return false, "正在切换视频，请稍候"
	}
	if !st.NativeWatch || !f.allowed("watchQueue") {
		return false, ""
	}
	return s.nativeStep(st, owner, c)
}

func bv(key string) string { a, _, _ := strings.Cut(key, ":"); return a }
func (q *watchList) index(key string) int {
	return slices.IndexFunc(q.Rows, func(i videoItem) bool { return bv(i.Key) == bv(key) })
}

// Keep native control requests in flight until the selected media changes.
// There is deliberately no target BV here. Bilibili alone chooses it.
func (s *shelf) nativeStep(st state, owner string, c *command) (bool, string) {
	if !st.NativeWatch || !st.Ready || !mediaKey.MatchString(st.Media) {
		return false, "稍后再看播放器尚未就绪，请稍后重试"
	}
	m := &nativeMove{
		Owner: owner, Button: true, Until: time.Now().Add(9 * time.Second),
	}
	s.InFlight = m
	*c = command{ID: c.ID, Action: c.Action, NativeWatch: true, Source: st.Media, Move: m}
	return true, ""
}

func (s *shelf) stopAccount() {
	s.Watch = nil
	s.Plans = nil
	s.InFlight = nil
	s.Revision++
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
	b, _ := json.Marshal(map[string]any{"rows": rows, "synced": q.Synced, "revision": s.Revision, "native": true})
	return b
}

func (s *shelf) accountResult(p pending, b json.RawMessage, f options) answer {
	var payload struct {
		Rows []struct {
			videoItem
			OID string `json:"oid"`
		}
		Verified bool
		Actor    string
	}
	adding := p.Cmd.Action == "addLater" || p.Cmd.Action == "dropLater"
	if json.Unmarshal(b, &payload) != nil || payload.Rows == nil || len(payload.Rows) > 1000 {
		return answer{Error: "没有收到完整的稍后再看列表，请刷新核对"}
	}
	rows := make([]videoItem, 0, len(payload.Rows))
	seen := map[string]bool{}
	for _, entry := range payload.Rows {
		r := entry.videoItem
		if len(entry.OID) <= 19 && folderKey.MatchString(entry.OID) {
			r.watchOID = entry.OID
		}
		if !mediaKey.MatchString(r.Key) || len(r.Title) > 1200 || len(r.Image) > 800 || seen[bv(r.Key)] {
			continue
		}
		r.Origin, r.owner = "watchQueue", p.Owner
		seen[bv(r.Key)] = true
		rows = append(rows, r)
	}
	if adding && (!payload.Verified || seen[bv(p.Cmd.Item)] != (p.Cmd.Action == "addLater")) {
		return answer{Error: "写入结果尚未确认，请稍后查看列表，勿重复提交"}
	}
	if !adding && s.ModeVersion != p.Cmd.ModeVersion {
		return answer{Error: "列表已更新，请刷新重试"}
	}
	actor := payload.Actor
	if adding && (actor == "" || p.Cmd.Actor != "" && actor != p.Cmd.Actor) {
		return answer{Error: "账号校验未通过，请在电脑核对稍后再看"}
	}
	if p.Cmd.Action == "reviewWatch" && p.Feature == "watchQueue" && (s.Watch == nil || actor == "" || s.Watch.Actor != actor || p.Cmd.Revision != s.Revision) {
		return answer{Error: "账号或稍后再看已变更，请刷新后重新选择"}
	}
	if s.Watch == nil || actor != s.Watch.Actor || !slices.EqualFunc(rows, s.Watch.Rows, func(a, b videoItem) bool { return a.Key == b.Key && a.watchOID == b.watchOID }) {
		s.Revision++
		s.ModeVersion++
	}
	s.Watch = &watchList{Rows: rows, Synced: time.Now().Unix(), Owner: p.Owner, Actor: actor}
	s.Notice = ""
	if adding {
		result := map[string]any{"verified": true}
		if plan := s.Plans[p.Owner]; p.Cmd.Actor != "" && plan != nil && plan.Actor == actor && plan.Action == p.Cmd.Action {
			// Count network & verification time toward the server-side 900 ms minimum.
			// Durations are relative so a phone and desktop need not share a clock.
			result["waitMs"] = max(0, time.Until(plan.Next).Milliseconds()+15)
		} else if p.Feature == "watchQueue" && p.Cmd.Action == "dropLater" {
			// Return the final verified list once. No extra refresh or loading screen.
			result["watch"] = s.watchData(f)
		}
		data, _ := json.Marshal(result)
		return answer{Data: data}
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
	case "watchView":
		if s.Watch == nil {
			return fail("请刷新稍后再看")
		}
		out(w, s.watchData(f))
		return true, "", ""
	case "watchQueue":
		c.ModeVersion = s.ModeVersion
		return false, "watchQueue", ""
	case "playWatch":
		if s.Watch == nil || s.busy() {
			return fail("列表已变化或正在切换视频")
		}
		n := s.Watch.index(c.Item)
		if n < 0 || s.Watch.Rows[n].Key != c.Item {
			return fail("请刷新稍后再看")
		}
		row := s.Watch.Rows[n]
		m := &nativeMove{Owner: t, Until: time.Now().Add(12 * time.Second)}
		s.InFlight = m
		*c = command{ID: c.ID, Action: "jump", Source: st.Media, Item: row.Key, Move: m, NativeWatch: true, WatchOID: row.watchOID}
		if st.Full || st.EndFull && st.EndMedia == st.Media {
			c.Value = 1
		}
		return false, "watchQueue", "watchQueue"
	case "addLater":
		item, ok := s.Known[t+"/"+c.Origin+"/"+c.Item]
		valid := ok && item.Origin == c.Origin && item.Key == c.Item && f.allowed(item.Origin)
		if !valid || !mediaKey.MatchString(c.Item) {
			return fail("请从已授权的列表选择视频")
		}
		c.Source = ""
		return false, "addLater", c.Origin
	}
	return fail("未知的稍后再看请求")
}
