package cloud

// Entry TLS leaves of cloud environments (WSLAB-P08, ADR-0015 A5): the
// same leaf as ops/gcp/entry-tls.sh issue, issued in process by the
// lifecycle engine from the operator-held internal CA. The CA key is read
// from the operator device only; the leaf key goes straight to Secret
// Manager and is never written to disk or printed.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"
)

// InternalCA is the operator-held CA (certificate and SEC1 EC key in PEM).
type InternalCA struct {
	CertFile, KeyFile string
	Public            []byte // the committed public certificate it must equal
}

// EntryHost is the private entry's service name in the environment's namespace.
func EntryHost(id string) string { return "wslab-entry.wslab-" + id + ".svc.cluster.local" }

// EntryLeafLifetime is the validity of an issued leaf.
const EntryLeafLifetime = 90 * 24 * time.Hour

// Issue returns a P-256 leaf for the environment's private entry and its key,
// both PEM, verified against the CA for the exact host.
func (ca InternalCA) Issue(id string, now time.Time) (crtPEM, keyPEM []byte, err error) {
	certRaw, err := os.ReadFile(ca.CertFile)
	if err != nil {
		return nil, nil, fmt.Errorf("internal CA certificate: %w", err)
	}
	lf := func(b []byte) string { return strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")) }
	if len(ca.Public) == 0 || lf(certRaw) != lf(ca.Public) {
		return nil, nil, errors.New("the internal CA certificate is not the committed config/cloud/internal-ca.pem")
	}
	keyRaw, err := os.ReadFile(ca.KeyFile)
	if err != nil {
		return nil, nil, errors.New("internal CA key is not readable on this device")
	}
	cb, _ := pem.Decode(certRaw)
	kb, _ := pem.Decode(keyRaw)
	if cb == nil || kb == nil {
		return nil, nil, errors.New("internal CA files are not PEM")
	}
	caCert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	caKey, err := x509.ParseECPrivateKey(kb.Bytes)
	if err != nil {
		return nil, nil, errors.New("internal CA key is not an EC key")
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	host := EntryHost(id)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{"WSLAB study"}, CommonName: host},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(EntryLeafLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{host},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host, CurrentTime: now}); err != nil {
		return nil, nil, fmt.Errorf("the issued leaf does not verify for %s: %w", host, err)
	}
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), nil
}
