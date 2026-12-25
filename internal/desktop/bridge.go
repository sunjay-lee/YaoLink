package desktop

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

// Only a live, paired fullscreen command may request one local activation.
func (h *hub) consumeActivation(client, key string) bool {
	a := h.Agents[client]
	if a == nil {
		return false
	}
	p, ok := a.Waiting[key]
	if !ok || p.Triggered || p.Cmd.Action != "fullscreen" || p.Cmd.Value != 1 || time.Now().After(p.Until) {
		return false
	}
	if !h.permitted(p) {
		return false
	}
	p.Triggered = true
	a.Waiting[key] = p
	return true
}
func (h *hub) bridge(w http.ResponseWriter, r *http.Request) {
	var x struct {
		Client, Key, Error, Trigger, Version string
		Data                                 json.RawMessage
		Tabs                                 []state
	}
	if !decode(w, r, &x) {
		return
	}
	if len(x.Client) != 24 || strings.Contains(x.Client, "/") || len(x.Tabs) > 120 {
		bad(w, 400, "invalid")
		return
	}
	h.Lock()
	if x.Trigger != "" {
		defer h.Unlock()
		if !h.consumeActivation(x.Client, x.Trigger) {
			bad(w, 409, "全屏请求已失效，请重试")
			return
		}
		if err := platform.ActivateFullscreen(); err != nil {
			out(w, map[string]string{"error": err.Error()})
			return
		}
		out(w, struct{}{})
		return
	}
	a := h.Agents[x.Client]
	if a == nil {
		a = &agent{Queue: make(chan pending, 12), Waiting: map[string]pending{}}
		h.Agents[x.Client] = a
	}
	for i := range x.Tabs {
		x.Tabs[i].ID = x.Client + "/" + x.Tabs[i].ID
	}
	a.Version = x.Version
	a.Seen = time.Now()
	a.Tabs = x.Tabs
	for k, p := range a.Waiting {
		if k == x.Key {
			p.Reply <- h.result(x.Client, p, x.Error, x.Data)
			delete(a.Waiting, k)
		} else if time.Now().After(p.Until) {
			delete(a.Waiting, k)
		}
	}
	for _, st := range a.Tabs {
		h.pump(a, st)
	}
	h.Unlock()
	timer := time.NewTimer(850 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case p := <-a.Queue:
			h.Lock()
			reason := ""
			if time.Now().After(p.Until) {
				reason = "浏览器正忙，本次操作未执行，请重试"
			} else if !h.permitted(p) {
				reason = "功能已关闭或设备已移除"
			}
			if reason != "" {
				if m := p.Cmd.Move; m != nil {
					if s := h.Shelves[x.Client+"/"+p.Cmd.ID]; s != nil && s.InFlight == m {
						s.InFlight = nil
						s.Notice = reason
					}
				}
				h.Unlock()
				p.Reply <- answer{Error: reason}
				continue
			}
			a.Waiting[p.Key] = p
			h.Unlock()
			out(w, map[string]any{"key": p.Key, "cmd": p.Cmd})
			return
		case <-timer.C:
			out(w, struct{}{})
			return
		case <-r.Context().Done():
			return
		}
	}
}
func (h *hub) send(w http.ResponseWriter, r *http.Request, t string) {
	var c command
	if !decode(w, r, &c) {
		return
	}
	h.Lock()
	if _, ok := h.Devices[t]; !ok {
		h.Unlock()
		bad(w, 401, "请重新配对")
		return
	}
	if !h.Options.allowed(c.Action) || (c.Action == "fullscreen" && c.Source != "" && !h.Options.Restore) || (c.ID == "system" && !h.Options.System) {
		h.Unlock()
		bad(w, 403, "该功能已在电脑端关闭")
		return
	}
	if c.ID == "system" {
		h.Unlock()
		key := map[string]byte{"toggle": 0xb3, "prev": 0xb1, "next": 0xb0, "up": 0xaf, "down": 0xae, "mute": 0xad, "stop": 0xb2}[c.Action]
		if key == 0 {
			bad(w, 400, "不支持此按键")
			return
		}
		if err := platform.Press(key); err != nil {
			bad(w, 503, err.Error())
			return
		}
		out(w, true)
		return
	}
	// Internal fields used by the bridge are always server generated.
	c.Actor = ""
	if len(c.Keys) > maxQueue || len(c.Ticket) > 64 || len(c.Mode) > 12 || len(c.Origin) > 48 {
		h.Unlock()
		bad(w, 400, "请求超出范围")
		return
	}
	valid := map[string]bool{"play": c.Source != "", "playlist": true, "pick": len(c.Item) > 0 && len(c.Item) <= 64 && len(c.Source) > 0 && len(c.Source) <= 64, "toggle": true, "next": true, "prev": true, "mute": true, "danmu": true, "fullscreen": c.Value == 0 || c.Value == 1, "seek": c.Value >= 0 && c.Value < 1e7, "skip": c.Value >= -120 && c.Value <= 120, "volume": c.Value >= 0 && c.Value <= 1, "rate": c.Value >= 0.25 && c.Value <= 4}
	extra := map[string]bool{
		"seriesStart": mediaKey.MatchString(c.Item) && mediaKey.MatchString(c.Start),
		"findSeries":  mediaKey.MatchString(c.Item), "groupAdd": mediaKey.MatchString(c.Item), "removeMany": len(c.Keys) > 0,
		"previewBatch": mediaKey.MatchString(c.Item), "batchStep": len(c.Ticket) == 48, "cancelBatch": len(c.Ticket) == 48, "moveDown": true,
		"watchQueue": c.Item == "", "watchView": true, "useTemp": true, "addLater": mediaKey.MatchString(c.Item), "playWatch": mediaKey.MatchString(c.Item),
		"search":     pageNumber(c.Value) && c.Value <= 50 && validQuery(c.Item),
		"recommend":  pageNumber(c.Value) && c.Item == "",
		"history":    pageNumber(c.Value) && ((c.Value == 1 && c.Item == "") || (c.Value > 1 && cursorKey.MatchString(c.Item))),
		"popular":    pageNumber(c.Value) && c.Item == "",
		"updates":    pageNumber(c.Value) && ((c.Value == 1 && c.Item == "") || (c.Value > 1 && cursorKey.MatchString(c.Item))),
		"ranking":    pageNumber(c.Value) && c.Value <= 5 && rankIDs[c.Item],
		"resumeItem": true, "restartItem": true,
		"folders": true, "favorites": folderKey.MatchString(c.Item) && pageNumber(c.Value), "later": pageNumber(c.Value), "openItem": true, "queue": true, "enqueue": true, "insert": true, "clear": true, "moveUp": true, "playQueued": true, "removeItem": true}
	if !valid[c.Action] && !extra[c.Action] {
		h.Unlock()
		bad(w, 400, "不支持的操作")
		return
	}
	id, tab, _ := strings.Cut(c.ID, "/")
	a := h.Agents[id]
	found := false
	var current state
	if a != nil && time.Since(a.Seen) < 10*time.Second {
		for _, s := range a.Tabs {
			if s.ID == c.ID {
				if c.Action == "pick" || c.Action == "playlist" {
					if s.Site != "哔哩哔哩" || !s.ListCap {
						h.Unlock()
						bad(w, 409, "请重新导出并加载 3.1.1 扩展，再刷新 B 站视频页")
						return
					}
				}
				if c.Source != "" && c.Source != s.Media {
					h.Unlock()
					bad(w, 409, "电脑上的视频已切换，请重新打开列表")
					return
				}
				if c.Action == "fullscreen" && !s.CanFull {
					h.Unlock()
					bad(w, 409, "请重新导出并加载 3.1.1 扩展，然后刷新视频页")
					return
				}
				current = s
				found = true
			}
		}
	}
	if !found {
		h.Unlock()
		bad(w, 409, "该标签页已断开，请重新选择")
		return
	}
	if current.Standby && (!h.Options.Standby || !h.Options.Advanced) {
		h.Unlock()
		bad(w, 403, "电脑端未允许无视频点播")
		return
	}
	queued := false
	if c.Action == "prev" || c.Action == "next" {
		if s := h.Shelves[c.ID]; s != nil {
			var why string
			queued, why = s.step(current, t, &c, h.Options)
			if why != "" {
				h.Unlock()
				bad(w, 409, why)
				return
			}
		}
	}
	if current.Standby && !extra[c.Action] && !queued {
		h.Unlock()
		bad(w, 403, "电脑端未允许无视频点播或播放器尚未就绪")
		return
	}
	feature, origin := "", ""
	if queued {
		feature, origin = "queue", c.Move.To.Origin
	} else if extra[c.Action] {
		if current.Site != "哔哩哔哩" || !current.LibraryCap || (current.Media != "" && !mediaKey.MatchString(current.Media)) {
			h.Unlock()
			bad(w, 409, "请在管理页导出 3.1.1 扩展，并在浏览器重新加载")
			return
		}
		if (c.Action == "updates" || c.Action == "later" && h.Options.allowed("watchQueue") || c.Action == "watchQueue" || c.Action == "addLater" || groupAction(c.Action)) && (a.Version != "3.1.1" || !current.FeedCap) {
			h.Unlock()
			bad(w, 409, "请在电脑上重新加载 3.1.1 扩展，并刷新 B 站页面")
			return
		}
		if (c.Action == "search" || c.Action == "recommend") && !current.ExploreCap {
			h.Unlock()
			bad(w, 409, "请重新导出并加载 YaoLink 扩展，再刷新 B 站视频页")
			return
		}
		if (c.Action == "popular" || c.Action == "ranking" || c.Action == "history") && !current.FeedCap {
			h.Unlock()
			bad(w, 409, "请重新导出并加载 3.1.1 扩展，再刷新 B 站视频页")
			return
		}
		var done bool
		done, feature, origin = h.localCommand(w, &c, t, h.shelf(c.ID), current)
		if done {
			h.Unlock()
			return
		}
	}
	c.ID = tab
	// The extension serves a single tab request at a time. A list read may
	// already be in progress (5.3s network budget plus tab snapshots).
	// Only list reads may wait longer in the queue. Writes can need a read-back.
	dispatch, reply := 3*time.Second, 8500*time.Millisecond
	switch c.Action {
	case "addLater", "dropLater":
		reply = 13400 * time.Millisecond
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(14500 * time.Millisecond))
	case "findSeries", "reviewWatch", "watchQueue", "ranking", "updates", "popular", "recommend", "search", "folders", "favorites", "later", "history":
		dispatch, reply = 6800*time.Millisecond, 13400*time.Millisecond
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(14500 * time.Millisecond))
	}
	p := pending{Standby: current.Standby, Feature: feature, Origin: origin, Cmd: c, Key: token(), Reply: make(chan answer, 1), Until: time.Now().Add(dispatch), Owner: t}
	select {
	case a.Queue <- p:
		h.Unlock()
	default:
		if c.Move != nil {
			h.shelf(id + "/" + tab).InFlight = nil
		}
		h.Unlock()
		bad(w, 429, "操作过快")
		return
	}
	select {
	case msg := <-p.Reply:
		if msg.Error != "" {
			bad(w, 409, msg.Error)
			return
		}
		if len(msg.Data) > 0 {
			out(w, msg.Data)
		} else {
			out(w, true)
		}
	case <-time.After(reply):
		if c.Action == "addLater" || c.Action == "dropLater" {
			bad(w, 504, "操作结果未知，请刷新稍后再看核对")
			return
		}
		bad(w, 504, "浏览器未响应，请刷新视频页")
	case <-r.Context().Done():
	}
}
