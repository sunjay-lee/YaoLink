package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestReceiveResumeAndCollision(t *testing.T) {
	dir := t.TempDir()
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Files = true
	h.Exchange.dir = dir
	part := func(action string, offset int, body string) *httptest.ResponseRecorder {
		return request(lan, "link/"+action, body, k, func(r *http.Request) {
			r.Header.Set("X-Resume", strings.Repeat("b", 48))
			r.Header.Set("X-Size", strconv.Itoa(blockSize+1))
			r.Header.Set("X-Name", "data.bin")
			r.Header.Set("X-Offset", strconv.Itoa(offset))
		})
	}
	if part("offset", 0, "{}").Code != 403 {
		t.Fatal("user needs grant")
	}
	grant := func() { d := h.Devices[k]; d.Files = true; h.Devices[k] = d }
	grant()
	if request(lan, "storage/save", "{}", k, nil).Code == 200 {
		t.Fatal("remote save path")
	}
	path := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := part("chunk", 0, strings.Repeat("z", blockSize)); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	h, lan = fixture()
	h.Options.Files = true
	h.Exchange.dir = dir
	k = paired(t, h, lan)
	grant()
	if r := part("offset", 0, "{}"); !strings.Contains(r.Body.String(), "8388608") {
		t.Fatal(r.Body.String())
	}
	if part("chunk", 0, "a").Code != 409 {
		t.Fatal("bad offset")
	}
	if r := part("chunk", blockSize, "a"); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	h.clearTransfers("")
	if b, _ := os.ReadFile(path); string(b) != "original" {
		t.Fatal("overwrote existing file")
	}
	if b, e := os.ReadFile(filepath.Join(dir, "data (2).bin")); e != nil || len(b) != blockSize+1 || b[blockSize] != 'a' || b[0] != 'z' {
		t.Fatal(e)
	}
}
func TestDirectRange(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Files = true
	d := h.Devices[k]
	d.Files = true
	h.Devices[k] = d
	path := filepath.Join(t.TempDir(), "test.dat")
	if err := os.WriteFile(path, []byte("123456"), 0600); err != nil {
		t.Fatal(err)
	}
	p, e := directItem(path, d.ID)
	if e != nil {
		t.Fatal(e)
	}
	h.Exchange.items = append(h.Exchange.items, p)
	link := request(lan, "link/url?id="+p.ID, "{}", k, nil)
	var url string
	if e = json.Unmarshal(link.Body.Bytes(), &url); e != nil {
		t.Fatal(e)
	}
	get := func(ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://192.168.1.25:"+port+url, nil)
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("Range", "bytes=2-")
		w := httptest.NewRecorder()
		lan.ServeHTTP(w, r)
		return w
	}
	if get("192.168.1.62").Code != 410 {
		t.Fatal("ip binding")
	}
	if w := get("192.168.1.61"); w.Code != 206 || w.Body.String() != "3456" {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if get("192.168.1.61").Code != 409 {
		t.Fatal("changed source")
	}
	h.clearTransfers("")
	if get("192.168.1.61").Code != 410 {
		t.Fatal("expired")
	}
	if _, e := os.Stat(path); e != nil {
		t.Fatal(e)
	}
}
