package desktop

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

// At most one operation per computer. Commands and countdowns never survive restart.
type shutdownJob struct {
	ID, Owner, Device, Phase, Note string
	Action, Signer                 string
	Delay                          int
	Deadline, LastBeat, Finished   time.Time
	Popup, Scheduled               bool
}

func (h *hub) powerBusy() bool {
	j := h.Power
	return j.Phase == "waiting" || j.Phase == "sending" || (j.Action == "shutdown" && j.Phase == "accepted" && time.Since(j.Finished) < 20*time.Second)
}
func (h *hub) transferring() bool {
	return h.Exchange.active != 0 || h.Streams != 0 || h.recentlyReceiving()
}
func (h *hub) cancelPowerLocked(note string) {
	if h.Power.Phase == "waiting" || h.Power.Phase == "prepared" {
		h.Power.Phase = "cancelled"
		h.Power.Note = note
		h.Power.Finished = time.Now()
	}
}
func (h *hub) powerInfo(owner string) map[string]any {
	j := h.Power
	host, _ := os.Hostname()
	if host == "" {
		host = "Windows PC"
	}
	if (owner != "" && j.Owner != owner) || (j.Phase == "prepared" && !time.Now().Before(j.Deadline)) || (!j.Finished.IsZero() && time.Since(j.Finished) > 30*time.Second) {
		j = shutdownJob{}
	}
	left := 0
	if j.Phase == "waiting" {
		left = max(0, int(math.Ceil(time.Until(j.Deadline).Seconds())))
	}
	return map[string]any{"action": j.Action, "id": j.ID, "host": host, "device": j.Device, "phase": j.Phase, "delay": j.Delay, "scheduled": j.Scheduled, "left": left, "note": j.Note}
}
func (h *hub) appPowerInfo(d device) map[string]any {
	info := h.powerInfo(d.ID)
	info["canSession"], info["canShutdown"] = d.Session, d.Power
	info["canSchedule"] = true
	return info
}

// Session access is a separate, opt-in grant. Unmarshalling pre-existing
// profiles leaves Session false even for a device with Power enabled.
func (h *hub) powerGrant(id string, enabled, session bool) error {
	for sig, d := range h.Home.Known {
		if id == "" || d.ID != id || !d.App {
			continue
		}
		was := d
		if session {
			d.Session = enabled
		} else {
			d.Power = enabled
		}
		h.Home.Known[sig] = d
		if e := h.saveHome(); e != nil {
			h.Home.Known[sig] = was
			return e
		}
		if k, live := h.byID(id); k != "" && live.App {
			live.Power, live.Session = d.Power, d.Session
			h.Devices[k] = live
		}
		if !enabled && h.Power.Owner == id && !d.allowsPower(h.Power.Action) {
			h.cancelPowerLocked("电脑已撤销此操作的授权")
		}
		return nil
	}
	return errors.New("仅已信任的 App 设备可授权")
}

func (d device) allowsPower(action string) bool {
	return d.App && d.ID != "" && ((action == "shutdown" && d.Power) ||
		((action == "lock" || action == "sleep") && d.Session))
}

type powerCommand struct {
	ID, Action string
	Delay      *int
	Schedule   bool
}

// An absent Action is the old heartbeat-based shutdown request. Reject
// unknown, duplicate, null and mistyped fields rather than interpreting a
// malformed instruction as an unattended shutdown.
func (c *powerCommand) decode(w http.ResponseWriter, r *http.Request) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		tok, err := dec.Token()
		name, ok := tok.(string)
		name = strings.ToLower(name)
		if err != nil || !ok || seen[name] {
			return false
		}
		seen[name] = true
		switch name {
		case "id", "action":
			var v *string
			if dec.Decode(&v) != nil || v == nil {
				return false
			}
			if name == "id" {
				c.ID = *v
			} else {
				c.Action = *v
			}
		case "delay":
			if dec.Decode(&c.Delay) != nil || c.Delay == nil {
				return false
			}
		case "schedule":
			var v *bool
			if dec.Decode(&v) != nil || v == nil {
				return false
			}
			c.Schedule = *v
		default:
			return false
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || dec.Decode(&struct{}{}) != io.EOF {
		return false
	}
	if seen["schedule"] {
		return c.Action == "shutdown" && c.Delay != nil && *c.Delay == 30 &&
			(r.URL.Path == "/power/prepare" || r.URL.Path == "/power/confirm")
	}
	if !seen["action"] {
		c.Action = "shutdown"
	}
	return true
}

// powerRequest is reached only through the mutually authenticated listener.
func (h *hub) powerRequest(w http.ResponseWriter, r *http.Request, sig string) {
	if r.Method != "POST" {
		bad(w, 405, "仅允许 POST")
		return
	}
	var x powerCommand
	if !x.decode(w, r) {
		bad(w, 400, "电源请求格式有误")
		return
	}
	action := x.Action
	if action != "shutdown" && action != "lock" && action != "sleep" {
		bad(w, 400, "不支持此电源操作")
		return
	}

	h.Lock()
	defer h.Unlock()
	d, ok := h.Home.Known[sig]
	if !ok || !d.allowsPower(action) || h.Stopping || h.Current.IP == "" ||
		(r.TLS != nil && r.Host != h.Current.IP+":"+securePort) {
		bad(w, 403, "请在电脑端「电脑控制」中允许此操作")
		return
	}
	j := &h.Power
	now := time.Now()
	switch r.URL.Path {
	case "/power/prepare":
		if x.ID != "" || x.Delay == nil || (*x.Delay != 0 && !(action == "shutdown" && *x.Delay == 30)) {
			bad(w, 400, "锁定和睡眠仅支持立即执行，关机可选立即或 30 秒后")
			return
		}
		if h.powerBusy() || (j.Phase == "prepared" && j.Signer != sig && now.Before(j.Deadline)) {
			bad(w, 409, "已有其他电源请求")
			return
		}
		if h.transferring() {
			bad(w, 409, "文件正在传输，请完成或暂停 15 秒后重试")
			return
		}
		*j = shutdownJob{ID: token(), Owner: d.ID, Signer: sig, Device: d.Name, Action: action,
			Phase: "prepared", Delay: *x.Delay, Scheduled: x.Schedule, Deadline: now.Add(60 * time.Second)}
	case "/power/confirm", "/power/cancel", "/power/beat":
		if j.Owner != d.ID || j.Signer != sig || x.ID == "" || x.ID != j.ID || j.Action != action {
			bad(w, 409, "请求已失效")
			return
		}
		switch r.URL.Path {
		case "/power/cancel":
			if j.Phase != "waiting" && j.Phase != "prepared" && j.Phase != "cancelled" {
				bad(w, 409, "已提交，无法取消")
				return
			}
			h.cancelPowerLocked("手机已取消电源请求")
		case "/power/beat":
			if !j.Scheduled && j.Phase == "waiting" && now.Sub(j.LastBeat) < 7*time.Second {
				j.LastBeat = now
			}
		case "/power/confirm":
			if j.Phase != "prepared" || !now.Before(j.Deadline) || x.Delay == nil || *x.Delay != j.Delay || x.Schedule != j.Scheduled {
				bad(w, 409, "确认已失效，未重复执行")
				return
			}
			if r.Context().Err() != nil {
				h.cancelPowerLocked("手机连接中断，未提交")
				bad(w, 409, "连接已断开")
				return
			}
			if h.transferring() {
				h.cancelPowerLocked("传输中")
				bad(w, 409, "文件正在传输，已取消电源请求")
				return
			}
			j.Deadline = now.Add(time.Duration(j.Delay) * time.Second)
			j.Phase = "sending"
			if j.Delay > 0 {
				j.Phase = "waiting"
				if !j.Scheduled {
					j.LastBeat = now
				}
			}
			// A failed reply consumes this ticket. Once acknowledged, a
			// scheduled job belongs to the PC and needs no further contact.
			if err := sendPowerAck(w, h.appPowerInfo(d)); err != nil {
				j.Phase, j.Note, j.Finished = "error", "手机连接中断，未提交", time.Now()
				return
			}
			if j.Delay == 0 {
				h.commitPowerLocked()
			} else {
				go h.Countdown(h, j.ID)
				go h.checkCountdown(j.ID)
			}
			return
		}
	default:
		bad(w, 404, "不支持的操作")
		return
	}
	out(w, h.appPowerInfo(d))
}

func sendPowerAck(w http.ResponseWriter, info map[string]any) error {
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	if n, err := w.Write(b); err != nil {
		return err
	} else if n != len(b) {
		return io.ErrShortWrite
	}
	return http.NewResponseController(w).Flush()
}

func (h *hub) commitPowerLocked() {
	id := h.Power.ID
	var run func() error
	var success, failure string
	switch h.Power.Action {
	case "lock":
		run = h.LockPC
		success, failure = "Windows 已接收锁定请求", "Windows 未接受锁定，请检查当前桌面状态"
	case "sleep":
		run = h.SleepPC
		success, failure = "Windows 已接收睡眠请求", "睡眠请求未完成，请检查设备支持和系统权限"
	case "shutdown":
		run = h.ShutdownPC
		success, failure = "Windows 已接受请求，未保存的文档可能阻止关机", "Windows 未接受关机，请检查当前用户权限"
	}
	if run == nil {
		h.Power.Phase, h.Power.Note, h.Power.Finished = "error", "系统不支持此操作", time.Now()
		return
	}
	h.Power.Phase = "sending"
	go func() {
		e := run()
		h.Lock()
		defer h.Unlock()
		if h.Power.ID != id {
			return
		}
		h.Power.Finished = time.Now()
		if e != nil {
			h.Power.Phase, h.Power.Note = "error", failure
		} else {
			h.Power.Phase, h.Power.Note = "accepted", success
		}
	}()
}

func (h *hub) powerTick(id string, now time.Time) bool {
	h.Lock()
	defer h.Unlock()
	j := &h.Power
	if j.ID != id || j.Phase != "waiting" {
		return false
	}
	// Only the legacy protocol relies on a live session. Both modes must
	// retain the original pairing and its shutdown grant until dispatch.
	trusted := h.Home.Known[j.Signer]
	k, live := h.byID(j.Owner)
	switch {
	case h.Stopping || j.Action != "shutdown" || j.Delay != 30 ||
		!trusted.allowsPower(j.Action) || trusted.ID != j.Owner ||
		(k == "" && !j.Scheduled) || (k != "" && !live.allowsPower(j.Action)):
		h.cancelPowerLocked("授权已变更，关机取消")
	case h.transferring():
		h.cancelPowerLocked("检测到传输，关机取消")
	case !j.Popup && j.Deadline.Sub(now) < 27*time.Second:
		h.cancelPowerLocked("电脑未显示撤销窗口，关机取消")
	case !j.Scheduled && now.Sub(j.LastBeat) >= 7*time.Second:
		h.cancelPowerLocked("手机失去连接，关机取消")
	case !now.Before(j.Deadline):
		if now.Sub(j.Deadline) > 3*time.Second {
			h.cancelPowerLocked("已错过预定时间，关机取消")
		} else if !j.Scheduled && now.Sub(j.LastBeat) > 3*time.Second {
			h.cancelPowerLocked("未确认手机在线，关机取消")
		} else {
			h.commitPowerLocked()
		}
	default:
		return true
	}
	return false
}
func (h *hub) checkCountdown(id string) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		if !h.powerTick(id, now) {
			return
		}
	}
}

func countdownWindow(h *hub, id string) {
	platform.ShowCountdown(func(cancel bool) (int, bool) {
		return h.countdownUpdate(id, cancel)
	})
}

// A stale window must never update or cancel a different shutdown request.
func (h *hub) countdownUpdate(id string, cancel bool) (int, bool) {
	h.Lock()
	defer h.Unlock()
	if h.Power.ID != id || h.Power.Phase != "waiting" {
		return 0, false
	}
	if cancel {
		h.cancelPowerLocked("电脑已取消关机")
		return 0, false
	}
	h.Power.Popup = true
	return int(time.Until(h.Power.Deadline).Seconds()) + 1, true
}
