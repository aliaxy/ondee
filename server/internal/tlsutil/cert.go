// Package tlsutil generates, persists, and loads self-signed ECDSA P-256 TLS
// identities along with their SHA-256 leaf certificate fingerprints.
package tlsutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	certFileName = "cert.pem"
	keyFileName  = "key.pem"
)

// Identity bundles the persisted TLS certificate, its SHA-256 DER fingerprint,
// and a ready-to-use server tls.Config.
type Identity struct {
	Certificate tls.Certificate
	Fingerprint string
	TLSConfig   *tls.Config
}

// LoadOrGenerate loads tls/cert.pem and tls/key.pem from tlsDir, generating a
// new 10-year self-signed ECDSA P-256 pair if either file is missing.
func LoadOrGenerate(tlsDir, hostName string) (*Identity, error) {
	if err := os.MkdirAll(tlsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create tls dir: %w", err)
	}

	certPEM, certErr := readInDir(tlsDir, certFileName)
	keyPEM, keyErr := readInDir(tlsDir, keyFileName)
	if certErr == nil && keyErr == nil {
		return buildIdentity(certPEM, keyPEM)
	}
	if certErr != nil && !errors.Is(certErr, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", certFileName, certErr)
	}
	if keyErr != nil && !errors.Is(keyErr, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", keyFileName, keyErr)
	}

	certPEM, keyPEM, err := generateSelfSigned(hostName)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(tlsDir, certFileName), certPEM, 0o600); err != nil {
		return nil, fmt.Errorf("write %s: %w", certFileName, err)
	}
	if err := os.WriteFile(filepath.Join(tlsDir, keyFileName), keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("write %s: %w", keyFileName, err)
	}
	return buildIdentity(certPEM, keyPEM)
}

func generateSelfSigned(hostName string) (certPEM, keyPEM []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate ecdsa key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("generate serial: %w", err)
	}

	cn := strings.TrimSpace(hostName)
	if cn == "" {
		cn = "ondee"
	}
	dnsNames := []string{"localhost"}
	if cn != "localhost" {
		dnsNames = append(dnsNames, cn)
	}

	now := time.Now().UTC()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   cn,
			Organization: []string{"ondee"},
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses: []net.IP{
			net.ParseIP("127.0.0.1"),
			net.ParseIP("::1"),
		},
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, fmt.Errorf("create certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal private key: %w", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, nil
}

func buildIdentity(certPEM, keyPEM []byte) (*Identity, error) {
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("load tls keypair: %w", err)
	}
	if len(pair.Certificate) == 0 {
		return nil, errors.New("tls keypair contains no leaf certificate")
	}
	sum := sha256.Sum256(pair.Certificate[0])
	fp := hex.EncodeToString(sum[:])

	return &Identity{
		Certificate: pair,
		Fingerprint: fp,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{pair},
		},
	}, nil
}

func readInDir(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
