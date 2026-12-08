package portal

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"time"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

// CertificateEffect is the registered UI effect key of the certificate entry.
const CertificateEffect = "certificate.view"

func init() {
	if err := catalog.RegisterAction("f.certificate", catalog.RegisteredAction{Operation: security.Modify,
		Run: func(context.Context, catalog.ActionContext) (catalog.Effect, error) {
			return catalog.Effect{Code: 4, UI: "certificate", Message: "客户证书查看"}, nil
		}}); err != nil {
		panic(err)
	}
}

type Certificate struct {
	Status      string `json:"status"`
	Message     string `json:"message"`
	Customer    string `json:"customer"`
	Issuer      string `json:"issuer"`
	Serial      string `json:"serial"`
	NotBefore   string `json:"not_before"`
	NotAfter    string `json:"not_after"`
	Fingerprint string `json:"fingerprint"`
}

func InspectCertificate(raw []byte, now time.Time) Certificate {
	out := Certificate{Status: "not_connected", Message: "未接入原客户授权服务；本页只读，不验证客户授权有效性。"}
	if len(raw) == 0 {
		return out
	}
	block, _ := pem.Decode(raw)
	if len(raw) > 1<<20 || block == nil || block.Type != "CERTIFICATE" {
		out.Status = "invalid"
		out.Message = "本地公钥证书格式无效；未接入原客户授权服务。"
		return out
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		out.Status = "invalid"
		return out
	}
	out.Status = "local_public_certificate"
	out.Customer = c.Subject.CommonName
	out.Issuer = c.Issuer.String()
	out.Serial = c.SerialNumber.String()
	out.NotBefore = c.NotBefore.UTC().Format(time.RFC3339)
	out.NotAfter = c.NotAfter.UTC().Format(time.RFC3339)
	sum := sha256.Sum256(c.Raw)
	out.Fingerprint = hex.EncodeToString(sum[:])
	if now.Before(c.NotBefore) || now.After(c.NotAfter) {
		out.Status = "outside_validity"
	}
	return out
}
