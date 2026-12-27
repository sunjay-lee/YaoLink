package desktop

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

// Reached only via the App mTLS router. A display-idle reset is not a
// power ticket or a login. It cannot alter the shutdown countdown.
func (h *hub) displayRequest(w http.ResponseWriter, r *http.Request, sig string) {
	if r.Method != http.MethodPost {
		bad(w, 405, "仅允许 POST")
		return
	}
	var target struct{ Host, IP string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if r.URL.RawQuery != "" || dec.Decode(&target) != nil || dec.Decode(&struct{}{}) != io.EOF {
		bad(w, 400, "显示请求格式有误")
		return
	}
	h.Lock()
	defer h.Unlock()
	d, ok := h.Home.Known[sig]
	if !ok || !d.App || !d.Session || d.ID == "" || h.Stopping || h.Current.IP == "" ||
		r.Host != h.Current.IP+":"+securePort || target.IP != h.Current.IP ||
		target.Host == "" || !strings.EqualFold(target.Host, platform.DisplayHost()) {
		bad(w, 403, "电脑或授权不匹配")
		return
	}
	now := time.Now()
	if h.powerBusy() || now.Sub(h.DisplayAt) < 10*time.Second {
		bad(w, 429, "请稍后再试")
		return
	}
	if r.Context().Err() != nil || h.DisplayPC == nil {
		bad(w, 409, "未提交显示请求")
		return
	}
	h.DisplayAt = now
	// Never expose the console lock state as a side channel. A successful
	// reply acknowledges receipt only. The OS may reject the request.
	h.DisplayPC()
	w.WriteHeader(http.StatusNoContent)
}
