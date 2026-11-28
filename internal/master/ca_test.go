package master

import (
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCertNamesClean(t *testing.T) {
	got, err := cleanCertNames([]string{"Coremon.Example.org.\n10.0.0.5, *.lan.example.org  localhost", "coremon.example.org"}, []string{"localhost"})
	if err != nil || strings.Join(got, " ") != "coremon.example.org 10.0.0.5 *.lan.example.org" {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"a..b", "foo_bar.lan", "*.*.lan", "-x.lan", "web.*.lan", "http://x"} {
		if _, err := cleanCertNames([]string{bad}, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	many := []string{}
	for i := 0; i < 21; i++ {
		many = append(many, "h"+strings.Repeat("x", i)+".lan")
	}
	if _, err := cleanCertNames(many, nil); err == nil {
		t.Error("21 names accepted")
	}
	for in, want := range map[string]string{"web.lan.example.org": "lan.example.org", "example.org": "example.org", "coremon": "coremon", "*.x.example.org": "example.org"} {
		if got := nameDomain(in); got != want {
			t.Errorf("nameDomain(%q) = %q", in, got)
		}
	}
}

// The website certificate is signed by the CA, the CA's name constraint
// allows its names, and Go's own verification (like a browser) accepts it
// once the CA is trusted.
func TestCoremonCA(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := loadOrCreateCert(dir, []string{"coremon.example.org", "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}
	ca := loadCA(dir)
	if ca == nil || !ca.cert.IsCA || !ca.cert.MaxPathLenZero || ca.cert.NotAfter.Year()-ca.cert.NotBefore.Year() < 9 {
		t.Fatalf("CA: %+v", ca)
	}
	if !contains(ca.cert.PermittedDNSDomains, "example.org") || !contains(ca.cert.PermittedDNSDomains, "home.arpa") || !ipAllowed(ca.cert.PermittedIPRanges, []byte{203, 0, 113, 7}) {
		t.Fatalf("constraints %v %v", ca.cert.PermittedDNSDomains, ca.cert.PermittedIPRanges)
	}
	if u := ca.uncovered([]string{"a.example.org", "192.168.1.2", "x.other.net", "8.8.8.8"}); strings.Join(u, " ") != "x.other.net 8.8.8.8" {
		t.Fatalf("uncovered %v", u)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	blk, _ := pem.Decode(b)
	leaf, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	for _, name := range []string{"coremon.example.org", "localhost", "203.0.113.7", "127.0.0.1"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name}); err != nil {
			t.Errorf("verify %s: %v", name, err)
		}
	}
	// The CA refuses to vouch for a name outside its constraint.
	s, _ := os.ReadFile(filepath.Join(dir, "ca.key"))
	if len(s) == 0 {
		t.Fatal("no CA key")
	}
	if st, _ := os.Stat(filepath.Join(dir, "ca.key")); st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("CA key mode %v", st.Mode())
	}
	crt, key := certPaths(dir, "current")
	if err := createCert(crt, key, []string{"*.lan.example.org"}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(crt)
	blk, _ = pem.Decode(b)
	leaf, _ = x509.ParseCertificate(blk.Bytes)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "web.lan.example.org"}); err != nil {
		t.Errorf("wildcard: %v", err)
	}
	if err := createCert(crt, key, []string{"www.other.net"}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(crt)
	blk, _ = pem.Decode(b)
	leaf, _ = x509.ParseCertificate(blk.Bytes)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "www.other.net"}); err == nil {
		t.Error("a name outside the constraint verified")
	}
	// A restart keeps the same CA.
	if _, _, err := loadOrCreateCert(dir, nil); err != nil || caFingerprint(loadCA(dir).cert) != caFingerprint(ca.cert) {
		t.Fatal("CA changed on restart")
	}
}

func TestCertNamesAPI(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	oldCA := caFingerprint(loadCA(s.cfg.DataDir).cert)
	old := s.currentPin()

	if code, _ := c.do("POST", "/api/ui/identity/names", `{"names":["bad name!"]}`); code != 400 {
		t.Error("bad name accepted")
	}
	code, body := c.do("POST", "/api/ui/identity/names", `{"names":["coremon.lan\nmon.other.net"]}`)
	if code != 200 || !strings.Contains(body, `"cert_names":["coremon.lan","mon.other.net"]`) || !strings.Contains(body, `"uncovered":["mon.other.net"]`) {
		t.Fatalf("save: %d %s", code, body)
	}
	leaf, _ := parseLeaf(s.keys.cert)
	if s.currentPin() == old || !contains(leaf.DNSNames, "mon.other.net") || leaf.CheckSignatureFrom(loadCA(s.cfg.DataDir).cert) != nil {
		t.Fatalf("certificate not issued again: %v", leaf.DNSNames)
	}
	if e := s.audit.list("", "", 1); e[0].Action != "identity.cert_names" || !strings.Contains(e[0].Detail, "none → coremon.lan, mon.other.net") {
		t.Fatalf("audit %+v", e[0])
	}
	// A new CA covers the new domain.
	if code, body := c.do("POST", "/api/ui/identity/ca", `{}`); code != 200 || !strings.Contains(body, `"uncovered":[]`) {
		t.Fatalf("new CA: %d %s", code, body)
	}
	ca := loadCA(s.cfg.DataDir)
	leaf, _ = parseLeaf(s.keys.cert)
	if caFingerprint(ca.cert) == oldCA || leaf.CheckSignatureFrom(ca.cert) != nil {
		t.Fatal("website certificate not signed by the new CA")
	}
	if e := s.audit.list("", "", 2); e[1].Action != "identity.ca" {
		t.Fatalf("audit %+v", e)
	}
	// Download, also for read-only users; changing is not.
	code, body = c.do("GET", "/api/ui/identity/ca.crt", "")
	if blk, _ := pem.Decode([]byte(body)); code != 200 || blk == nil || blk.Type != "CERTIFICATE" {
		t.Fatalf("download %d", code)
	}
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)
	if code, _ := ro.do("GET", "/api/ui/identity/ca.crt", ""); code != 200 {
		t.Error("read-only user cannot download the CA")
	}
	if code, _ := ro.do("POST", "/api/ui/identity/names", `{"names":[]}`); code != 403 {
		t.Error("read-only user changed the names")
	}
	if code, _ := ro.do("POST", "/api/ui/identity/ca", `{}`); code != 403 {
		t.Error("read-only user made a new CA")
	}
	// Not without signing in.
	if code, _ := newUIClient(t, srv.URL).do("GET", "/api/ui/identity/ca.crt", ""); code == 200 {
		t.Error("CA downloadable without signing in")
	}
}
