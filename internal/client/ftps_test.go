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
	"strings"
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
	if err != nil && strings.Contains(err.Error(), "credentials") {
		t.Errorf("Connect error = %v, blames the credentials for a certificate", err)
	}
}

func TestFTPSIsImplicitOnPort990(t *testing.T) {
	if got := NewFTPSClient(nil).implicitPort; got != 990 {
		t.Errorf("implicit FTPS port = %d, want 990", got)
	}
	if got := NewFTPClient(nil).implicitPort; got == 990 {
		t.Error("plain FTP must not start TLS on port 990")
	}
}

// The stub only speaks TLS, so a client that sent anything in plaintext first,
// such as AUTH TLS, would never be greeted or logged in.
func TestImplicitFTPSShakesHandsBeforeAnyCommand(t *testing.T) {
	config, roots := certFor127(t)
	s := startImplicitFTPS(t, config)
	s.reuse = true
	s.listing = "-rw-r--r--   1 u g 5 Jan 01  2026 file.txt\r\n"

	c := NewFTPSClient(nil)
	c.implicitPort = s.port()
	c.roots = roots
	if err := c.Connect("127.0.0.1", "u", "p", s.port()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { c.Disconnect() })

	if s.reached("AUTH") {
		t.Error("AUTH TLS was sent on a connection that was already encrypted")
	}
	if !s.reached("USER") {
		t.Error("the login never reached the server")
	}

	files, err := c.List("/")
	if err != nil {
		t.Fatalf("List over a protected data connection: %v", err)
	}
	if len(files) != 1 || files[0].Name != "file.txt" {
		t.Errorf("listed %v, want file.txt", files)
	}
}

// Each case checks why Connect failed, so a connection that fails for another
// reason, such as localhost resolving only to ::1, cannot pass for a refused
// certificate.
func TestImplicitFTPSStillVerifiesTheCertificate(t *testing.T) {
	config, roots := certFor127(t)

	cases := map[string]struct {
		host  string
		roots *x509.CertPool
		check func(error) bool
		want  string
	}{
		"untrusted issuer": {"127.0.0.1", nil, func(err error) bool {
			var e x509.UnknownAuthorityError
			return errors.As(err, &e)
		}, "x509.UnknownAuthorityError"},
		"name not on it": {"localhost", roots, func(err error) bool {
			var e x509.HostnameError
			return errors.As(err, &e)
		}, "x509.HostnameError"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := startImplicitFTPS(t, config)
			c := NewFTPSClient(nil)
			c.implicitPort = s.port()
			c.roots = tc.roots
			err := c.Connect(tc.host, "u", "p", s.port())
			if err == nil {
				c.Disconnect()
				t.Fatal("connected to a server whose certificate does not verify")
			}
			if !tc.check(err) {
				t.Errorf("Connect error = %v, want one that unwraps to %s", err, tc.want)
			}
			if strings.Contains(err.Error(), "credentials") {
				t.Errorf("Connect error = %v, blames the credentials for a certificate", err)
			}
			if sent := s.sent(); len(sent) != 0 {
				t.Errorf("commands reached an unverified server: %q", sent)
			}
		})
	}
}

// A wrong password on an implicit connection is not a TLS problem, and the
// error says so.
func TestImplicitFTPSBlamesTheLoginForA530(t *testing.T) {
	config, roots := certFor127(t)
	s := startImplicitFTPS(t, config)
	s.refuseLogin = true

	c := NewFTPSClient(nil)
	c.implicitPort = s.port()
	c.roots = roots
	err := c.Connect("127.0.0.1", "u", "wrong", s.port())
	if err == nil {
		c.Disconnect()
		t.Fatal("connected with a login the server refused")
	}
	if !strings.Contains(err.Error(), "credentials may be wrong") {
		t.Errorf("Connect error = %v, want it to say the credentials may be wrong", err)
	}
}

func TestFTPSOnAnyOtherPortAsksForTLSFirst(t *testing.T) {
	s := startFakeFTP(t)
	c := NewFTPSClient(nil)
	if err := c.Connect("127.0.0.1", "u", "p", s.port()); err == nil {
		c.Disconnect()
		t.Fatal("the fake refuses AUTH TLS, so connecting should fail")
	}
	sent := s.sent()
	if len(sent) == 0 || sent[0] != "AUTH TLS" {
		t.Errorf("commands sent = %q, want AUTH TLS first", sent)
	}
}
