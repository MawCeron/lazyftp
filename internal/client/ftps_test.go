package client

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"testing"
	"time"
)

// certFor127 returns a server configuration with a self-signed certificate for
// 127.0.0.1, and the pool a client needs to trust it.
func certFor127(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake ftps"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},

		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, pool
}

// vsftpd, by default, and FileZilla Server refuse a data connection that does
// not resume the control connection's TLS session.
func TestFTPSDataConnectionsResumeTheControlSession(t *testing.T) {
	config, roots := certFor127(t)
	s := startExplicitFTPS(t, config)
	s.reuse = true
	s.listing = "-rw-r--r--   1 u g 5 Jan 01  2026 file.txt\r\n"

	c := NewFTPSClient(nil)
	c.roots = roots
	if err := c.Connect("127.0.0.1", "u", "p", s.port()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { c.Disconnect() })

	files, err := c.List("/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(files) != 1 || files[0].Name != "file.txt" {
		t.Errorf("listed %v, want file.txt", files)
	}
}

// A caller can tell a certificate that failed verification from any other
// failure to connect.
func TestFTPSReportsAnUntrustedCertificateAsSuch(t *testing.T) {
	config, _ := certFor127(t)
	s := startExplicitFTPS(t, config)

	err := NewFTPSClient(nil).Connect("127.0.0.1", "u", "p", s.port())
	var untrusted x509.UnknownAuthorityError
	if !errors.As(err, &untrusted) {
		t.Errorf("Connect error = %v, want one that unwraps to x509.UnknownAuthorityError", err)
	}
}
