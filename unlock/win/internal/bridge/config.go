// Package bridge provides a single-device, local-network login handoff.
// The persisted configuration contains no Windows account password.
package bridge

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const Port = "39829"

type Config struct {
	Host, User, SID, PhoneIP    string
	IP, Network, MAC, Broadcast string
	Certificate, Key            []byte
	Pair, StatusKey             [32]byte
	Version                     int
	PhoneKey                    []byte
	Expires                     int64
	Rehearsed                   bool
}

func (c *Config) Paired() bool {
	return c.Version == 3 && c.PhoneIP != "" && c.Allows(c.PhoneIP) && c.StatusKey != [32]byte{} && validPhone(c.PhoneKey)
}
func (c *Config) NewIdentity() error {
	ip := net.ParseIP(c.IP)
	if ip.To4() == nil || !ip.IsPrivate() || !c.Allows(ip.String()) {
		return errors.New("请选择已连接的私有 IPv4 网卡")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return err
	}
	now := time.Now()
	cert := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "YaoLink Unlock"}, IPAddresses: []net.IP{ip.To4()}, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	c.Certificate, err = x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return err
	}
	c.Key, err = x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	c.StatusKey = [32]byte{}
	c.Version = 3
	c.PhoneIP = ""
	c.PhoneKey = nil
	c.Rehearsed = false
	rand.Read(c.Pair[:])
	c.Expires = now.Add(5 * time.Minute).Unix()
	return nil
}

func (c *Config) Allows(remote string) bool {
	ip, err := netip.ParseAddr(remote)
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return false
	}
	subnet, err := netip.ParsePrefix(c.Network)
	return err == nil && subnet.Contains(ip) && ip != subnet.Addr() && remote != c.Broadcast
}

func (c *Config) TLS() (*tls.Config, error) {
	k, err := x509.ParsePKCS8PrivateKey(c.Key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(c.Certificate)
	if err != nil {
		return nil, err
	}
	if err = leaf.VerifyHostname(c.IP); err != nil {
		return nil, err
	}
	key, ok := k.(*ecdsa.PrivateKey)
	if !ok || !key.PublicKey.Equal(leaf.PublicKey) {
		return nil, errors.New("invalid TLS key")
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true, Certificates: []tls.Certificate{{Certificate: [][]byte{c.Certificate}, PrivateKey: key, Leaf: leaf}}}, nil
}

func (c *Config) Code() (string, string) {
	enc := base64.RawURLEncoding.EncodeToString
	pin := sha256.Sum256(c.Certificate)
	p := enc(pin[:])
	if c.Paired() || c.Pair == [32]byte{} || time.Now().Unix() >= c.Expires {
		return "", p[:12]
	}
	subnet, err := netip.ParsePrefix(c.Network)
	if err != nil || c.Version != 3 {
		return "", p[:12]
	}
	return strings.Join([]string{"yaolink-unlock3", c.IP, p, enc(c.Pair[:]), enc([]byte(c.Host)), enc([]byte(c.User)), c.MAC, c.Broadcast, strconv.Itoa(subnet.Bits())}, "|"), p[:12]
}

func NewNetwork(ip net.IP, mask net.IPMask, mac net.HardwareAddr) (Config, bool) {
	ip = ip.To4()
	ones, bits := mask.Size()
	if ip == nil || !ip.IsPrivate() || ones < 8 || ones > 30 || bits != 32 {
		return Config{}, false
	}
	n := net.IPNet{IP: ip.Mask(mask), Mask: mask}
	c := Config{IP: ip.String(), Network: n.String(), MAC: "-", Broadcast: "-"}
	if len(mac) == 6 && mac[0]&1 == 0 && [6]byte(mac) != [6]byte{} {
		b := make(net.IP, 4)
		for i := range b {
			b[i] = ip[i] | ^mask[i]
		}
		if b.IsPrivate() && !ip.Equal(b) {
			c.MAC = hex.EncodeToString(mac)
			c.Broadcast = b.String()
		}
	}
	return c, c.MAC != "-" && !ip.Equal(n.IP) && n.IP.IsPrivate()
}
