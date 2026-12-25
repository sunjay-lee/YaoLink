package desktop

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const maxQueue = 2000

// A catalog only authorizes selections from the last collection displayed to
// this controller. It has no playback cursor and cannot drive playback.
type seriesCatalog struct {
	Source, Name  string
	Parts, Season []string
}
type batchPlan struct {
	ID, Actor, Action string
	Keys              []string
	Until, Next       time.Time
}

func groupAction(action string) bool {
	switch action {
	case "seriesStart", "findSeries", "groupAdd", "removeMany", "previewBatch", "batchStep", "cancelBatch":
		return true
	}
	return false
}
func seriesKeys(rows []videoItem) []string {
	if len(rows) > maxQueue || len(rows) < 2 {
		return nil
	}
	seen := make(map[string]bool, len(rows))
	var keys []string
	for _, v := range rows {
		if mediaKey.MatchString(v.Key) && !seen[v.Key] {
			keys = append(keys, v.Key)
			seen[v.Key] = true
		}
	}
	return keys
}
func (s *shelf) listed(t, origin, key string, f options) bool {
	if !f.allowed(origin) {
		return false
	}
	switch origin {
	case "queue":
		return slices.ContainsFunc(s.Items, func(i videoItem) bool { return i.Key == key && f.allowed(i.Origin) })
	case "watchQueue":
		return s.Watch != nil && s.Watch.index(key) >= 0
	default:
		v, ok := s.Known[t+"/"+origin+"/"+key]
		return ok && v.Key == key && v.Origin == origin
	}
}
func (s *shelf) selection(t string, c *command) ([]videoItem, bool) {
	cat, ok := s.Catalog[t]
	if !ok || c.Item != cat.Source {
		return nil, false
	}
	keys := cat.Season
	title := cat.Name
	switch c.Origin {
	case "parts":
		keys = cat.Parts
		title = "分 P · " + bv(cat.Source)
	case "season":
	default:
		return nil, false
	}
	if len(keys) < 2 {
		return nil, false
	}
	if title == "" || len(title) > 360 {
		title = "视频合集"
	}
	if c.Action == "seriesStart" {
		idx := slices.Index(keys, c.Start)
		if idx < 0 {
			return nil, false
		}
		keys = keys[idx:]
	} else if len(c.Keys) == 0 {
		return nil, false
	}
	pick := map[string]bool{}
	for _, k := range c.Keys {
		pick[k] = true
	}
	group := token()[:16]
	var rows []videoItem
	for _, key := range keys {
		if c.Action != "seriesStart" && !pick[key] {
			continue
		}
		v, ok := s.Known[t+"/playlist/"+key]
		if !ok || v.Key != key {
			return nil, false
		}
		v.Group, v.GroupName = group, title
		v.Progress = 0
		rows = append(rows, v)
	}
	return rows, len(rows) > 0 && (c.Action == "seriesStart" || len(rows) == len(c.Keys))
}
func (h *hub) groupCommand(w http.ResponseWriter, c *command, t string, s *shelf, st state) (bool, string, string) {
	fail := func(msg string) (bool, string, string) { bad(w, 409, msg); return true, "", "" }
	done := func(v any) (bool, string, string) { out(w, v); return true, "", "" }
	f := h.Options
	switch c.Action {
	case "findSeries":
		if !s.listed(t, c.Origin, c.Item, f) {
			return fail("请重新打开视频所在列表")
		}
		c.Value = 1
		return false, "findSeries", c.Origin
	case "removeMany":
		if s.Revision != c.Revision {
			return fail("队列已更新，请重新勾选")
		}
		chosen := map[string]bool{}
		for _, k := range c.Keys {
			chosen[k] = true
		}
		if len(chosen) == 0 {
			return fail("请先选择要移除的视频")
		}
		n := 0
		for _, row := range s.Items {
			if chosen[row.Key] {
				n++
			}
		}
		if len(chosen) != n {
			return fail("选中稿件已变化，请刷新")
		}
		s.removeRows(func(row videoItem) bool { return chosen[row.Key] })
		s.Revision++
		return done(map[string]any{"removed": n, "revision": s.Revision})
	case "cancelBatch":
		if b := s.Plans[t]; b != nil && b.ID == c.Ticket {
			delete(s.Plans, t)
		}
		return done(true)
	case "batchStep":
		b := s.Plans[t]
		if b == nil || c.Ticket != b.ID || time.Now().After(b.Until) || len(b.Keys) == 0 || b.Keys[0] != c.Item || !f.allowed(b.Action) {
			return fail("操作范围或权限已变更，请重新确认")
		}
		if time.Now().Before(b.Next) {
			return fail("操作过快，请稍后重试")
		}
		*c = command{ID: c.ID, Action: b.Action, Actor: b.Actor, Item: b.Keys[0]}
		b.Keys = b.Keys[1:]
		b.Next = time.Now().Add(900 * time.Millisecond)
		b.Until = time.Now().Add(2 * time.Minute)
		if len(b.Keys) == 0 {
			delete(s.Plans, t)
		}
		return false, "series", c.Action
	}
	rows, ok := s.selection(t, c)
	if !ok {
		return fail("合集或选择已变更，请重新打开")
	}
	switch c.Action {
	case "previewBatch":
		action := "addLater"
		if c.Mode == "drop" {
			action = "dropLater"
		} else if c.Mode != "add" {
			return fail("操作类型无效")
		}
		if !f.allowed(action) {
			return fail("请先在电脑端授权对应的稍后再看操作")
		}
		delete(s.Plans, t)
		*c = command{ID: c.ID, Action: "reviewWatch", Mode: c.Mode, Value: 1, ModeVersion: s.ModeVersion}
		for _, row := range rows {
			c.requested = append(c.requested, bv(row.Key)+":1")
		}
		return false, "series", action
	case "groupAdd":
		seen := map[string]bool{st.Media: true}
		for _, v := range s.Items {
			seen[v.Key] = true
		}
		added := 0
		for _, v := range rows {
			if !seen[v.Key] {
				added++
			}
		}
		if len(s.Items)+added > maxQueue {
			return fail("临时队列最多 2000 条，请减少选择")
		}
		for _, v := range rows {
			if !seen[v.Key] {
				s.Items = append(s.Items, v)
			}
		}
		if added > 0 {
			s.Revision++
			if len(s.Items) == added && !s.accountPlaying() {
				s.PauseQueue = false
			}
		}
		return done(map[string]int{"added": added, "skipped": len(rows) - added})
	case "seriesStart":
		// Place this run ahead of the pending tail without duplicating any row.
		seen := map[string]bool{}
		for _, v := range rows {
			seen[v.Key] = true
		}
		// Reordering an existing entry must not make an independent addition
		// removable by the newly created group header.
		previous := map[string]videoItem{}
		for _, v := range s.Items {
			previous[v.Key] = v
		}
		for i := range rows {
			if v, ok := previous[rows[i].Key]; ok {
				rows[i].Group = v.Group
				rows[i].GroupName = v.GroupName
				rows[i].Played = v.Played
			}
		}
		// Insert a run at the cursor, leaving both history and the old tail in order.
		rest := make([]videoItem, 0, len(rows)+len(s.Items))
		split := s.nextIndex()
		for _, v := range s.Items[:split] {
			if !seen[v.Key] {
				rest = append(rest, v)
			}
		}
		rest = append(rest, rows...)
		for _, v := range s.Items[split:] {
			if !seen[v.Key] {
				rest = append(rest, v)
			}
		}
		if len(rest) > maxQueue {
			return fail("临时队列超过 2000 条，请先整理队列")
		}
		id := c.ID
		*c = s.prepareJump(st, t, rows[0], false, f)
		c.ID = id
		c.Move.Plan = rest
		c.Move.Watch = false
		return false, "seriesStart", "playlist"
	}
	return fail("未知操作")
}

// Review and mutation are separate requests. The revision, viewer and the
// exact ordered set of BV keys are derived from extension replies only.
func (s *shelf) prepareBatch(p pending, b json.RawMessage, f options) answer {
	var d struct{ Actor string }
	if json.Unmarshal(b, &d) != nil || s.Watch == nil {
		return answer{Error: "无法核对账号"}
	}
	if v, e := strconv.ParseUint(d.Actor, 10, 64); e != nil || v == 0 {
		return answer{Error: "请在电脑登录 B 站后重试"}
	}
	action := "addLater"
	drop := p.Cmd.Mode == "drop"
	if drop {
		action = "dropLater"
	}
	if !f.allowed(action) {
		return answer{Error: "权限已关闭"}
	}
	keys := []string{}
	seen := map[string]bool{}
	for _, k := range p.Cmd.requested {
		if !seen[k] && (s.Watch.index(k) >= 0) == drop {
			keys = append(keys, k)
		}
		seen[k] = true
	}
	// Bilibili prepends new entries. Submit in reverse to preserve the selected order.
	if !drop {
		slices.Reverse(keys)
	}
	plan := &batchPlan{ID: token(), Actor: d.Actor, Action: action, Keys: keys, Until: time.Now().Add(2 * time.Minute)}
	if s.Plans == nil {
		s.Plans = map[string]*batchPlan{}
	}
	s.Plans[p.Owner] = plan
	raw, _ := json.Marshal(map[string]any{"ticket": plan.ID, "keys": keys, "total": len(seen)})
	return answer{Data: raw}
}
