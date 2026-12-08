package packagebundle

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Archive signs no identity. The checksum detects changes to the exact UTF-8
// manifest bytes independently of JSON whitespace or escaping in the envelope.
type Archive struct {
	Format  string `json:"format"`
	Content string `json:"content"`
	SHA256  string `json:"sha256"`
}

func Pack(raw []byte) Archive { return Archive{"xhsky-package-v1", string(raw), Digest(raw)} }
func (a Archive) Open() (Manifest, error) {
	var m Manifest
	if a.Format != "xhsky-package-v1" || len(a.Content) > 12<<20 || Digest([]byte(a.Content)) != a.SHA256 {
		return m, fmt.Errorf("包格式、大小或 SHA-256 校验失败")
	}
	dec := json.NewDecoder(strings.NewReader(a.Content))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return m, fmt.Errorf("包清单 JSON 无效")
	}
	_, err := m.Plan()
	return m, err
}
