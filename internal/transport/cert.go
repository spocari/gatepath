//go:build !js

package transport

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"math/big"
	"net"
	"slices"
	"time"
)

// SelfSigned makes a certificate for a match server that has no real one.
// Browsers take such a certificate for WebTransport when the page knows its
// hash, if it is ECDSA and lasts two weeks at most.
func SelfSigned(hosts ...string) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	t := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "gatepath match"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(9 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range append(hosts, "localhost", "127.0.0.1", "::1") {
		if ip := net.ParseIP(h); ip != nil {
			t.IPAddresses = append(t.IPAddresses, ip)
		} else if h != "" {
			t.DNSNames = append(t.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, hex.EncodeToString(sum[:]), nil
}

// trusting accepts the certificates with these hashes and no others, as a
// browser does with serverCertificateHashes. Without hashes the usual rules
// hold. A match's own certificate is signed by nobody: what vouches for it is
// the lobby, which sent the hash.
func trusting(hashes []string) *tls.Config {
	c := &tls.Config{MinVersion: tls.VersionTLS13}
	if len(hashes) == 0 {
		return c
	}
	c.InsecureSkipVerify = true // VerifyConnection does it instead
	c.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("the server showed no certificate")
		}
		x, now := cs.PeerCertificates[0], time.Now()
		h := sha256.Sum256(x.Raw)
		if !slices.Contains(hashes, hex.EncodeToString(h[:])) {
			return errors.New("the server's certificate is not the one the lobby named")
		}
		if now.Before(x.NotBefore) || now.After(x.NotAfter) {
			return errors.New("the server's certificate is out of date")
		}
		return nil
	}
	return c
}
