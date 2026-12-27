package manager

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"reflect"
	"testing"
	"time"

	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/envelope"
)

func newUnpaired(t *testing.T) bridge.Config {
	t.Helper()
	c, ok := bridge.NewNetwork(net.IPv4(192, 168, 1, 12), net.CIDRMask(24, 32), net.HardwareAddr{2, 1, 2, 3, 4, 5})
	if !ok {
		t.Fatal("network")
	}
	c.Host, c.User, c.SID = "sample", "user", "dummy"
	if err := c.NewIdentity(); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInvitationLifetimeAndIdentity(t *testing.T) {
	c := newUnpaired(t)
	now := time.Now()
	if _, err := refreshInvitation(c, c, now); err == nil {
		t.Fatal("live invitation replaced")
	}
	c.Expires = 0 // installed, never opened
	for i := 0; i < 2; i++ {
		if code, _ := c.Code(); code != "" || pairingStage(c) != "unpaired" {
			t.Fatal("inactive invitation became usable")
		}
		got, err := refreshInvitation(c, c, now)
		if err != nil {
			t.Fatal(err)
		}
		code, pin := got.Code()
		_, oldPin := c.Code()
		if code == "" || pin != oldPin || got.Pair == c.Pair || got.Expires != now.Add(5*time.Minute).Unix() {
			t.Fatal("new invitation has wrong expiration or identity")
		}
		want := c
		want.Expires, want.Pair = got.Expires, got.Pair
		if !reflect.DeepEqual(got, want) {
			t.Fatal("normal pairing changed the installation")
		}
		c = got
		c.Expires = now.Unix() - 1 // expired before scanning
	}
}

func TestInvitationCannotOverwritePhone(t *testing.T) {
	before := newUnpaired(t)
	before.Expires = 0
	phone := before
	phone.Pair = [32]byte{}
	phone.PhoneIP = "192.168.1.22"
	rand.Read(phone.StatusKey[:])
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	wrapping, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	phone.PhoneKey = make([]byte, envelope.PublicSize)
	copy(phone.PhoneKey, pub)
	wrapping.N.FillBytes(phone.PhoneKey[len(pub):])
	for _, want := range []string{"pending", "paired"} {
		phone.Rehearsed = want == "paired"
		if pairingStage(phone) != want {
			t.Fatal("unexpected stage", want)
		}
		for _, previous := range []bridge.Config{before, phone} {
			if _, err := refreshInvitation(previous, phone, time.Now()); err == nil {
				t.Fatal("normal pairing accepted a phone record", want)
			}
		}
	}
}

func TestInvitationRejectsPartialOrChangedRecords(t *testing.T) {
	before := newUnpaired(t)
	before.Expires = 0
	for _, change := range []func(*bridge.Config){
		func(c *bridge.Config) { c.PhoneIP = "192.168.1.22" },
		func(c *bridge.Config) { c.Rehearsed = true },
		func(c *bridge.Config) { c.StatusKey[0] = 1 },
		func(c *bridge.Config) { c.PhoneKey = []byte{1} },
		func(c *bridge.Config) { c.Version-- },
		func(c *bridge.Config) { c.Pair = [32]byte{} },
	} {
		after := before
		change(&after)
		if pairingStage(after) != "unknown" {
			t.Fatal("malformed record displayed as usable")
		}
		if _, err := refreshInvitation(after, after, time.Now()); err == nil {
			t.Fatal("partial phone record replaced")
		}
	}
	other := newUnpaired(t)
	other.Expires = 0
	if _, err := refreshInvitation(before, other, time.Now()); err == nil {
		t.Fatal("installation changed during refresh")
	}
}

func TestDisplayHintNeverAuthorizes(t *testing.T) {
	for _, hint := range []string{"", "pending", "paired", "unpaired", "unknown", "not a valid hint", "paired\x00other"} {
		want := "unknown"
		if hint == "pending" || hint == "paired" || hint == "unpaired" {
			want = hint
		}
		if publicPairing(false, hint) != want || publicPairing(true, hint) != "paired" {
			t.Errorf("incorrect display for %q", hint)
		}
		v := viewState{Installed: true, Running: true, CanInstall: true, stage: hint}
		if taskAllowed("enable", v) {
			t.Fatal("display hint authorized login")
		}
		v.Paired, v.Rehearsed = true, true
		if !taskAllowed("enable", v) {
			t.Fatal("stale hint blocked verified phone")
		}
		v.Enabled = true
		if taskAllowed("pair", v) {
			t.Fatal("invitation on enabled installation")
		}
	}
}

func TestWindowClosesAfterPhoneVerification(t *testing.T) {
	q := viewState{Running: true, Account: "PC/user", Pin: "code", Seconds: 1, QR: [][]bool{{true}}}
	pending := q
	pending.Paired, pending.PhoneCode, pending.PhoneIP = true, "device", "192.168.1.12"
	pending.Seconds, pending.QR = 0, nil
	if pairingWindowClosed(q, q, false) || pairingWindowClosed(q, pending, false) || pairingWindowClosed(pending, pending, false) {
		t.Fatal("closed before biometric verification")
	}
	complete := pending
	complete.Rehearsed = true
	if !pairingWindowClosed(pending, complete, false) || !pairingWindowClosed(q, complete, false) {
		t.Fatal("verified phone left the protected window open")
	}
	other := pending
	other.PhoneCode = "different"
	expired := q
	expired.Seconds = 0
	if !pairingWindowClosed(pending, other, false) || !pairingWindowClosed(q, expired, false) || !pairingWindowClosed(pending, q, false) || !pairingWindowClosed(pending, pending, true) {
		t.Fatal("stale pairing remained on screen")
	}
}
