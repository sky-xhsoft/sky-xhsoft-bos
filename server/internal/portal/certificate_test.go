package portal

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestLocalPublicCertificateNeverAssertsCustomerLicense(t *testing.T) {
	now := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(48), Subject: pkix.Name{CommonName: "本机测试客户"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		t.Fatal(err)
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	c := InspectCertificate(raw, now)
	hash := sha256.Sum256(der)
	if c.Status != "local_public_certificate" || c.Customer != "本机测试客户" || c.Serial != "48" || c.Fingerprint != hex.EncodeToString(hash[:]) {
		t.Fatal(c)
	}
	if c.NotBefore != template.NotBefore.Format(time.RFC3339) || c.NotAfter != template.NotAfter.Format(time.RFC3339) {
		t.Fatal(c)
	}
	for _, at := range []time.Time{now.Add(-2 * time.Hour), now.Add(2 * time.Hour)} {
		if InspectCertificate(raw, at).Status != "outside_validity" {
			t.Fatal("validity boundary ignored")
		}
	}
	if InspectCertificate(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not public")}), now).Status != "invalid" {
		t.Fatal("private key accepted")
	}
	if InspectCertificate(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("bad DER")}), now).Status != "invalid" {
		t.Fatal("invalid certificate accepted")
	}
}

func TestCertificateDisconnectedAndInvalid(t *testing.T) {
	c := InspectCertificate(nil, time.Now())
	if c.Status != "not_connected" || c.Customer != "" {
		t.Fatal(c)
	}
	if InspectCertificate([]byte("private data"), time.Now()).Status != "invalid" {
		t.Fatal("invalid PEM accepted")
	}
}
