package desktop

import (
	"net/http"
	"testing"
	"time"
)

// Same pair of local QR codes on repeated management-page status requests.
// Include Go's status-data assembly. Exclude network enumeration and HTTP I/O.
func BenchmarkPairScreen(b *testing.B) {
	h, _ := fixture()
	h.Browser = &http.Server{}
	h.Pair = pairing{Code: token(), Pin: digest([]byte("test pin")), End: time.Now().Add(time.Hour)}
	h.rotate()
	render := func() {
		info := map[string]any{}
		h.trustStatus(info)
		info["qr"] = h.webCodeImage()
		if info["appQR"] == nil || info["qr"] == "" {
			b.Fatal("missing image")
		}
	}
	render()
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		render()
	}
}

func TestImageLifetime(t *testing.T) {
	h, _ := fixture()
	h.Pair = pairing{Code: token(), Pin: digest([]byte("pin")), End: time.Now().Add(time.Minute)}
	a := map[string]any{}
	h.trustStatus(a)
	if a["appQR"] == nil || h.webCodeImage() == "" {
		t.Fatal("no pairing image")
	}
	h.rotate()
	if h.webQR != "" || h.Pair.Image == "" {
		t.Fatal("Web rotation did not isolate the two images")
	}
	h.Pair = pairing{Code: token(), Pin: h.Pair.Pin, End: h.Pair.End}
	b := map[string]any{}
	h.trustStatus(b)
	if b["appQR"] == a["appQR"] {
		t.Fatal("old image reused")
	}
	h.Pair.End = time.Now().Add(-time.Second)
	c := map[string]any{}
	h.trustStatus(c)
	if c["appQR"] != nil || h.Pair.Image != "" {
		t.Fatal("expired invite visible")
	}
}
