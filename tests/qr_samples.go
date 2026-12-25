//go:build ignore

// Synthetic, reproducible ZXing test inputs. Never used as live invitations.
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"

	qr "github.com/skip2/go-qrcode"
)

func main() {
	dir := os.Args[1]
	rng := rand.New(rand.NewPCG(7, 222))
	for i := range 400 {
		s := fmt.Sprintf("yaolink3|127.0.0.2|%016x%016x%016x%016x|%016x%016x%016x", rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64())
		img, err := qr.Encode(s, qr.Medium, -4)
		if err != nil {
			panic(err)
		}
		path := filepath.Join(dir, fmt.Sprintf("%03d", i))
		if err = os.WriteFile(path+".png", img, 0600); err != nil {
			panic(err)
		}
		if err = os.WriteFile(path+".txt", []byte(s), 0600); err != nil {
			panic(err)
		}
	}
}
