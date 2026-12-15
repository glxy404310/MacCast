package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var port = "47632"

var dir string

func load(k string) string {
	s, _ := os.ReadFile(filepath.Join(dir, k))
	return strings.TrimSpace(string(s))
}
func save(k, s string) error {
	if s == "" {
		return os.Remove(filepath.Join(dir, k))
	}
	return os.WriteFile(filepath.Join(dir, k), []byte(s), 0600)
}
func setup() tls.Certificate {
	base, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	dir = filepath.Join(base, "MacCast-Link")
	if err = os.MkdirAll(dir, 0700); err != nil {
		panic(err)
	}
	seed, _ := hex.DecodeString(load("identity"))
	if len(seed) != 32 {
		seed = make([]byte, 32)
		rand.Read(seed)
		if err = save("identity", hex.EncodeToString(seed)); err != nil {
			panic(err)
		}
	}
	key := ed25519.NewKeyFromSeed(seed)
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "MacCast Link"}, NotBefore: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2050, 1, 1, 0, 0, 0, 0, time.UTC), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	if err != nil {
		panic(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
func fingerprint(c tls.ConnectionState) string {
	if len(c.PeerCertificates) != 1 {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(c.PeerCertificates[0].RawSubjectPublicKeyInfo))
}
func auth(c *tls.Conn) (string, string, error) {
	c.SetDeadline(time.Now().Add(6 * time.Second))
	if err := c.Handshake(); err != nil {
		return "", "", err
	}
	st := c.ConnectionState()
	b, err := st.ExportKeyingMaterial("MacCast pairing v1", nil, 8)
	if err != nil || fingerprint(st) == "" {
		return "", "", fmt.Errorf("pairing")
	}
	c.SetDeadline(time.Now().Add(90 * time.Second))
	return fingerprint(st), fmt.Sprintf("%06d", binary.BigEndian.Uint64(b)%1000000), nil
}
func lineReader(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 8192), 400000)
	return s
}
func local(ip string) bool {
	a := net.ParseIP(ip)
	return a != nil && (a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast())
}
func send(c net.Conn, s string) error {
	c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, e := io.WriteString(c, s+"\n")
	return e
}
