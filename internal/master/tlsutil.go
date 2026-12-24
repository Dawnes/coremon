package master

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func certPaths(dir, slot string) (crt, key string) {
	if slot == "next" {
		return filepath.Join(dir, "tls-next.crt"), filepath.Join(dir, "tls-next.key")
	}
	return filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
}

func loadOrCreateCert(dir string, extraSANs []string) (tls.Certificate, string, error) {
	certPath, keyPath := certPaths(dir, "current")
	if _, err := ensureCA(dir); err != nil {
		return tls.Certificate{}, "", err
	}
	recoverCert(dir)
	if _, err := os.Stat(certPath); os.IsNotExist(err) {
		if err := createCert(certPath, keyPath, extraSANs); err != nil {
			return tls.Certificate{}, "", err
		}
	}
	return loadCert(certPath, keyPath)
}

func loadKeyPair(certPath, keyPath string) (tls.Certificate, error) {
	crt, err := os.ReadFile(certPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := readAtRest(keyPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(crt, key)
}

func loadCert(certPath, keyPath string) (tls.Certificate, string, error) {
	cert, err := loadKeyPair(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	return cert, base64.StdEncoding.EncodeToString(sum[:]), nil
}

func certCN(host string) string {
	if host == "" || strings.EqualFold(host, "coremon") {
		return "coremon"
	}
	return "coremon " + host
}

func createCert(certPath, keyPath string, extra []string) error {
	ca, err := ensureCA(filepath.Dir(certPath))
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: certCN(host), Organization: []string{"coremon"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(certValidity, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	tpl.DNSNames, tpl.IPAddresses = certSANs(extra)
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := writeAtRest(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})); err != nil {
		return err
	}
	return os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}
