package client

import "testing"

func TestParseDOSListEntry(t *testing.T) {
	info, ok := parseDOSListEntry("07-20-26  09:52AM       <DIR>          Fuentes")
	if !ok {
		t.Fatal("expected a dir entry to parse")
	}
	if info.Name() != "Fuentes" || !info.IsDir() {
		t.Errorf("got name=%q isDir=%v, want name=Fuentes isDir=true", info.Name(), info.IsDir())
	}

	info, ok = parseDOSListEntry("07-20-26  10:15AM             123456 report.pdf")
	if !ok {
		t.Fatal("expected a file entry to parse")
	}
	if info.Name() != "report.pdf" || info.IsDir() || info.Size() != 123456 {
		t.Errorf("got name=%q isDir=%v size=%d, want name=report.pdf isDir=false size=123456",
			info.Name(), info.IsDir(), info.Size())
	}

	if _, ok := parseDOSListEntry("drwxr-xr-x   8 goftp    20   272 Jul 28 05:03 git-ignored"); ok {
		t.Error("expected a Unix-style LIST line not to match the DOS parser")
	}
}

func TestTheFTPPoolHoldsOneConnectionBeyondTheTransferLimit(t *testing.T) {
	c := &FTPClient{}
	if n := c.dialConfig("ana", "pw", "example.org", false).ConnectionsPerHost; n != 0 {
		t.Errorf("an unset limit gave %d connections, want goftp's default (0)", n)
	}

	c.SetMaxConnections(5)
	if n := c.dialConfig("ana", "pw", "example.org", false).ConnectionsPerHost; n != 6 {
		t.Errorf("a limit of 5 gave %d connections, want 6", n)
	}
}

func TestTheDialConfigStillIgnoresThePASVHostAndVerifiesTLS(t *testing.T) {
	plain := (&FTPClient{}).dialConfig("ana", "pw", "example.org", false)
	if !plain.IgnorePASVHost || plain.TLSConfig != nil {
		t.Errorf("plain FTP: IgnorePASVHost %v, TLSConfig %v", plain.IgnorePASVHost, plain.TLSConfig)
	}

	secure := (&FTPClient{tls: true}).dialConfig("ana", "pw", "example.org", false)
	if !secure.IgnorePASVHost || secure.TLSConfig == nil || secure.TLSConfig.ServerName != "example.org" || secure.TLSConfig.InsecureSkipVerify {
		t.Errorf("FTPS: %+v", secure)
	}
}
