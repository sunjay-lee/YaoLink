// This fixture mirrors the desktop's centered, integer-scaled QR bitmap.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"strings"

	"github.com/skip2/go-qrcode"
)

func main() {
	r := rand.New(rand.NewSource(3))
	fake := func() []byte { b := make([]byte, 32); r.Read(b); return b }
	enc := base64.RawURLEncoding.EncodeToString
	for i := 0; i < 24; i++ {
		q := strings.Join([]string{"yaolink-unlock3", "192.168.1.51", enc(fake()), enc(fake()),
			enc([]byte("TEST-DESKTOP")), enc([]byte(fmt.Sprintf("测试用户%02d", i))), "020102030405", "192.168.1.255", "24"}, "|")
		qr, err := qrcode.New(q, qrcode.Medium)
		if err != nil {
			panic(err)
		}
		matrix := qr.Bitmap()
		const n = 272
		scale := n / len(matrix)
		shift := (n - scale*len(matrix)) / 2
		buf := bytes.Repeat([]byte{255}, n*n)
		for y, row := range matrix {
			for x, dark := range row {
				if !dark {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						buf[(shift+y*scale+dy)*n+shift+x*scale+dx] = 0
					}
				}
			}
		}
		binary.Write(os.Stdout, binary.BigEndian, uint16(len(q)))
		fmt.Fprint(os.Stdout, q)
		os.Stdout.Write(buf)
	}
}
