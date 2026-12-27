// Package envelope seals a local-only credential for joint use by this machine
// and a phone. The phone sees a wrapped random share, never credential bytes.
// The Windows layer protects the entire record with machine DPAPI and ACLs.
package envelope

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	_ "crypto/sha1" // Android Keystore MGF1 default only, never a signature digest
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/big"
)

const (
	Domain      = "YaoLinkUnlock-v3"
	PublicSize  = 65 + 256
	WrappedSize = 256
	ShareSize   = 32
	check       = 2
	login       = 3
	padded      = 514 // 2-byte length and up to 256 UTF-16 units
	header      = 4 + WrappedSize + ShareSize
	recordSize  = header + padded + 28 // includes 12 byte nonce and 16 byte tag
)

var invalid = errors.New("invalid device binding or credential")

func encryptionKey(pub []byte) (*rsa.PublicKey, error) {
	if len(pub) != PublicSize || pub[65]&128 == 0 || pub[PublicSize-1]&1 == 0 {
		return nil, invalid
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(pub[65:]), E: 65537}, nil
}
func ValidWrappingKey(pub []byte) bool { _, e := encryptionKey(pub); return e == nil }
func wrap(pub []byte, op byte, part []byte) ([]byte, error) {
	key, err := encryptionKey(pub)
	if err != nil || len(part) != ShareSize {
		return nil, invalid
	}
	payload := make([]byte, len(Domain)+1+ShareSize)
	defer clear(payload)
	copy(payload, Domain)
	payload[len(Domain)] = op
	copy(payload[len(Domain)+1:], part)
	return rsa.EncryptOAEPWithOptions(rand.Reader, key, payload, &rsa.OAEPOptions{Hash: crypto.SHA256, MGFHash: crypto.SHA1})
}

// Only a rehearsal gets a disposable challenge. A login can only use the
// wrapped share of an existing record. The phone checks the operation tag.
func Rehearse(pub []byte, target []byte) ([]byte, error) {
	if len(target) != ShareSize {
		return nil, invalid
	}
	rand.Read(target)
	return wrap(pub, check, target)
}
func box(local, part []byte) (cipher.AEAD, error) {
	if len(local) != ShareSize || len(part) != ShareSize {
		return nil, invalid
	}
	var both [64]byte
	defer clear(both[:])
	copy(both[:32], local)
	copy(both[32:], part)
	key, err := hkdf.Key(sha256.New, both[:], nil, Domain+"/credential", 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func aad(scope, record []byte) []byte {
	h := sha256.New()
	h.Write([]byte(Domain + "/record"))
	h.Write(scope)
	h.Write(record[:4+WrappedSize])
	return h.Sum(nil)
}
func Seal(pub, scope, plain []byte) ([]byte, error) {
	if len(scope) != 32 || len(plain) < 2 || len(plain) > 512 || len(plain)%2 != 0 {
		return nil, invalid
	}
	var part [32]byte
	defer clear(part[:])
	rand.Read(part[:])
	wrapped, err := wrap(pub, login, part[:])
	if err != nil {
		return nil, err
	}
	record := make([]byte, header, recordSize)
	copy(record, "YL03")
	copy(record[4:], wrapped)
	local := record[4+WrappedSize : header]
	rand.Read(local)
	a, err := box(local, part[:])
	if err != nil {
		clear(record)
		return nil, err
	}
	var data [padded]byte
	defer clear(data[:])
	binary.BigEndian.PutUint16(data[:], uint16(len(plain)))
	copy(data[2:], plain)
	return a.Seal(record, nil, data[:], aad(scope, record)), nil
}
func Challenge(record []byte) ([WrappedSize]byte, error) {
	var result [WrappedSize]byte
	if len(record) != recordSize || string(record[:4]) != "YL03" {
		return result, invalid
	}
	copy(result[:], record[4:4+WrappedSize])
	return result, nil
}
func Open(record, scope, expected, part []byte) ([]byte, error) {
	wrapped, err := Challenge(record)
	if err != nil || len(scope) != 32 || !hmac.Equal(wrapped[:], expected) {
		return nil, invalid
	}
	a, err := box(record[4+WrappedSize:header], part)
	if err != nil {
		return nil, invalid
	}
	data, err := a.Open(nil, nil, record[header:], aad(scope, record))
	defer clear(data)
	if err != nil || len(data) != padded {
		return nil, invalid
	}
	n := int(binary.BigEndian.Uint16(data))
	if n < 2 || n%2 != 0 || n > 512 {
		return nil, invalid
	}
	return append([]byte(nil), data[2:2+n]...), nil
}
