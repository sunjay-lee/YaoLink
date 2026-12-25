package desktop

import (
	"errors"
	"math"
	"net/http"
	"os"
	"time"

	"yaolink.local/desktop/internal/platform"
)

// At most one operation per computer. Commands and countdowns never survive restart.
type shutdownJob struct {
	ID, Owner, Device, Phase, Note string
	Delay                          int
	Deadline, LastBeat, Finished   time.Time
	Popup                          bool
}

func (h *hub) powerBusy() bool {
	j := h.Power
	return j.Phase == "waiting" || j.Phase == "sending" || (j.Phase == "accepted" && time.Since(j.Finished) < 20*time.Second)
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
	if (owner != "" && j.Owner != owner) || (!j.Finished.IsZero() && time.Since(j.Finished) > 30*time.Second) {
		j = shutdownJob{}
	}
	left := 0
	if j.Phase == "waiting" {
		left = max(0, int(math.Ceil(time.Until(j.Deadline).Seconds())))
	}
	return map[string]any{"id": j.ID, "host": host, "device": j.Device, "phase": j.Phase, "delay": j.Delay, "left": left, "note": j.Note}
}
func (h *hub) powerGrant(id string, enabled bool) error {
	for sig, d := range h.Home.Known {
		if d.ID != id {
			continue
		}
		was := d
		d.Power = enabled
		h.Home.Known[sig] = d
		if e := h.saveHome(); e != nil {
			h.Home.Known[sig] = was
			return e
		}
		if k, live := h.byID(id); k != "" {
			live.Power = enabled
			h.Devices[k] = live
		}
		if !enabled && h.Power.Owner == id {
			h.cancelPowerLocked("电脑已撤销关机授权")
		}
		return nil
	}
	return errors.New("仅已信任的 App 设备可授权")
}

// powerRequest is reached only through the mutually authenticated listener.
func (h *hub) powerRequest(w http.ResponseWriter, r *http.Request, sig string) {
	if r.Method != "POST" {
		bad(w, 405, "仅允许 POST")
		return
	}
	var x struct {
		ID    string
		Delay *int
	}
	if !decode(w, r, &x) {
		return
	}
	h.Lock()
	defer h.Unlock()
	d, ok := h.Home.Known[sig]
	if !ok || !d.App || !d.Power || h.Stopping || h.Current.IP == "" {
		bad(w, 403, "请在电脑的已配对设备中单独允许关机")
		return
	}
	j := &h.Power
	now := time.Now()
	switch r.URL.Path {
	case "/power/prepare":
		if x.Delay == nil || (*x.Delay != 0 && *x.Delay != 30) {
			bad(w, 400, "仅支持立即或 30 秒后关机")
			return
		}
		if h.powerBusy() || (j.Phase == "prepared" && j.Owner != d.ID && now.Before(j.Deadline)) {
			bad(w, 409, "已有其他关机请求")
			return
		}
		if h.transferring() {
			bad(w, 409, "文件正在传输，请完成或暂停 15 秒后重试")
			return
		}
		*j = shutdownJob{ID: token(), Owner: d.ID, Device: d.Name, Phase: "prepared", Delay: *x.Delay, Deadline: now.Add(60 * time.Second)}
	case "/power/confirm", "/power/cancel", "/power/beat":
		if j.Owner != d.ID || x.ID == "" || x.ID != j.ID {
			bad(w, 409, "请求已失效")
			return
		}
		switch r.URL.Path {
		case "/power/cancel":
			if j.Phase != "waiting" && j.Phase != "prepared" && j.Phase != "cancelled" {
				bad(w, 409, "已提交，无法取消")
				return
			}
			h.cancelPowerLocked("手机已取消关机")
		case "/power/beat":
			if j.Phase == "waiting" && now.Sub(j.LastBeat) < 7*time.Second {
				j.LastBeat = now
			}
		case "/power/confirm":
			if j.Phase != "prepared" || !now.Before(j.Deadline) || x.Delay == nil || *x.Delay != j.Delay {
				bad(w, 409, "确认已失效，未重复执行")
				return
			}
			if h.transferring() {
				h.cancelPowerLocked("传输中")
				bad(w, 409, "文件正在传输，已取消关机")
				return
			}
			j.Deadline = now.Add(time.Duration(j.Delay) * time.Second)
			j.LastBeat = now
			if j.Delay == 0 {
				h.commitShutdownLocked()
			} else {
				j.Phase = "waiting"
				go h.Countdown(h, j.ID)
				go h.checkCountdown(j.ID)
			}
		}
	default:
		bad(w, 404, "不支持的操作")
		return
	}
	out(w, h.powerInfo(d.ID))
}
func (h *hub) commitShutdownLocked() {
	id := h.Power.ID
	h.Power.Phase = "sending"
	go func() {
		e := h.ShutdownPC()
		h.Lock()
		defer h.Unlock()
		if h.Power.ID != id {
			return
		}
		h.Power.Finished = time.Now()
		if e != nil {
			h.Power.Phase = "error"
			h.Power.Note = "Windows 未接受关机，请检查当前用户权限"
		} else {
			h.Power.Phase = "accepted"
			h.Power.Note = "Windows 已接受请求，未保存的文档可能阻止关机"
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
	k, d := h.byID(j.Owner)
	switch {
	case h.Stopping || k == "" || !d.Power || !d.App:
		h.cancelPowerLocked("授权已变更，关机取消")
	case h.transferring():
		h.cancelPowerLocked("检测到传输，关机取消")
	case !j.Popup && j.Deadline.Sub(now) < 27*time.Second:
		h.cancelPowerLocked("电脑未显示撤销窗口，关机取消")
	case now.Sub(j.LastBeat) >= 7*time.Second:
		h.cancelPowerLocked("手机失去连接，关机取消")
	case !now.Before(j.Deadline):
		if now.Sub(j.LastBeat) > 3*time.Second || now.Sub(j.Deadline) > 3*time.Second {
			h.cancelPowerLocked("未确认手机在线，关机取消")
		} else {
			h.commitShutdownLocked()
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
