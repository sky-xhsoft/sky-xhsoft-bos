package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

const objectRequestLimit = 32 * 1024

type objectRequestKey struct{}
type objectRequest struct {
	Method    string          `json:"method"`
	Path      string          `json:"path"`
	Query     map[string]any  `json:"query,omitempty"`
	Body      json.RawMessage `json:"body,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
}

func newObjectRequest(r *http.Request) *objectRequest {
	source := &objectRequest{Method: r.Method, Path: r.URL.Path, Query: map[string]any{}}
	for key, values := range r.URL.Query() {
		if len(values) == 1 {
			source.Query[key] = values[0]
		} else {
			items := make([]any, len(values))
			for i, value := range values {
				items[i] = value
			}
			source.Query[key] = items
		}
	}
	return source
}

// Decode with UseNumber: request identifiers must not lose precision in the audit.
func requestJSON(raw []byte) any {
	if !json.Valid(raw) {
		return nil
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return nil
	}
	return value
}

func credentialKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "", " ", "").Replace(key))
	for _, part := range []string{"password", "passwd", "pwd", "passphrase", "token", "secret", "credential",
		"apikey", "privatekey", "accesskey", "signingkey", "authorization", "authkey", "cookie", "csrf",
		"密码", "口令", "令牌", "密钥", "凭证"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	return key == "session" || key == "sessionid" || key == "auth" || key == "emailverify" || key == "loginiprule"
}

// Metadata is read from the same transaction, including fields excluded by the actor's model.
// Scan all columns: linked writes may log a request originally aimed at another table.
func objectCredentialKeys(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `select lower(dbname),coalesce(obtainmanner,''),coalesce(props,'') from xhsky_meta_runtime.sys_column
 where lower(coalesce(obtainmanner,''))='password' or lower(coalesce(props,'')) like '%ispassword%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[string]bool{}
	for rows.Next() {
		var key, obtain, props string
		if err = rows.Scan(&key, &obtain, &props); err != nil {
			return nil, err
		}
		f := Field{Obtain: obtain}
		f.applyColumnProps(props)
		if f.Password || strings.EqualFold(obtain, "password") || credentialKey(key) {
			keys[key] = true
		}
	}
	return keys, rows.Err()
}

// transformRequest also traverses JSON encoded as a string (JSON controls/query filters).
// Returning a JSON value rather than an opaque text prefix keeps later field filtering possible.
func transformRequest(value any, keep func(string) bool, secrets map[string]bool) any {
	switch value := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for _, selector := range []string{"field", "column"} {
			if key, ok := value[selector].(string); ok && (secrets[strings.ToLower(key)] || credentialKey(key)) {
				for name := range value {
					out[name] = "******"
				}
				out[selector] = key
				return out
			}
		}
		for key, child := range value {
			if !keep(strings.ToLower(key)) {
				continue
			}
			if secrets[strings.ToLower(key)] || credentialKey(key) {
				out[key] = "******"
			} else {
				out[key] = transformRequest(child, keep, secrets)
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(value))
		for _, child := range value {
			out = append(out, transformRequest(child, keep, secrets))
		}
		return out
	case string:
		trimmed := strings.TrimSpace(value)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			if parsed := requestJSON([]byte(value)); parsed != nil {
				raw, _ := json.Marshal(transformRequest(parsed, keep, secrets))
				return string(raw)
			}
		}
	}
	return value
}

func (a *App) objectRequestJSON(r *http.Request, tx pgx.Tx) ([]byte, error) {
	source, _ := r.Context().Value(objectRequestKey{}).(*objectRequest)
	if source == nil {
		source = newObjectRequest(r)
	}
	secrets, err := objectCredentialKeys(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	value := map[string]any{"method": source.Method, "path": source.Path}
	keep := func(string) bool { return true }
	if len(source.Query) > 0 {
		value["query"] = transformRequest(source.Query, keep, secrets)
	}
	if len(source.Body) > 0 {
		value["body"] = transformRequest(requestJSON(source.Body), keep, secrets)
	}
	if source.Truncated {
		value["truncated"] = true
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) <= objectRequestLimit {
		return raw, err
	}
	value["truncated"] = true
	// Each subtree keeps a structural prefix. Never store an unfilterable JSON text fragment.
	for _, key := range []string{"body", "query"} {
		if child, ok := value[key]; ok {
			value[key] = trimRequest(child, 14*1024)
		}
	}
	raw, err = json.Marshal(value)
	if len(raw) > objectRequestLimit {
		value = map[string]any{"method": trimRequest(source.Method, 256), "path": trimRequest(source.Path, 4096), "truncated": true}
		raw, err = json.Marshal(value)
	}
	return raw, err
}
