package bridge

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"time"

	"yaolink.local/unlock/internal/envelope"
)

// Each grant is bound to one observed LogonUI process on the physical console.
// Restart, unlock, session switch, power transition or expiry invalidates it.
type Peer struct {
	PID, Session uint32
	Started      uint64
}
type grant struct {
	ID       [16]byte
	Password []byte
	Until    time.Time
}
type Broker struct {
	mu        sync.Mutex
	config    Config
	save      func(Config) error
	enabled   bool
	peer      Peer
	pulse     time.Time
	epoch     uint64
	resume    resumeState
	item      grant
	submitted []time.Time
	now       func() time.Time
	// Set callbacks before starting the listener. Only locally loaded records may supply credentials.
	DesktopActive func() bool
	Granted       func()
	Wrapped       func() ([256]byte, error)
	LoadLocal     func(wrapped [256]byte, part []byte) ([]byte, error)
}

func New(c Config, enable bool, save func(Config) error) *Broker {
	return &Broker{config: c, save: save, enabled: enable && c.Paired() && c.Rehearsed, now: time.Now}
}
func (b *Broker) erase() { clear(b.item.Password); b.item = grant{} }
func (b *Broker) reset() { b.erase(); b.peer = Peer{}; b.pulse = time.Time{}; b.epoch++ }
func (b *Broker) Invalidate() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reset()
	b.resume.cycle = WakeCycle{}
}
func (b *Broker) Tick() { b.mu.Lock(); defer b.mu.Unlock(); b.expire(b.now()) }
func (b *Broker) expire(now time.Time) {
	if b.peer.PID != 0 && now.Sub(b.pulse) > 4*time.Second {
		b.reset()
	}
	if len(b.item.Password) > 0 && !now.Before(b.item.Until) {
		b.erase()
	}
}

// Pipe returns a fixed header and, only on a successful consume, the password.
// The caller owns the result and must wipe it after writing.
func (b *Broker) Pipe(p Peer, req [17]byte) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]byte, 19, 531)
	if !b.enabled || p.PID == 0 || p.Session == 0 || p.Session == ^uint32(0) {
		return out
	}
	now := b.now()
	b.expire(now)
	// An early poll cannot make a stale LogonUI appear ready. Require a
	// new authenticated poll after the resume transition has settled.
	if !b.resume.stable(now) {
		return out
	}
	switch req[0] {
	case 1:
		if p != b.peer {
			b.reset()
			b.peer = p
		}
		b.pulse = now
		if len(b.item.Password) > 0 {
			out[0] = 1
			copy(out[1:17], b.item.ID[:])
		}
	case 2:
		if p == b.peer && len(b.item.Password) > 0 && hmac.Equal(req[1:], b.item.ID[:]) {
			out[0] = 2
			copy(out[1:17], b.item.ID[:])
			binary.LittleEndian.PutUint16(out[17:], uint16(len(b.item.Password)))
			out = append(out, b.item.Password...)
			b.erase()
		}
	}
	return out
}
func proof(k [32]byte, challenge []byte, op byte) []byte {
	m := hmac.New(sha256.New, k[:])
	m.Write(challenge)
	m.Write([]byte{op})
	return m.Sum(nil)
}

const (
	ok byte = iota
	ready
	rehearsal
	denied
	offline
	busy
	failed
	unlocked
)

func (b *Broker) status(now time.Time) byte {
	b.expire(now)
	if !b.enabled {
		return rehearsal
	}
	if b.peer.PID == 0 {
		return ok
	}
	return ready
}

func (b *Broker) blocked(now time.Time) bool {
	for len(b.submitted) > 0 && now.Sub(b.submitted[0]) >= 5*time.Minute {
		b.submitted = b.submitted[1:]
	}
	n := len(b.submitted)
	return len(b.item.Password) != 0 || n >= 3 || (n > 0 && now.Sub(b.submitted[n-1]) < 15*time.Second)
}

const (
	checkOp byte = 2
	loginOp byte = 3
	readOp  byte = 4
	pairOp  byte = 5
)

func phoneKey(encoded []byte) (*ecdsa.PublicKey, error) {
	if !envelope.ValidWrappingKey(encoded) {
		return nil, io.ErrUnexpectedEOF
	}
	return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), encoded[:65])
}
func validPhone(encoded []byte) bool {
	_, err := phoneKey(encoded)
	return err == nil
}

// Pair proof covers the precise public key exported by the phone. Version 1
// requests are deliberately rejected. There is no password field on the wire.
func (b *Broker) pair(chall []byte, req [33]byte, pub []byte, remote string) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.config
	if req[0] != pairOp || c.Version != 3 || !c.Allows(remote) || remote == c.IP || c.PhoneIP != "" || c.Paired() || c.Pair == [32]byte{} ||
		b.now().Unix() >= c.Expires || len(pub) != envelope.PublicSize {
		return []byte{denied}
	}
	m := hmac.New(sha256.New, c.Pair[:])
	m.Write(chall)
	m.Write([]byte{pairOp})
	m.Write(pub)
	if !hmac.Equal(req[1:], m.Sum(nil)) || !validPhone(pub) {
		return []byte{denied}
	}
	c.PhoneIP = remote
	c.PhoneKey = append([]byte(nil), pub...)
	rand.Read(c.StatusKey[:])
	clear(c.Pair[:])
	c.Expires = 0
	c.Rehearsed = false
	if b.save(c) != nil {
		return []byte{failed}
	}
	b.config = c
	result := make([]byte, 33)
	copy(result[1:], c.StatusKey[:])
	return result
}

// A status key grants read-only access and the ability to request a fresh
// challenge. It can neither complete rehearsal nor initiate a Windows login.
func (b *Broker) begin(chall []byte, req [33]byte) (byte, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	op := req[0]
	c := b.config
	if (op != checkOp && op != loginOp && op != readOp) || !c.Paired() ||
		!hmac.Equal(req[1:], proof(c.StatusKey, chall, op)) {
		return denied, 0
	}
	if op == checkOp {
		return ready, b.epoch
	}
	now := b.now()
	state := b.status(now)
	if state == ready && b.blocked(now) {
		state = busy
	}
	if op == loginOp && state == ok {
		state = offline
	}
	return state, b.epoch
}

type confirmation struct {
	nonce     [32]byte
	wrapped   [256]byte
	rehearsal [32]byte
}

func (b *Broker) permitted(remote string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.config
	return c.Version == 3 && c.Allows(remote) && remote != c.IP && (c.PhoneIP == remote || (c.PhoneIP == "" && !c.Paired() && c.Pair != [32]byte{} && b.now().Unix() < c.Expires))
}

func (b *Broker) prepare(op byte, x *confirmation) bool {
	rand.Read(x.nonce[:])
	if op == checkOp {
		b.mu.Lock()
		pub := b.config.PhoneKey
		b.mu.Unlock()
		data, e := envelope.Rehearse(pub, x.rehearsal[:])
		if e != nil {
			return false
		}
		copy(x.wrapped[:], data)
		return true
	}
	if op != loginOp || b.Wrapped == nil {
		return false
	}
	var err error
	x.wrapped, err = b.Wrapped()
	return err == nil
}

func signedDigest(op byte, x *confirmation, part []byte) []byte {
	h := sha256.New()
	h.Write([]byte(envelope.Domain))
	h.Write([]byte{op})
	h.Write(x.nonce[:])
	h.Write(x.wrapped[:])
	h.Write(part)
	return h.Sum(nil)
}

// Each signature is checked against a server-generated nonce local to this
// one connection. Never accept a nonce or a target account from the client.
func (b *Broker) approve(op byte, epoch uint64, x *confirmation, signature, part []byte) byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	if op != checkOp && op != loginOp {
		return denied
	}
	if x == nil || len(part) != 32 || [32]byte(part) == [32]byte{} || (op == checkOp && !hmac.Equal(x.rehearsal[:], part)) {
		return denied
	}
	pub, err := phoneKey(b.config.PhoneKey)
	if err != nil || !ecdsa.VerifyASN1(pub, signedDigest(op, x, part), signature) {
		return denied
	}
	now := b.now()
	state := b.status(now)
	if op == checkOp {
		if !b.config.Rehearsed {
			next := b.config
			next.Rehearsed = true
			if b.save(next) != nil {
				return failed
			}
			b.config = next
		}
		return state
	}
	if state != ready || b.epoch != epoch {
		return offline
	}
	if b.blocked(now) {
		return busy
	}
	if b.LoadLocal == nil {
		return failed
	}
	pwd, err := b.LoadLocal(x.wrapped, part)
	defer clear(pwd)
	if err != nil {
		return failed
	}
	state = b.submitLocked(epoch, pwd)
	if state == ok && b.Granted != nil {
		b.Granted()
	}
	return state
}
func (b *Broker) submitLocked(epoch uint64, pwd []byte) byte {
	now := b.now()
	if b.status(now) != ready || epoch != b.epoch {
		return offline
	}
	if b.blocked(now) {
		return busy
	}
	if len(pwd) < 2 || len(pwd) > 512 || len(pwd)%2 != 0 {
		return failed
	}
	for i := 0; i < len(pwd); i += 2 {
		if pwd[i] == 0 && pwd[i+1] == 0 {
			return failed
		}
	}
	rand.Read(b.item.ID[:])
	b.item.Until = now.Add(15 * time.Second)
	b.item.Password = append([]byte(nil), pwd...)
	b.submitted = append(b.submitted, now)
	return ok
}

// Exactly one authenticated operation per pinned TLS connection.
func (b *Broker) Serve(c net.Conn, remote string, valid func() bool) {
	defer c.Close()
	if valid == nil || !b.permitted(remote) || !valid() {
		return
	}
	if err := c.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		return
	}
	var challenge [32]byte
	rand.Read(challenge[:])
	if _, err := c.Write(challenge[:]); err != nil {
		return
	}
	var req [33]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	op := req[0]
	if op == pairOp {
		var pub [envelope.PublicSize]byte
		if _, err := io.ReadFull(c, pub[:]); err != nil {
			return
		}
		if !valid() {
			return
		}
		result := b.pair(challenge[:], req, pub[:], remote)
		defer clear(result)
		c.Write(result)
		return
	}
	if !b.permitted(remote) || !valid() {
		return
	}
	state, epoch := b.begin(challenge[:], req)
	state = b.consoleStatus(op, state, epoch)
	if op == readOp || state != ready {
		c.Write([]byte{state})
		return
	}
	if op != checkOp && op != loginOp {
		return
	}
	var x confirmation
	defer clear(x.rehearsal[:])
	if !b.prepare(op, &x) {
		c.Write([]byte{failed})
		return
	}
	until := time.Now().Add(45 * time.Second)
	if err := c.SetDeadline(until); err != nil {
		return
	}
	if _, err := c.Write(append(append([]byte{ready}, x.nonce[:]...), x.wrapped[:]...)); err != nil {
		return
	}
	var length [1]byte
	if _, err := io.ReadFull(c, length[:]); err != nil || length[0] < 8 || length[0] > 72 {
		return
	}
	sig := make([]byte, length[0])
	if _, err := io.ReadFull(c, sig); err != nil || !time.Now().Before(until) {
		return
	}
	var part [32]byte
	defer clear(part[:])
	if _, err := io.ReadFull(c, part[:]); err != nil {
		return
	}
	if !b.permitted(remote) || !valid() || !time.Now().Before(until) {
		return
	}
	c.Write([]byte{b.approve(op, epoch, &x, sig, part[:])})
}
