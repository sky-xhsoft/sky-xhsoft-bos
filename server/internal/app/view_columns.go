package app

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
)

// ViewColumn is one node of querydef.jsp's “可用字段” tree. C is the QLC column
// link (TABLE.COL or TABLE.COL;COL2…), D its description (安全目录.类别).
type ViewColumn struct {
	C   string `json:"c"`
	D   string `json:"d"`
	Ref bool   `json:"ref,omitempty"`
}

// maxViewChain matches referenceChain's limit on column links.
const maxViewChain = 8

// viewColumns lists the readable columns reached by `path` (column names
// separated by “;”, empty for the table itself). Every hop must be a readable,
// visible reference column into a table the user may query.
func (a *App) viewColumns(w http.ResponseWriter, r *http.Request) error {
	m, err := a.loadViewForm(r)
	if err != nil {
		return err
	}
	var path []string
	if raw := strings.TrimSpace(r.URL.Query().Get("path")); raw != "" {
		path = strings.Split(strings.ToUpper(raw), ";")
	}
	if len(path) >= maxViewChain {
		return fail(422, "引用层级过深")
	}
	current, prefix, label := m, strings.ToUpper(m.Name)+".", ""
	for _, part := range path {
		f := current.field(strings.ToLower(part))
		if f == nil || !f.Physical || f.Expr == "" || f.Reference == 0 {
			return fail(422, "字段不能展开")
		}
		target := meta.TableName(referenceTargetID(f.Reference))
		if f.referenceSource != "" || target == "" || a.allow(r, target, "Q") != nil {
			return fail(403, "无权查看被引用表")
		}
		next, err := a.model(r.Context(), target)
		if err != nil {
			return err
		}
		if err = a.secureModel(r, next); err != nil {
			return err
		}
		prefix += f.Original + ";"
		label += f.Label + "."
		current = next
	}
	out := []ViewColumn{}
	for _, f := range current.Fields {
		if !f.Physical || f.Expr == "" {
			continue
		}
		ref := f.Reference != 0 && f.referenceSource == "" && len(path)+2 < maxViewChain && meta.TableName(referenceTargetID(f.Reference)) != ""
		out = append(out, ViewColumn{C: prefix + f.Original, D: label + f.Label, Ref: ref})
	}
	write(w, 200, out)
	return nil
}

// viewItemKey resolves a saved QLC column link to its model key: published
// fields keep their key; a new reference chain must compile for this user and
// gets the same key appendLayoutLinks will give it when the view is loaded.
func (a *App) viewItemKey(r *http.Request, m *Model, c string) (string, bool) {
	prefix := strings.ToUpper(m.Name) + "."
	if !strings.HasPrefix(c, prefix) {
		return "", false
	}
	original := strings.TrimPrefix(c, prefix)
	for _, f := range m.Fields {
		if f.Original == original || (!strings.Contains(original, ";") && strings.EqualFold(f.Original, original)) {
			if f.Expr == "" {
				return "", false
			}
			return f.Key, true
		}
	}
	parts := strings.Split(original, ";")
	if len(parts) < 2 || len(parts) > maxViewChain {
		return "", false
	}
	args := append([]any{}, m.Args...)
	var result Field
	expr, err := a.referenceChain(r, m, parts, &args, &result)
	if err != nil || expr == "" {
		return "", false
	}
	digest := sha256.Sum256([]byte(original))
	return "link_" + hex.EncodeToString(digest[:8]), true
}
