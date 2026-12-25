package desktop

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const maxSelection = 2000

// A catalog only authorizes selections from the last collection displayed to
// this controller. It has no playback cursor and cannot drive playback.
type seriesCatalog struct {
	Source, Name  string
	Parts, Season []string
}
type batchPlan struct {
	ID, Actor, Action, Feature string
	Keys                       []string
	Until, Next                time.Time
}

func groupAction(action string) bool {
	switch action {
	case "findSeries", "previewBatch", "batchStep", "cancelBatch":
		return true
	}
	return false
}
func seriesKeys(rows []videoItem) []string {
	if len(rows) > maxSelection || len(rows) < 2 {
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
	switch c.Origin {
	case "parts":
		keys = cat.Parts
	case "season":
	default:
		return nil, false
	}
	if len(keys) < 2 || len(c.Keys) == 0 {
		return nil, false
	}
	pick := map[string]bool{}
	for _, k := range c.Keys {
		pick[k] = true
	}
	var rows []videoItem
	for _, key := range keys {
		if !pick[key] {
			continue
		}
		v, ok := s.Known[t+"/playlist/"+key]
		if !ok || v.Key != key {
			return nil, false
		}
		v.Progress = 0
		rows = append(rows, v)
	}
	return rows, len(rows) > 0 && len(rows) == len(c.Keys)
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
	case "cancelBatch":
		if b := s.Plans[t]; b != nil && b.ID == c.Ticket {
			delete(s.Plans, t)
		}
		return done(true)
	case "batchStep":
		b := s.Plans[t]
		if b == nil || c.Ticket != b.ID || time.Now().After(b.Until) || len(b.Keys) == 0 || b.Keys[0] != c.Item || !f.allowed(b.Action) || !f.allowed(b.Feature) || s.Watch == nil || s.Watch.Actor != b.Actor {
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
		return false, b.Feature, c.Action
	}
	if c.Action != "previewBatch" || len(c.Keys) == 0 || len(c.Keys) > maxSelection {
		return fail("请先选择稿件")
	}
	action := "addLater"
	if c.Mode == "drop" {
		action = "dropLater"
	} else if c.Mode != "add" {
		return fail("操作类型无效")
	}
	if !f.allowed(action) {
		return fail("请先在电脑端授权对应的稍后再看操作")
	}
	scope := "series"
	var requested []string
	if c.Origin == "watchQueue" {
		scope = "watchQueue"
		if action != "dropLater" || c.Item != "" || s.Watch == nil || s.Watch.Actor == "" || c.Revision != s.Revision {
			return fail("账号或列表已变化，请刷新后重新勾选")
		}
		// The browser snapshot, never the row number supplied by a client,
		// determines which exact BV keys can appear on the confirmation sheet.
		chosen := map[string]bool{}
		for _, k := range c.Keys {
			chosen[k] = true
		}
		for _, row := range s.Watch.Rows {
			if chosen[row.Key] {
				requested = append(requested, row.Key)
			}
		}
		if len(requested) != len(c.Keys) {
			return fail("选中项已变化，请重新勾选")
		}
	} else {
		rows, ok := s.selection(t, c)
		if !f.allowed(scope) || !ok {
			return fail("合集或选择已变更，请重新打开")
		}
		for _, row := range rows {
			requested = append(requested, bv(row.Key)+":1")
		}
	}
	delete(s.Plans, t)
	*c = command{ID: c.ID, Action: "reviewWatch", Mode: c.Mode, Value: 1, ModeVersion: s.ModeVersion, Revision: s.Revision, requested: requested}
	return false, scope, action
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
	plan := &batchPlan{ID: token(), Feature: p.Feature, Actor: d.Actor, Action: action, Keys: keys, Until: time.Now().Add(2 * time.Minute)}
	if s.Plans == nil {
		s.Plans = map[string]*batchPlan{}
	}
	s.Plans[p.Owner] = plan
	raw, _ := json.Marshal(map[string]any{"ticket": plan.ID, "keys": keys, "total": len(seen)})
	return answer{Data: raw}
}
