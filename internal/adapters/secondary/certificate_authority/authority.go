package certificate_authority

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type CertificateAuthority struct {
	cert *x509.Certificate
	key  crypto.Signer
	pem  []byte
}

func NewCertificateAuthority(cfg *config.Config) (*CertificateAuthority, error) {
	if cfg.Device.CACertPath == "" && cfg.Device.CAKeyPath == "" {
		return &CertificateAuthority{}, nil
	}
	if cfg.Device.CACertPath == "" || cfg.Device.CAKeyPath == "" {
		return nil, fmt.Errorf("both DEVICE_CA_CERT_PATH and DEVICE_CA_KEY_PATH are required")
	}
	certPEM, err := os.ReadFile(cfg.Device.CACertPath)
	if err != nil {
		return nil, fmt.Errorf("read device CA certificate: %w", err)
	}
	keyPEM, err := os.ReadFile(cfg.Device.CAKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read device CA key: %w", err)
	}
	cp, _ := pem.Decode(certPEM)
	if cp == nil {
		return nil, fmt.Errorf("device CA certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(cp.Bytes)
	if err != nil {
		return nil, err
	}
	if !cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, fmt.Errorf("device CA certificate is not a CA")
	}
	kp, _ := pem.Decode(keyPEM)
	if kp == nil {
		return nil, fmt.Errorf("device CA key is not PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(kp.Bytes)
	if err != nil {
		key, err = x509.ParseECPrivateKey(kp.Bytes)
	}
	if err != nil {
		return nil, fmt.Errorf("parse device CA private key: %w", err)
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("device CA key cannot sign certificates")
	}
	certPublic, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, err
	}
	keyPublic, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(certPublic, keyPublic) {
		return nil, fmt.Errorf("device CA certificate and private key do not match")
	}
	if cert.NotAfter.Before(time.Now()) {
		return nil, fmt.Errorf("device CA certificate has expired")
	}
	return &CertificateAuthority{cert: cert, key: signer, pem: certPEM}, nil
}

func (a *CertificateAuthority) IssueClientCertificate(ctx context.Context, csrPEM, commonName string, ttl time.Duration) (*models.IssuedDeviceCertificate, error) {
	if a.cert == nil || a.key == nil {
		return nil, fmt.Errorf("device certificate issuer is not configured")
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("device certificate lifetime must be positive")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return nil, fmt.Errorf("CSR must be PEM")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err = csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("invalid CSR signature: %w", err)
	}
	if csr.Subject.CommonName != commonName {
		return nil, fmt.Errorf("CSR common name does not match box")
	}
	pub, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, fmt.Errorf("device key must use ECDSA P-256")
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, err
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	now := time.Now().UTC()
	expires := now.Add(ttl)
	if expires.After(a.cert.NotAfter) {
		expires = a.cert.NotAfter
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: csr.Subject, NotBefore: now.Add(-time.Minute), NotAfter: expires, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, csr.PublicKey, a.key)
	if err != nil {
		return nil, err
	}
	leaf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return &models.IssuedDeviceCertificate{CertificatePEM: ptr(string(leaf)), IssuerPEM: ptr(string(a.pem)), Serial: ptr(serial.Text(16)), ExpiresAt: &expires}, nil
}
func ptr(s string) *string { return &s }
