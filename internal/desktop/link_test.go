package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func localCall(h *hub, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", home+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Set("Origin", "http://"+control)
	r.Header.Set("X-Yao", "1")
	r.Header.Set("X-Name", "%E8%B5%84%E6%96%99.txt")
	w := httptest.NewRecorder()
	h.handler(nil).ServeHTTP(w, r)
	return w
}
func TestLinkIsolation(t *testing.T) {
	h, lan := fixture()
	defer h.clearTransfers("")
	a := paired(t, h, lan)
	b := paired(t, h, lan)
	id := h.Devices[a].ID
	path := "link/send?kind=file&peer=" + id
	grant := "link/grant?peer=" + id
	if localCall(h, path, "data").Code != 403 {
		t.Fatal("disabled by default")
	}
	f := h.Options
	f.Files = true
	f.Clipboard = true
	h.apply(f)
	if request(lan, grant, `{"Files":true}`, a, nil).Code != 403 {
		t.Fatal("remote grant")
	}
	if request(lan, path, "data", a, nil).Code != 403 {
		t.Fatal("pair is not a grant")
	}
	if localCall(h, grant, `{"Files":true}`).Code != 200 {
		t.Fatal("local grant")
	}
	if request(lan, "link/send?kind=text", "note", a, nil).Code != 403 {
		t.Fatal("independent grant")
	}
	if localCall(h, path, "hello").Code != 200 {
		t.Fatal("PC transfer")
	}
	p := h.Exchange.items[0]
	if p.Name != "资料.txt" {
		t.Fatal(p.Name)
	}
	if r := request(lan, "link/list?peer="+id, "{}", b, nil); strings.Contains(r.Body.String(), "资料") {
		t.Fatal("foreign list")
	}
	read := "link/get?id=" + p.ID + "&peer=" + id
	if request(lan, read, "{}", b, nil).Code == 200 {
		t.Fatal("foreign file")
	}
	if w := request(lan, read, "{}", a, nil); w.Body.String() != "hello" {
		t.Fatal(w.Body.String())
	}
	if localCall(h, "link/qr?id="+p.ID+"&peer="+id, "{}").Code != 200 {
		t.Fatal("qr")
	}
	ticket := p.ticket
	take := func() *httptest.ResponseRecorder {
		return request(lan, "link/take", "{}", "", func(r *http.Request) { r.Header.Set("X-Ticket", ticket) })
	}
	if len(ticket) != 48 || take().Body.String() != "hello" || take().Code != 410 {
		t.Fatal("ticket reuse")
	}
	if request(lan, path, "abc", a, func(r *http.Request) { r.Header.Set("X-Name", "..%2F..%2Ffile.txt") }).Code != 200 {
		t.Fatal("phone transfer")
	}
	if strings.ContainsAny(h.Exchange.items[1].Name, "/\\") {
		t.Fatal("unsafe name")
	}
	if request(lan, path, "abc", a, func(r *http.Request) { r.ContentLength = fileLimit + 1 }).Code != 413 {
		t.Fatal("size cap")
	}
	localCall(h, grant, `{"Clipboard":true}`)
	if _, e := os.Stat(p.path); !os.IsNotExist(e) || len(h.Exchange.items) != 0 {
		t.Fatal("files still present")
	}
	if request(lan, "link/send?kind=image", "not-an-image", a, nil).Code == 200 {
		t.Fatal("image validation")
	}
	if request(lan, "link/send?kind=text", "http://example.com", a, nil).Code != 200 {
		t.Fatal("text")
	}
	h.Exchange.items[0].Until = time.Now().Unix() - 1
	h.pruneTransfers()
	if len(h.Exchange.items) != 0 {
		t.Fatal("expiry")
	}
	request(lan, "link/send?kind=text", "hello", a, nil)
	h.revoke(a)
	if len(h.Exchange.items) != 0 {
		t.Fatal("revoke")
	}
}
func TestExplorePermissions(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	for _, action := range []string{"search", "recommend"} {
		if request(lan, "cmd", `{"Action":"`+action+`","Value":1}`, k, nil).Code != 403 {
			t.Fatal(action)
		}
	}
	h.Options.Search = true
	if h.Options.allowed("recommend") || !h.Options.allowed("search") {
		t.Fatal("independent")
	}
	if request(lan, "cmd", `{"Action":"search","Value":1,"Item":" "}`, k, nil).Code != 400 || validQuery(strings.Repeat("测", 81)) {
		t.Fatal("keyword")
	}
	p := pending{Owner: k, Cmd: command{ID: "4", Action: "search"}}
	h.result("client", p, "", []byte(testRows))
	shelf := h.shelf("client/4")
	if len(shelf.Known) != 2 {
		t.Fatal("no search cards")
	}
	f := h.Options
	f.Search = false
	f.Recommend = true
	h.apply(f)
	if len(shelf.Known) != 0 || h.permitted(p) || !h.Options.allowed("recommend") {
		t.Fatal("search revoked")
	}
}
