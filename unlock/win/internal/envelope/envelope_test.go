package envelope

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"testing"
)

func TestRecordAndRotation(t *testing.T) {
	priv, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	pub := make([]byte, PublicSize)
	priv.N.FillBytes(pub[65:])
	scope := make([]byte, 32)
	rand.Read(scope)
	unwrap := func(w []byte, op byte) []byte {
		b, e := priv.Decrypt(nil, w, &rsa.OAEPOptions{Hash: crypto.SHA256, MGFHash: crypto.SHA1})
		if e != nil || len(b) != len(Domain)+33 || string(b[:len(Domain)]) != Domain || b[len(Domain)] != op {
			t.Fatal("mobile unwrap format")
		}
		return b[len(Domain)+1:]
	}
	var sample [32]byte
	w, e := Rehearse(pub, sample[:])
	if e != nil || !bytes.Equal(unwrap(w, check), sample[:]) {
		t.Fatal("rehearsal")
	}
	for _, n := range []int{2, 14, 512} {
		pwd := make([]byte, n)
		rand.Read(pwd)
		a, e := Seal(pub, scope, pwd)
		if e != nil || len(a) != recordSize {
			t.Fatal("record", e)
		}
		first, _ := Challenge(a)
		part := unwrap(first[:], login)
		recovered, e := Open(a, scope, first[:], part)
		if e != nil || !bytes.Equal(recovered, pwd) {
			t.Fatal("joint authorization")
		}
		next, e := Seal(pub, scope, recovered)
		clear(recovered)
		second, _ := Challenge(next)
		if e != nil || first == second || bytes.Equal(a, next) {
			t.Fatal("no rotation")
		}
		bad := func(blob, context, wrapped, key []byte) {
			t.Helper()
			if b, e := Open(blob, context, wrapped, key); e == nil || len(b) > 0 {
				t.Fatal("unexpected authorization")
			}
		}
		bad(a, scope, first[:], nil)
		bad(a, scope, first[:], make([]byte, 32))
		bad(a, scope, first[:], sample[:])
		bad(a, make([]byte, 32), first[:], part)
		bad(next, scope, first[:], part)
		bad(next, scope, second[:], part)
		bad(a[:header-1], scope, first[:], part)
		for _, i := range []int{0, 4, header - 1, header, recordSize - 1} {
			edited := bytes.Clone(a)
			edited[i] ^= 1
			bad(edited, scope, first[:], part)
		}
	}
}
