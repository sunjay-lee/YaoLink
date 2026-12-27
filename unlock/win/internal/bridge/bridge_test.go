package bridge

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"yaolink.local/unlock/internal/envelope"
)

const fixtureIP = "192.168.1.22"

func validLAN() bool { return true }

// A test-only, process-local RSA key plays the role of the phone's wrapping
// key. Signing keys are generated separately for each synthetic phone.
var fixtureRSA = sync.OnceValues(func() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 2048)
})

var console = Peer{PID: 101, Session: 1, Started: 155}
var poll = [17]byte{1}
var password = []byte{0x61, 0, 0x78, 0}

func configured(t *testing.T) Config {
	t.Helper()
	c, _ := NewNetwork(net.IPv4(192, 168, 1, 12), net.CIDRMask(24, 32), net.HardwareAddr{2, 1, 2, 3, 4, 5})
	c.User = "本机测试"
	c.Host = "YaoLink-PC"
	c.SID = "fake"
	if err := c.NewIdentity(); err != nil {
		t.Fatal(err)
	}
	return c
}
func phone(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil || len(pub) != 65 {
		t.Fatal("P-256 public key", err)
	}
	rsaKey, err := fixtureRSA()
	if err != nil {
		t.Fatal(err)
	}
	point := make([]byte, envelope.PublicSize)
	copy(point, pub)
	rsaKey.N.FillBytes(point[65:])
	return k, point
}

func request(k [32]byte, challenge []byte, op byte) (req [33]byte) {
	req[0] = op
	copy(req[1:], proof(k, challenge, op))
	return
}

func invitation(k [32]byte, ch []byte, pub []byte) (req [33]byte) {
	req[0] = pairOp
	m := hmac.New(sha256.New, k[:])
	m.Write(ch)
	m.Write(req[:1])
	m.Write(pub)
	copy(req[1:], m.Sum(nil))
	return
}

type phoneReply struct {
	x    confirmation
	part [32]byte
}

func (r *phoneReply) unwrap(t *testing.T, op byte) {
	t.Helper()
	key, err := fixtureRSA()
	if err != nil {
		t.Fatal(err)
	}
	data, err := key.Decrypt(nil, r.x.wrapped[:], &rsa.OAEPOptions{Hash: crypto.SHA256, MGFHash: crypto.SHA1})
	defer clear(data)
	const domain = "YaoLinkUnlock-v3"
	if err != nil || len(data) != len(domain)+33 || string(data[:len(domain)]) != domain || data[len(domain)] != op {
		t.Fatal("invalid mobile challenge", err)
	}
	copy(r.part[:], data[len(domain)+1:])
}

func prepareReply(t *testing.T, b *Broker, op byte) (r phoneReply) {
	t.Helper()
	if !b.prepare(op, &r.x) {
		t.Fatal("missing confirmation")
	}
	r.unwrap(t, op)
	return r
}

func readReply(t *testing.T, c net.Conn, op byte) (r phoneReply) {
	t.Helper()
	var buf [1 + 32 + 256]byte
	if _, err := io.ReadFull(c, buf[:]); err != nil || buf[0] != ready {
		t.Fatal("missing wire confirmation", err)
	}
	copy(r.x.nonce[:], buf[1:33])
	copy(r.x.wrapped[:], buf[33:])
	r.unwrap(t, op)
	return r
}

// Construct the phone's transcript independently of the broker's encoder.
func signature(t *testing.T, k *ecdsa.PrivateKey, op byte, r phoneReply) []byte {
	t.Helper()
	msg := append([]byte("YaoLinkUnlock-v3"), op)
	msg = append(msg, r.x.nonce[:]...)
	msg = append(msg, r.x.wrapped[:]...)
	msg = append(msg, r.part[:]...)
	defer clear(msg)
	digest := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, k, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func (r phoneReply) submit(b *Broker, op byte, epoch uint64, sig []byte) byte {
	return b.approve(op, epoch, &r.x, sig, r.part[:])
}

func (r phoneReply) frame(sig []byte) []byte {
	buf := make([]byte, 1, 1+len(sig)+len(r.part))
	buf[0] = byte(len(sig))
	buf = append(buf, sig...)
	return append(buf, r.part[:]...)
}

// The broker fixture seals a synthetic credential to the actual public key
// enrolled by the test client. No OS credential or real LAN peer is involved.
func bindFixture(b *Broker, plain []byte) error {
	var scope [32]byte
	rand.Read(scope[:])
	record, err := envelope.Seal(b.config.PhoneKey, scope[:], plain)
	if err != nil {
		return err
	}
	b.Wrapped = func() ([256]byte, error) { return envelope.Challenge(record) }
	b.LoadLocal = func(wrapped [256]byte, part []byte) ([]byte, error) {
		return envelope.Open(record, scope[:], wrapped[:], part)
	}
	return nil
}

func paired(t *testing.T) (Config, *ecdsa.PrivateKey) {
	t.Helper()
	c := configured(t)
	k, pub := phone(t)
	b := New(c, false, func(Config) error { return nil })
	var challenge [32]byte
	rand.Read(challenge[:])
	r := b.pair(challenge[:], invitation(c.Pair, challenge[:], pub), pub, fixtureIP)
	if len(r) != 33 || r[0] != ok || !b.config.Paired() {
		t.Fatal("pairing")
	}
	clear(r)
	return b.config, k
}

func signedOnline(t *testing.T) (*Broker, *time.Time, *ecdsa.PrivateKey) {
	t.Helper()
	c, k := paired(t)
	c.Rehearsed = true
	b := New(c, true, func(Config) error { return nil })
	if err := bindFixture(b, password); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	b.now = func() time.Time { return now }
	b.Pipe(console, poll)
	return b, &now, k
}

func online(t *testing.T) (*Broker, *time.Time) {
	t.Helper()
	b, now, _ := signedOnline(t)
	return b, now
}

func start(b *Broker) (byte, uint64) {
	ch := []byte("simulation")
	return b.begin(ch, request(b.config.StatusKey, ch, loginOp))
}

// Isolate grant expiry and serialization checks from the wire protocol. Real
// approval tests below use actual ECDSA operations and a local-only fixture.
func (b *Broker) submit(epoch uint64, pwd []byte) byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.submitLocked(epoch, pwd)
}

func TestOneShot(t *testing.T) {
	b, _ := online(t)
	code, ep := start(b)
	if code != ready || b.submit(ep, password) != ok {
		t.Fatal("start")
	}
	raw := b.item.Password
	r := b.Pipe(console, poll)
	wrong := [17]byte{2}
	if r[0] != 1 || b.Pipe(console, wrong)[0] != 0 {
		t.Fatal("id")
	}
	grab := [17]byte{2}
	copy(grab[1:], r[1:17])
	other := console
	other.Session++
	if b.Pipe(other, grab)[0] != 0 {
		t.Fatal("cross session")
	}
	var wg sync.WaitGroup
	var count atomic.Int32
	for range 16 {
		wg.Go(func() {
			out := b.Pipe(console, grab)
			if out[0] == 2 {
				count.Add(1)
				if int(binary.LittleEndian.Uint16(out[17:19])) != len(password) || !bytes.Equal(out[19:], password) {
					t.Error("bad payload")
				}
			}
		})
	}
	wg.Wait()
	if count.Load() != 1 || !bytes.Equal(raw, make([]byte, len(raw))) {
		t.Fatal("replay or stale data")
	}
}
func TestExpireAndSwitch(t *testing.T) {
	for _, reason := range []string{"expired", "silent", "session", "switch", "reused PID"} {
		t.Run(reason, func(t *testing.T) {
			b, now := online(t)
			_, ep := start(b)
			if b.submit(ep, password) != ok {
				t.Fatal("submit")
			}
			raw := b.item.Password
			switch reason {
			case "expired":
				for range 15 {
					*now = now.Add(time.Second)
					b.Pipe(console, poll)
				}
			case "silent":
				*now = now.Add(5 * time.Second)
				b.Tick()
			case "session":
				b.Invalidate()
			case "switch":
				p := console
				p.Session++
				b.Pipe(p, poll)
			case "reused PID":
				p := console
				p.Started++
				b.Pipe(p, poll)
			}
			if b.Pipe(console, poll)[0] != 0 || !bytes.Equal(raw, make([]byte, len(raw))) {
				t.Fatal("old grant survived")
			}
		})
	}
}
func TestRaceAgainstLockTransition(t *testing.T) {
	b, _ := online(t)
	_, ep := start(b)
	b.Invalidate()
	if r, _ := start(b); r != offline {
		t.Fatal("no login UI")
	}
	b.Pipe(console, poll)
	if b.submit(ep, password) != offline {
		t.Fatal("old challenge survived")
	}
}
func TestRateLimit(t *testing.T) {
	b, now := online(t)
	for range 3 {
		b.Pipe(console, poll)
		code, ep := start(b)
		if code != ready || b.submit(ep, password) != ok {
			t.Fatal("submit")
		}
		if code, _ := start(b); code != busy {
			t.Fatal("must throttle")
		}
		*now = now.Add(time.Minute)
	}
	b.Pipe(console, poll)
	if code, _ := start(b); code != busy {
		t.Fatal("too many attempts")
	}
	*now = now.Add(3 * time.Minute)
	b.Pipe(console, poll)
	if code, _ := start(b); code != ready {
		t.Fatal("cooldown")
	}
}
func TestInvalidPassword(t *testing.T) {
	b, _ := online(t)
	_, ep := start(b)
	for _, bad := range [][]byte{nil, {1}, {0, 0}, {0, 1, 0, 0}, bytes.Repeat([]byte{1}, 514)} {
		if b.submit(ep, bad) != failed {
			t.Fatal("format accepted")
		}
	}
}
func TestPairingAndRehearsal(t *testing.T) {
	c := configured(t)
	code, pin := c.Code()
	if !strings.HasPrefix(code, "yaolink-unlock3|") || !strings.HasSuffix(code, "|24") || len(pin) != 12 {
		t.Fatal("wrong QR version")
	}
	saves := 0
	b := New(c, true, func(Config) error { saves++; return nil })
	b.LoadLocal = func([256]byte, []byte) ([]byte, error) {
		t.Error("local secret accessed during rehearsal")
		return nil, errors.New("unexpected")
	}
	k, pub := phone(t)
	other, wrong := phone(t)
	ch := []byte("fresh enrollment challenge")
	req := invitation(c.Pair, ch, pub)
	old := req
	old[0] = 1
	malformed := bytes.Clone(pub)
	clear(malformed[:65])
	invalidRSA := bytes.Clone(pub)
	invalidRSA[65] &= 0x7f
	for _, remote := range []string{c.IP, c.Broadcast, "192.168.1.0", "192.168.2.22", "127.0.0.1", ""} {
		if out := b.pair(ch, req, pub, remote); !bytes.Equal(out, []byte{denied}) || saves != 0 || b.config.PhoneIP != "" {
			t.Fatal("invalid enrollment address", remote)
		}
	}
	for _, attempt := range []struct {
		what string
		ch   []byte
		req  [33]byte
		pub  []byte
	}{
		{"wrong challenge", []byte("other"), req, pub},
		{"wrong QR", ch, invitation([32]byte{99}, ch, pub), pub},
		{"wrong phone", ch, req, wrong},
		{"invalid public key", ch, invitation(c.Pair, ch, malformed), malformed},
		{"truncated public key", ch, invitation(c.Pair, ch, pub[:320]), pub[:320]},
		{"old public key", ch, invitation(c.Pair, ch, pub[:65]), pub[:65]},
		{"invalid wrapping key", ch, invitation(c.Pair, ch, invalidRSA), invalidRSA},
		{"old operation", ch, old, pub},
	} {
		if out := b.pair(attempt.ch, attempt.req, attempt.pub, fixtureIP); !bytes.Equal(out, []byte{denied}) || saves != 0 || b.config.Paired() || b.config.Pair != c.Pair {
			t.Fatal(attempt.what)
		}
	}
	res := b.pair(ch, req, pub, fixtureIP)
	if len(res) != 33 || res[0] != ok || !bytes.Equal(res[1:], b.config.StatusKey[:]) || !b.config.Paired() ||
		saves != 1 || b.config.PhoneIP != fixtureIP || b.config.StatusKey == c.Pair || b.config.Pair != [32]byte{} || b.config.Expires != 0 || b.config.Rehearsed {
		t.Fatal("failed to exchange QR for independent status key")
	}
	clear(res)
	if out := b.pair(ch, req, pub, fixtureIP); !bytes.Equal(out, []byte{denied}) || saves != 1 {
		t.Fatal("replayed pairing")
	}
	clear(pub)
	if s, _ := b.config.Code(); s != "" || !b.config.Paired() {
		t.Fatal("QR still usable or key aliased")
	}
	b.Pipe(console, poll)
	if r, _ := start(b); r != rehearsal {
		t.Fatal("enabled early")
	}
	key := b.config.StatusKey
	if r, _ := b.begin(ch, request(key, ch, readOp)); r != rehearsal || b.config.Rehearsed {
		t.Fatal("status promoted pairing")
	}
	codeByte, epoch := b.begin(ch, request(key, ch, checkOp))
	if codeByte != ready || b.config.Rehearsed {
		t.Fatal("status proof alone authorized rehearsal")
	}
	reply := prepareReply(t, b, checkOp)
	if reply.submit(b, checkOp, epoch, signature(t, other, checkOp, reply)) != denied ||
		reply.submit(b, checkOp, epoch, signature(t, k, loginOp, reply)) != denied ||
		b.config.Rehearsed || saves != 1 {
		t.Fatal("invalid rehearsal signature accepted")
	}
	incorrect := reply
	incorrect.part[0] ^= 1
	if incorrect.submit(b, checkOp, epoch, signature(t, k, checkOp, incorrect)) != denied || b.config.Rehearsed || saves != 1 {
		t.Fatal("signed but incorrect rehearsal share")
	}
	if reply.submit(b, loginOp, epoch, signature(t, k, loginOp, reply)) != offline {
		t.Fatal("login during rehearsal")
	}
	if reply.submit(b, checkOp, epoch, signature(t, k, checkOp, reply)) != rehearsal || !b.config.Rehearsed || saves != 2 {
		t.Fatal("signed rehearsal failed")
	}
	if r, _ := start(b); r != rehearsal {
		t.Fatal("auto enabled")
	}
}

func TestRejectStaleOrUnsavedPair(t *testing.T) {
	c := configured(t)
	_, pub := phone(t)
	ch := []byte("confirm")
	req := invitation(c.Pair, ch, pub)
	fail := func(Config) error { return errors.New("disk full") }
	b := New(c, false, fail)
	if r := b.pair(ch, req, pub, fixtureIP); !bytes.Equal(r, []byte{failed}) || b.config.Paired() || b.config.StatusKey != [32]byte{} || b.config.Pair != c.Pair {
		t.Fatal("pair persistence failure")
	}
	b.now = func() time.Time { return time.Unix(c.Expires, 0) }
	if r := b.pair(ch, req, pub, fixtureIP); !bytes.Equal(r, []byte{denied}) {
		t.Fatal("expired QR")
	}
	for _, version := range []int{1, 2} {
		c.Version = version
		b = New(c, false, fail)
		if r := b.pair(ch, req, pub, fixtureIP); !bytes.Equal(r, []byte{denied}) {
			t.Fatal("legacy QR", version)
		}
	}
	cfg, k := paired(t)
	b = New(cfg, true, fail)
	reply := prepareReply(t, b, checkOp)
	if r := reply.submit(b, checkOp, 0, signature(t, k, checkOp, reply)); r != failed || b.config.Rehearsed {
		t.Fatal("rehearsal persistence failure")
	}
}

func TestStatusScopeAndWrongOperation(t *testing.T) {
	b, _, k := signedOnline(t)
	b.LoadLocal = func([256]byte, []byte) ([]byte, error) {
		t.Error("retrieved local secret for invalid operation")
		return nil, errors.New("unexpected")
	}
	ch := []byte("test")
	key := b.config.StatusKey
	read := request(key, ch, readOp)
	if state, _ := b.begin(ch, read); state != ready {
		t.Fatal("read failed")
	}
	read[0] = loginOp
	if state, _ := b.begin(ch, read); state != denied {
		t.Fatal("status proof reused as login")
	}
	if state, _ := b.begin([]byte("other"), request(key, ch, loginOp)); state != denied {
		t.Fatal("challenge not bound")
	}
	for _, op := range []byte{0, 1, pairOp, 6, 255} {
		if state, _ := b.begin(ch, request(key, ch, op)); state != denied {
			t.Fatal("wrong operation", op)
		}
	}
	_, epoch := start(b)
	reply := prepareReply(t, b, loginOp)
	other, _ := phone(t)
	different := reply
	different.x.nonce[0] ^= 1
	wrongWrap := reply
	wrongWrap.x.wrapped[0] ^= 1
	wrongPart := reply
	wrongPart.part[0] ^= 1
	for _, sig := range [][]byte{nil, {1, 2, 3}, proof(key, reply.x.nonce[:], loginOp), signature(t, other, loginOp, reply),
		signature(t, k, loginOp, wrongWrap), signature(t, k, loginOp, wrongPart), signature(t, k, loginOp, different), signature(t, k, checkOp, reply), signature(t, k, readOp, reply)} {
		if got := reply.submit(b, loginOp, epoch, sig); got != denied {
			t.Fatal("invalid approval", got)
		}
	}
	if reply.submit(b, readOp, epoch, signature(t, k, readOp, reply)) != denied || len(b.item.Password) > 0 || len(b.submitted) > 0 {
		t.Fatal("read scope escaped")
	}
}

func TestSignedApprovalGatesLocalLoad(t *testing.T) {
	for _, reason := range []string{"stale console", "PID reuse", "provider timed out", "busy", "missing callback", "failed read", "invalid local password", "success"} {
		t.Run(reason, func(t *testing.T) {
			b, now, k := signedOnline(t)
			code, epoch := start(b)
			if code != ready {
				t.Fatal("start")
			}
			reply := prepareReply(t, b, loginOp)
			sig := signature(t, k, loginOp, reply)
			loads, receipts := 0, 0
			b.Granted = func() { receipts++ }
			var raw []byte
			b.LoadLocal = func([256]byte, []byte) ([]byte, error) {
				loads++
				raw = bytes.Clone(password)
				if reason == "failed read" {
					return raw, errors.New("fixture unavailable")
				}
				if reason == "invalid local password" {
					raw[2], raw[3] = 0, 0
				}
				return raw, nil
			}
			want, wantLoads := offline, 0
			switch reason {
			case "stale console":
				b.Invalidate()
				b.Pipe(console, poll)
			case "PID reuse":
				p := console
				p.Started++
				b.Pipe(p, poll)
			case "provider timed out":
				*now = now.Add(5 * time.Second)
			case "busy":
				if b.submit(epoch, password) != ok {
					t.Fatal("fixture")
				}
				want = busy
			case "missing callback":
				b.LoadLocal = nil
				want = failed
			case "failed read", "invalid local password":
				want, wantLoads = failed, 1
			case "success":
				want, wantLoads = ok, 1
			}
			got := reply.submit(b, loginOp, epoch, sig)
			if (receipts == 1) != (want == ok) || receipts > 1 {
				t.Fatal("incorrect approval timestamp event")
			}
			if got != want || loads != wantLoads {
				t.Fatalf("got %d, loads %d, want %d and %d", got, loads, want, wantLoads)
			}
			if !bytes.Equal(raw, make([]byte, len(raw))) {
				t.Fatal("load buffer still live")
			}
			if want == ok {
				if !bytes.Equal(b.item.Password, password) {
					t.Fatal("grant not independently copied")
				}
				if reply.submit(b, loginOp, epoch, sig) != busy || loads != 1 || receipts != 1 {
					t.Fatal("duplicate approval loaded local secret")
				}
				grantCopy := b.item.Password
				b.Invalidate()
				if !bytes.Equal(grantCopy, make([]byte, len(grantCopy))) {
					t.Fatal("invalidated grant not wiped")
				}
			} else if want != busy && (len(b.item.Password) > 0 || len(b.submitted) > 0) {
				t.Fatal("unsuccessful approval published credentials")
			}
		})
	}
}

func TestConcurrentSignedApprovals(t *testing.T) {
	b, _, k := signedOnline(t)
	_, epoch := start(b)
	var loads, accepted atomic.Int32
	open := b.LoadLocal
	b.LoadLocal = func(w [256]byte, part []byte) ([]byte, error) { loads.Add(1); return open(w, part) }
	var wg sync.WaitGroup
	for range 16 {
		reply := prepareReply(t, b, loginOp)
		sig := signature(t, k, loginOp, reply)
		wg.Go(func() {
			got := reply.submit(b, loginOp, epoch, sig)
			if got == ok {
				accepted.Add(1)
			} else if got != busy {
				t.Errorf("unexpected result %d", got)
			}
		})
	}
	wg.Wait()
	if loads.Load() != 1 || accepted.Load() != 1 {
		t.Fatal("more than one local read or approval", loads.Load(), accepted.Load())
	}
}

func pipeExchange(t *testing.T, b *Broker, run func(net.Conn, []byte)) {
	t.Helper()
	pipeWithLAN(t, b, validLAN, run)
}
func pipeWithLAN(t *testing.T, b *Broker, valid func() bool, run func(net.Conn, []byte)) {
	t.Helper()
	server, client := net.Pipe()
	done := make(chan struct{})
	go func() { defer close(done); b.Serve(server, fixtureIP, valid) }()
	defer func() { client.Close(); <-done }()
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var ch [32]byte
	if _, err := io.ReadFull(client, ch[:]); err != nil {
		t.Fatal(err)
	}
	run(client, ch[:])
}
func expectEnd(t *testing.T, c net.Conn, want []byte) {
	t.Helper()
	got, e := io.ReadAll(c)
	if e != nil || !bytes.Equal(got, want) {
		t.Fatalf("unexpected terminal response length %d, error %v", len(got), e)
	}
}

func TestServeOneChallengeOneApproval(t *testing.T) {
	b, now, k := signedOnline(t)
	var loads atomic.Int32
	open := b.LoadLocal
	b.LoadLocal = func(w [256]byte, part []byte) ([]byte, error) { loads.Add(1); return open(w, part) }
	var previous []byte
	var lastNonce [32]byte
	for _, step := range []string{"status", "truncated", "oversized", "stale", "success", "replay"} {
		pipeExchange(t, b, func(c net.Conn, ch []byte) {
			op := loginOp
			if step == "status" {
				op = readOp
			}
			req := request(b.config.StatusKey, ch, op)
			if _, err := c.Write(req[:]); err != nil {
				t.Fatal(err)
			}
			if step == "status" {
				expectEnd(t, c, []byte{ready})
				return
			}
			reply := readReply(t, c, op)
			nonce := reply.x.nonce
			if nonce == lastNonce {
				t.Fatal("nonce reused")
			}
			lastNonce = nonce
			if step == "oversized" || step == "truncated" {
				n := byte(73)
				if step == "truncated" {
					n = 7
				}
				if _, err := c.Write([]byte{n}); err != nil {
					t.Fatal(err)
				}
				expectEnd(t, c, nil)
				return
			}
			sig := signature(t, k, loginOp, reply)
			want := ok
			switch step {
			case "stale":
				b.Invalidate()
				b.Pipe(console, poll)
				want = offline
			case "success":
				previous = sig
			case "replay":
				sig = previous
				want = denied
			}
			if _, err := c.Write(reply.frame(sig)); err != nil {
				t.Fatal(err)
			}
			expectEnd(t, c, []byte{want})
		})
		if step == "success" {
			if loads.Load() != 1 || !bytes.Equal(b.item.Password, password) {
				t.Fatal("local fixture not loaded")
			}
			b.Invalidate()
			*now = now.Add(time.Minute)
			b.Pipe(console, poll)
		} else if step == "replay" {
			if loads.Load() != 1 || len(b.item.Password) > 0 {
				t.Fatal("replayed signature accepted")
			}
		} else if loads.Load() != 0 {
			t.Fatal("unexpected load at", step)
		}
	}
}

// Every connection below is an in-memory pipe. Supplying an address exercises
// the same broker policy as a TCP peer without binding to a physical adapter.
func TestPinnedLANAtConnection(t *testing.T) {
	b, _ := online(t)
	for _, tc := range []struct {
		label  string
		remote string
		route  func() bool
	}{
		{"other phone same subnet", "192.168.1.23", validLAN},
		{"different LAN", "192.168.2.22", validLAN},
		{"PC address", b.config.IP, validLAN},
		{"no route check", fixtureIP, nil},
		{"wrong interface", fixtureIP, func() bool { return false }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			server, client := net.Pipe()
			defer client.Close()
			if err := client.SetDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			go b.Serve(server, tc.remote, tc.route)
			var one [1]byte
			if n, err := client.Read(one[:]); n != 0 || err != io.EOF {
				t.Fatalf("expected close before issuing challenge, got %d bytes and %v", n, err)
			}
		})
	}
}

func TestLANChangedWhilePairing(t *testing.T) {
	c := configured(t)
	_, pub := phone(t)
	b := New(c, false, func(Config) error { t.Error("unexpected pairing save"); return nil })
	var changed atomic.Bool
	pipeWithLAN(t, b, func() bool { return !changed.Load() }, func(conn net.Conn, ch []byte) {
		req := invitation(c.Pair, ch, pub)
		changed.Store(true)
		if _, err := conn.Write(append(req[:], pub...)); err != nil {
			t.Fatal(err)
		}
		expectEnd(t, conn, nil)
	})
	if b.config.Paired() || b.config.Pair != c.Pair || b.config.PhoneIP != "" {
		t.Fatal("changed route consumed pairing")
	}
}

func TestLANChangedBeforeFinalApproval(t *testing.T) {
	for _, op := range []byte{checkOp, loginOp} {
		t.Run(fmt.Sprintf("operation %d", op), func(t *testing.T) {
			b, _, k := signedOnline(t)
			if op == checkOp {
				b.config.Rehearsed = false
			}
			b.save = func(Config) error { t.Error("saved rehearsal after route change"); return nil }
			b.LoadLocal = func([256]byte, []byte) ([]byte, error) {
				t.Error("loaded local record after route change")
				return nil, errors.New("unexpected")
			}
			var changed atomic.Bool
			pipeWithLAN(t, b, func() bool { return !changed.Load() }, func(c net.Conn, ch []byte) {
				req := request(b.config.StatusKey, ch, op)
				if _, err := c.Write(req[:]); err != nil {
					t.Fatal(err)
				}
				reply := readReply(t, c, op)
				frame := reply.frame(signature(t, k, op, reply))
				defer clear(frame)
				// A valid response is in flight when the selected interface changes.
				if _, err := c.Write(frame[:len(frame)-1]); err != nil {
					t.Fatal(err)
				}
				changed.Store(true)
				if _, err := c.Write(frame[len(frame)-1:]); err != nil {
					t.Fatal(err)
				}
				expectEnd(t, c, nil)
			})
			if len(b.item.Password) != 0 || len(b.submitted) != 0 || op == checkOp && b.config.Rehearsed {
				t.Fatal("state changed after final route check failed")
			}
		})
	}
}

func TestSignedShareBoundToCurrentRecord(t *testing.T) {
	for _, reason := range []string{"wrong share", "rotated record", "missing share", "wrong size"} {
		t.Run(reason, func(t *testing.T) {
			b, _, k := signedOnline(t)
			_, epoch := start(b)
			r := prepareReply(t, b, loginOp)
			want := failed
			switch reason {
			case "wrong share":
				r.part[0] ^= 1 // Legitimate phone signature, but a different share.
			case "rotated record":
				if err := bindFixture(b, password); err != nil {
					t.Fatal(err)
				}
			case "missing share":
				clear(r.part[:])
				want = denied
			case "wrong size":
				want = denied
			}
			part := r.part[:]
			if reason == "wrong size" {
				part = part[:31]
			}
			if got := b.approve(loginOp, epoch, &r.x, signature(t, k, loginOp, r), part); got != want {
				t.Fatalf("got %d, want %d", got, want)
			}
			if len(b.item.Password) != 0 || len(b.submitted) != 0 {
				t.Fatal("invalid share issued grant")
			}
		})
	}
}

func TestRehearsalChallengeIsDisposable(t *testing.T) {
	config, k := paired(t)
	saves := 0
	b := New(config, false, func(Config) error { saves++; return nil })
	var first phoneReply
	for _, attempt := range []string{"incorrect", "previous", "current"} {
		wantSaves := 0
		if attempt == "current" {
			wantSaves = 1
		}
		pipeExchange(t, b, func(c net.Conn, ch []byte) {
			req := request(config.StatusKey, ch, checkOp)
			if _, err := c.Write(req[:]); err != nil {
				t.Fatal(err)
			}
			reply := readReply(t, c, checkOp)
			want := denied
			if attempt == "incorrect" {
				first = reply
				reply.part[0] ^= 1
			} else {
				if reply.x.nonce == first.x.nonce || reply.x.wrapped == first.x.wrapped || reply.part == first.part {
					t.Fatal("rehearsal reused challenge")
				}
				if attempt == "previous" {
					reply.part = first.part
				} else {
					want = rehearsal
				}
			}
			if _, err := c.Write(reply.frame(signature(t, k, checkOp, reply))); err != nil {
				t.Fatal(err)
			}
			expectEnd(t, c, []byte{want})
		})
		if b.config.Rehearsed != (attempt == "current") || saves != wantSaves {
			t.Fatal("rehearsal state persisted without the current share")
		}
	}
}

func TestNetwork(t *testing.T) {
	c := configured(t)
	if c.Broadcast != "192.168.1.255" || c.MAC != "020102030405" || !c.Allows("192.168.1.1") {
		t.Fatal("config")
	}
	for _, s := range []string{"192.168.2.1", "127.0.0.1", "10.0.0.1", "::1", "8.8.8.8", "bad"} {
		if c.Allows(s) {
			t.Fatalf("unexpectedly allowed %s", s)
		}
	}
	if _, ok := NewNetwork(net.ParseIP("8.8.8.8"), net.CIDRMask(24, 32), nil); ok {
		t.Fatal("public address")
	}
}
func TestShortOrInvalidRequest(t *testing.T) {
	b, _ := online(t)
	for _, op := range []byte{0, 1, 2, 3, 4, 255} {
		a, c := net.Pipe()
		go b.Serve(a, fixtureIP, validLAN)
		buf := make([]byte, 32)
		if _, e := io.ReadFull(c, buf); e != nil {
			t.Fatal(e)
		}
		if _, e := c.Write(append([]byte{op}, make([]byte, 32)...)); e != nil {
			t.Fatal(e)
		}
		if _, e := io.ReadFull(c, buf[:1]); e != nil || buf[0] != denied {
			t.Fatal("unauthenticated")
		}
		c.Close()
	}
}
func TestAndroidLoopback(t *testing.T) {
	script := os.Getenv("YAOLINK_JVM")
	if script == "" {
		t.Skip("set YAOLINK_JVM to the absolute path of mobile/test/run.sh")
	}
	c := configured(t)
	q, _ := c.Code()
	cfg, err := c.TLS()
	if err != nil {
		t.Fatal(err)
	}
	l, err := tls.Listen("tcp4", "127.0.0.1:"+Port, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	b := New(c, false, func(Config) error { return nil })
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 4; i++ {
			conn, err := l.Accept()
			if err != nil {
				done <- err
				return
			}
			b.Serve(conn, fixtureIP, validLAN)
			if i == 1 {
				if !b.config.Paired() || !b.config.Rehearsed {
					done <- fmt.Errorf("missing signed rehearsal")
					return
				}
				b = New(b.config, true, func(Config) error { return nil })
				var fixture bytes.Buffer
				if err := binary.Write(&fixture, binary.LittleEndian, utf16.Encode([]rune("演练A9!"))); err != nil {
					done <- err
					return
				}
				err = bindFixture(b, fixture.Bytes())
				clear(fixture.Bytes())
				if err != nil {
					done <- err
					return
				}
				b.Pipe(console, poll)
			}
		}
		r := b.Pipe(console, poll)
		var req [17]byte
		copy(req[:], r)
		req[0] = 2
		out := b.Pipe(console, req)
		defer clear(out)
		var buf bytes.Buffer
		binary.Write(&buf, binary.LittleEndian, utf16.Encode([]rune("演练A9!")))
		if out[0] != 2 || !bytes.Equal(out[19:], buf.Bytes()) {
			done <- fmt.Errorf("test credential not delivered")
			return
		}
		done <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", script)
	cmd.Stdin = strings.NewReader(q + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	t.Log(string(out))
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("timeout")
	}
}

func TestConsoleReady(t *testing.T) {
	c := configured(t)
	cases := []struct {
		what         string
		state        uint32
		flags        int32
		user, domain string
		expect       bool
	}{
		{"cold boot", 1, -1, "", "", true},
		{"locked", 0, 0, c.User, c.Host, true},
		{"unlocked", 0, 1, c.User, c.Host, false},
		{"other user", 0, 0, "someone", c.Host, false},
		{"different domain", 0, 0, c.User, "foreign", false},
		{"disconnected", 4, 0, c.User, c.Host, false},
		{"unknown", 0, -1, c.User, c.Host, false},
	}
	for _, test := range cases {
		if ConsoleReady(1, 1, 1, test.state, test.flags, test.user, test.domain, c) != test.expect {
			t.Error(test.what)
		}
		if ConsoleReady(1, 1, 2, test.state, test.flags, test.user, test.domain, c) {
			t.Error("non-current console")
		}
	}
}
func TestSimultaneousApprovals(t *testing.T) {
	b, _ := online(t)
	var wg sync.WaitGroup
	var attempts atomic.Int32
	for range 24 {
		wg.Go(func() {
			status, ep := start(b)
			if status == ready && b.submit(ep, password) == ok {
				attempts.Add(1)
			}
		})
	}
	wg.Wait()
	if attempts.Load() != 1 {
		t.Fatal(attempts.Load())
	}
}
func TestRotate(t *testing.T) {
	c, _ := paired(t)
	c.Rehearsed = true
	before := c
	if e := c.NewIdentity(); e != nil {
		t.Fatal(e)
	}
	if c.Paired() || c.Rehearsed || c.PhoneIP != "" || len(c.PhoneKey) != 0 || c.Pair == before.Pair || bytes.Equal(c.Certificate, before.Certificate) {
		t.Fatal("credentials not rotated")
	}
	b := New(c, true, func(Config) error { return nil })
	old := request(before.StatusKey, []byte("test"), 2)
	if response, _ := b.begin([]byte("test"), old); response != denied {
		t.Fatal("old pairing accepted")
	}
}
